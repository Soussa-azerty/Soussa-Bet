// Package sports serves the sports pages' catalog (spec §5.12): sports, events and markets from the database, their
// prices from the API instance's cache, the one bet placement checks against.
package sports

import (
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/office"
)

// Prices is the price cache (prices.Cache) as the catalog reads it.
type Prices interface {
	Get(outcome int64) (odds money.OddsCenti, version int64, open bool)
}

// Catalog serves GET /api/sports, /api/events and /api/events/{id} (anyone).
type Catalog struct {
	Pool   *pgxpool.Pool
	Prices Prices
}

// Routes registers the catalog on mux, the shared API mux.
func (c *Catalog) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/sports", c.sports)
	mux.HandleFunc("GET /api/events", c.events)
	mux.HandleFunc("GET /api/events/{id}", c.event)
}

// KickedOff: an event past its start time that the feed hasn't put in play. Its pre-match prices are stale (a feed
// outage across kick-off; ingestion's silence suspends live events only), so it takes no bets and offers no cash-out
// until the feed says live or moves its start; the catalog shows its prices closed.
func KickedOff(status string, start, now time.Time) bool {
	return status == "not_started" && !start.After(now)
}

// mainTypes are the market types an event's row shows, in preference: the page's 1 · X · 2 (or 1 · 2) odds.
var mainTypes = []string{"1x2", "winner"}

type competition struct {
	ID       int64  `json:"id"`
	Sport    string `json:"sport"`
	Category string `json:"category"`
	Name     string `json:"name"`
}

type score struct {
	Home int32 `json:"home"`
	Away int32 `json:"away"`
}

type outcomeView struct {
	ID      int64            `json:"id"`
	Name    string           `json:"name"`
	Odds    *money.OddsCenti `json:"oddsCenti,omitempty"`
	Version *int64           `json:"version,omitempty"`
	Open    bool             `json:"open"`
}

type marketView struct {
	ID         int64         `json:"id"`
	Type       string        `json:"type"`
	Specifiers string        `json:"specifiers"`
	Status     string        `json:"status"`
	Outcomes   []outcomeView `json:"outcomes"`
}

type eventView struct {
	ID          int64       `json:"id"`
	Sport       string      `json:"sport"`
	Competition competition `json:"competition"`
	Home        string      `json:"home"`
	Away        string      `json:"away"`
	StartTime   time.Time   `json:"startTime"`
	Status      string      `json:"status"`
	Score       *score      `json:"score,omitempty"`
	OpenMarkets int32       `json:"openMarkets"`
	Main        *marketView `json:"main,omitempty"`
}

type detailView struct {
	eventView
	Markets []marketView `json:"markets"`
}

func (c *Catalog) sports(w http.ResponseWriter, r *http.Request) {
	q := New(c.Pool)
	counts, err := q.SportCounts(r.Context())
	if err != nil {
		internal(w, r, err)
		return
	}
	leagues, err := q.TopLeagues(r.Context())
	if err != nil {
		internal(w, r, err)
		return
	}
	type sport struct {
		Key    string `json:"key"`
		Events int32  `json:"events"`
		Live   int32  `json:"live"`
	}
	out := struct {
		Sports     []sport       `json:"sports"`
		TopLeagues []competition `json:"topLeagues"`
	}{Sports: []sport{}, TopLeagues: []competition{}}
	for _, s := range counts {
		out.Sports = append(out.Sports, sport(s))
	}
	for _, l := range leagues {
		out.TopLeagues = append(out.TopLeagues, competition(l))
	}
	office.WriteJSON(w, out)
}

func (c *Catalog) events(w http.ResponseWriter, r *http.Request) {
	q, limit := r.URL.Query(), 50
	p := ListEventsParams{}
	if s := q.Get("sport"); s != "" {
		if len(s) > 40 {
			invalid(w, "sport")
			return
		}
		p.Sport = &s
	}
	if s := q.Get("live"); s != "" {
		live, err := strconv.ParseBool(s)
		if err != nil {
			invalid(w, "live")
			return
		}
		p.Live = &live
	}
	if s := q.Get("competition"); s != "" {
		id, err := strconv.ParseInt(s, 10, 64)
		if err != nil || id < 1 {
			invalid(w, "competition")
			return
		}
		p.Competition = &id
	}
	if s := q.Get("featured"); s != "" {
		featured, err := strconv.ParseBool(s)
		if err != nil {
			invalid(w, "featured")
			return
		}
		p.Featured = featured
	}
	if s := q.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 100 {
			invalid(w, "limit")
			return
		}
		limit = n
	}
	if s := q.Get("cursor"); s != "" {
		at, id, ok := ParseCursor(s)
		if !ok {
			invalid(w, "cursor")
			return
		}
		p.AfterStart, p.AfterID = pgtype.Timestamptz{Time: at, Valid: true}, &id
	}
	p.Lim = int32(limit) + 1 //nolint:gosec // limit is 1–100
	rows, err := New(c.Pool).ListEvents(r.Context(), p)
	if err != nil {
		internal(w, r, err)
		return
	}
	out := struct {
		Items      []eventView `json:"items"`
		NextCursor string      `json:"nextCursor,omitempty"`
	}{Items: []eventView{}}
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[limit-1]
		out.NextCursor = Cursor(last.StartTime, last.ID)
	}
	ids := make([]int64, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	markets, err := c.markets(r, EventMarketsParams{Events: ids, Types: mainTypes})
	if err != nil {
		internal(w, r, err)
		return
	}
	for _, row := range rows {
		e := view(row)
		e.Main = mainMarket(markets[row.ID])
		out.Items = append(out.Items, e)
	}
	office.WriteJSON(w, out)
}

func (c *Catalog) event(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		notFound(w)
		return
	}
	row, err := New(c.Pool).GetEvent(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		notFound(w)
		return
	}
	if err != nil {
		internal(w, r, err)
		return
	}
	markets, err := c.markets(r, EventMarketsParams{Events: []int64{id}})
	if err != nil {
		internal(w, r, err)
		return
	}
	d := detailView{eventView: view(ListEventsRow(row)), Markets: markets[id]}
	if d.Markets == nil {
		d.Markets = []marketView{}
	}
	office.WriteJSON(w, d)
}

// view is an event without its markets (GetEventRow converts: both queries select the same columns).
func view(r ListEventsRow) eventView {
	e := eventView{ID: r.ID, Sport: r.Sport, Competition: competition{ID: r.CompetitionID, Sport: r.Sport, Category: r.Category, Name: r.Competition},
		Home: r.Home, Away: r.Away, StartTime: r.StartTime, Status: r.Status, OpenMarkets: r.OpenMarkets}
	if r.ScoreHome != nil && r.ScoreAway != nil {
		e.Score = &score{Home: *r.ScoreHome, Away: *r.ScoreAway}
	}
	return e
}

// markets is each event's markets, outcomes at the cache's prices (none for an outcome the cache doesn't price).
func (c *Catalog) markets(r *http.Request, p EventMarketsParams) (map[int64][]marketView, error) {
	rows, err := New(c.Pool).EventMarkets(r.Context(), p)
	if err != nil {
		return nil, err
	}
	out := map[int64][]marketView{}
	for _, row := range rows {
		ms := out[row.EventID]
		if len(ms) == 0 || ms[len(ms)-1].ID != row.ID {
			ms = append(ms, marketView{ID: row.ID, Type: row.Type, Specifiers: row.Specifiers, Status: row.Status, Outcomes: []outcomeView{}})
		}
		if row.OutcomeID != nil {
			o := outcomeView{ID: *row.OutcomeID, Name: *row.Name}
			if odds, version, open := c.Prices.Get(o.ID); version > 0 {
				o.Odds, o.Version, o.Open = &odds, &version, open && !KickedOff(row.EventStatus, row.StartTime, time.Now())
			}
			ms[len(ms)-1].Outcomes = append(ms[len(ms)-1].Outcomes, o)
		}
		out[row.EventID] = ms
	}
	return out, nil
}

func mainMarket(ms []marketView) *marketView {
	for _, typ := range mainTypes {
		for i := range ms {
			if ms[i].Type == typ {
				return &ms[i]
			}
		}
	}
	return nil
}

// Cursor is a page's last row (an event, a bet): its time and id. ParseCursor reads it back.
func Cursor(at time.Time, id int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte(at.UTC().Format(time.RFC3339Nano) + "|" + strconv.FormatInt(id, 10)))
}

func ParseCursor(s string) (time.Time, int64, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	at, id, found := strings.Cut(string(raw), "|")
	if err != nil || !found {
		return time.Time{}, 0, false
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	n, nerr := strconv.ParseInt(id, 10, 64)
	return t, n, err == nil && nerr == nil
}

func invalid(w http.ResponseWriter, field string) {
	httpx.WriteProblem(w, http.StatusBadRequest, "VALIDATION", "Check the highlighted fields.", map[string]any{"fields": map[string]string{field: "invalid"}})
}

func notFound(w http.ResponseWriter) {
	httpx.WriteProblem(w, http.StatusNotFound, "NOT_FOUND", "Not found.", nil)
}

func internal(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "sports", "error", err.Error())
	httpx.WriteProblem(w, http.StatusInternalServerError, "INTERNAL", "Something went wrong. Please try again.", nil)
}
