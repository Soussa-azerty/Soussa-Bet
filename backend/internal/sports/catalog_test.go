//go:build integration

package sports_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/sports"
)

type quote struct {
	odds    money.OddsCenti
	version int64
	open    bool
}

// cache stands in for prices.Cache.
type cache map[int64]quote

func (c cache) Get(outcome int64) (money.OddsCenti, int64, bool) {
	q := c[outcome]
	return q.odds, q.version, q.open
}

// fixtures is the sports page's sample: football (two featured leagues), basketball and tennis; f4 has finished.
type fixtures struct {
	tnL1, ucl               int64
	f1, f2, f3, f4, b1, t1  int64
	f1Main, f1Total, f1BTTS int64
	f1Home, f1Draw, f1Away  int64
	t1Main, t1Home, t1Away  int64
}

func seed(t *testing.T, super *pgxpool.Pool) fixtures {
	t.Helper()
	ctx := context.Background()
	id := func(sql string, args ...any) int64 {
		t.Helper()
		var v int64
		if err := super.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	if _, err := super.Exec(ctx, `INSERT INTO sports (key) VALUES ('football'), ('basketball'), ('tennis')`); err != nil {
		t.Fatal(err)
	}
	comp := func(pid, sport, category, name string, rank any) int64 {
		return id(`INSERT INTO competitions (provider, provider_id, sport, category, name, featured_rank) VALUES ('fake', $1, $2, $3, $4, $5) RETURNING id`, pid, sport, category, name, rank)
	}
	var k fixtures
	k.tnL1, k.ucl = comp("tn-l1", "football", "Tunisia", "Ligue 1", 2), comp("ucl", "football", "", "Champions League", 1)
	nba, atp := comp("nba", "basketball", "", "NBA", nil), comp("atp", "tennis", "ATP", "Shanghai", nil)
	now := time.Now().Truncate(time.Second)
	event := func(pid string, comp int64, status string, start time.Duration) int64 {
		var home, away any
		if status != "not_started" {
			home, away = 1, 0
		}
		return id(`INSERT INTO events (provider, provider_id, competition_id, home, away, start_time, status, score_home, score_away)
			VALUES ('fake', $1, $2, 'Home '||$1, 'Away '||$1, $3, $4, $5, $6) RETURNING id`, pid, comp, now.Add(start), status, home, away)
	}
	k.f1, k.b1 = event("f1", k.tnL1, "live", -time.Hour), event("b1", nba, "live", -30*time.Minute)
	k.f2, k.f3, k.t1 = event("f2", k.ucl, "not_started", time.Hour), event("f3", k.tnL1, "not_started", 2*time.Hour), event("t1", atp, "not_started", 3*time.Hour)
	k.f4 = event("f4", k.tnL1, "finished", -3*time.Hour)
	market := func(event int64, pid, typ, specifiers, status string) int64 {
		return id(`INSERT INTO markets (provider, provider_id, event_id, type, specifiers, status) VALUES ('fake', $1, $2, $3, $4, $5) RETURNING id`, pid, event, typ, specifiers, status)
	}
	outcome := func(market int64, pid string) int64 {
		return id(`INSERT INTO outcomes (market_id, provider_id, name) VALUES ($1, $2, $2) RETURNING id`, market, pid)
	}
	k.f1Total = market(k.f1, "f1/total", "total", "2.5", "open") // stored first: the main market is found by its type
	k.f1Main, k.f1BTTS = market(k.f1, "f1/1x2", "1x2", "", "open"), market(k.f1, "f1/btts", "btts", "", "suspended")
	k.f1Home, k.f1Draw, k.f1Away = outcome(k.f1Main, "1"), outcome(k.f1Main, "X"), outcome(k.f1Main, "2")
	outcome(k.f1Total, "over")
	market(k.f2, "f2/1x2", "1x2", "", "open")
	k.t1Main = market(k.t1, "t1/winner", "winner", "", "open")
	k.t1Home, k.t1Away = outcome(k.t1Main, "1"), outcome(k.t1Main, "2")
	return k
}

func newServer(t *testing.T, prices sports.Prices) (*pgxpool.Pool, *authtest.Browser) {
	t.Helper()
	super := dbtest.New(t)
	mux := http.NewServeMux()
	(&sports.Catalog{Pool: dbtest.AsApp(t, super), Prices: prices}).Routes(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return super, authtest.Anonymous(t, srv.URL, "localhost", "196.203.1.15")
}

// same compares a decoded answer with what's expected through their JSON (the answer's numbers decode as floats).
func same(got, want any) bool {
	g, _ := json.Marshal(got)
	w, _ := json.Marshal(want)
	return string(g) == string(w)
}

func ids(r authtest.Reply) []int64 {
	items, _ := r.Body["items"].([]any)
	var out []int64
	for _, it := range items {
		raw, _ := json.Marshal(it.(map[string]any)["id"])
		n, _ := strconv.ParseInt(string(raw), 10, 64)
		out = append(out, n)
	}
	return out
}

// TestEventFiltersMatchSportsPage (plan Task 11.4): the sports page's filters — the sport picker with "All" (the
// A–Z list picks a sport too), Live now and Starting soon, a top league's chip, the top leagues together — list live
// and upcoming events by start time, a page at a time; finished events never. Each comes with its main market (1x2,
// else winner) at the cache's prices and its count of open markets (+N more).
func TestEventFiltersMatchSportsPage(t *testing.T) {
	doc := authtest.Contract(t, "../../api/openapi.yaml")
	c := cache{}
	super, b := newServer(t, c)
	k := seed(t, super)
	c[k.f1Home] = quote{145, 7, true}
	c[k.f1Draw] = quote{390, 7, true}
	c[k.f1Away] = quote{725, 8, false} // priced, not taking bets
	c[k.t1Home] = quote{155, 3, true}

	r := b.Do(http.MethodGet, "/api/sports", nil, "")
	authtest.Check(t, doc, http.MethodGet, "/sports", r)
	wantSports := []any{
		map[string]any{"key": "basketball", "events": 1.0, "live": 1.0},
		map[string]any{"key": "football", "events": 3.0, "live": 1.0},
		map[string]any{"key": "tennis", "events": 1.0, "live": 0.0},
	}
	if !reflect.DeepEqual(r.Body["sports"], wantSports) {
		t.Errorf("sports: %v, want %v", r.Body["sports"], wantSports)
	}
	if leagues, _ := r.Body["topLeagues"].([]any); len(leagues) != 2 || leagues[0].(map[string]any)["name"] != "Champions League" ||
		leagues[1].(map[string]any)["category"] != "Tunisia" {
		t.Errorf("top leagues: %v, want Champions League then Tunisia · Ligue 1", r.Body["topLeagues"])
	}

	comp := strconv.FormatInt(k.tnL1, 10)
	for query, want := range map[string][]int64{
		"":                          {k.f1, k.b1, k.f2, k.f3, k.t1},
		"?sport=football":           {k.f1, k.f2, k.f3},
		"?live=true":                {k.f1, k.b1},
		"?live=false":               {k.f2, k.f3, k.t1},
		"?sport=football&live=true": {k.f1},
		"?competition=" + comp:      {k.f1, k.f3},
		"?featured=true":            {k.f1, k.f2, k.f3},
		"?sport=cricket":            nil,
	} {
		page := b.Do(http.MethodGet, "/api/events"+query, nil, "")
		authtest.Check(t, doc, http.MethodGet, "/events", page)
		if got := ids(page); !reflect.DeepEqual(got, want) {
			t.Errorf("GET /api/events%s: %v, want %v", query, got, want)
		}
	}

	var pages [][]int64
	for cursor := ""; ; {
		page := b.Do(http.MethodGet, "/api/events?limit=2"+cursor, nil, "")
		authtest.Check(t, doc, http.MethodGet, "/events", page)
		pages = append(pages, ids(page))
		next, _ := page.Body["nextCursor"].(string)
		if next == "" || len(pages) > 5 {
			break
		}
		cursor = "&cursor=" + next
	}
	if want := [][]int64{{k.f1, k.b1}, {k.f2, k.f3}, {k.t1}}; !reflect.DeepEqual(pages, want) {
		t.Errorf("pages of 2: %v, want %v", pages, want)
	}

	r = b.Do(http.MethodGet, "/api/events?live=true", nil, "")
	items, _ := r.Body["items"].([]any)
	f1, b1 := items[0].(map[string]any), items[1].(map[string]any)
	wantMain := map[string]any{"id": k.f1Main, "type": "1x2", "specifiers": "", "status": "open", "outcomes": []any{
		map[string]any{"id": k.f1Home, "name": "1", "oddsCenti": 145, "version": 7, "open": true},
		map[string]any{"id": k.f1Draw, "name": "X", "oddsCenti": 390, "version": 7, "open": true},
		map[string]any{"id": k.f1Away, "name": "2", "oddsCenti": 725, "version": 8, "open": false},
	}}
	if !same(f1["main"], wantMain) || f1["openMarkets"] != 2.0 || !same(f1["score"], map[string]any{"home": 1, "away": 0}) {
		t.Errorf("f1: main %v, openMarkets %v, score %v", f1["main"], f1["openMarkets"], f1["score"])
	}
	if _, ok := b1["main"]; ok || b1["openMarkets"] != 0.0 {
		t.Errorf("b1 (no markets): main %v, openMarkets %v, want none and 0", b1["main"], b1["openMarkets"])
	}
	r = b.Do(http.MethodGet, "/api/events?sport=tennis", nil, "")
	if items, _ := r.Body["items"].([]any); len(items) != 1 || items[0].(map[string]any)["main"].(map[string]any)["type"] != "winner" {
		t.Errorf("t1's main market: %s, want its winner market", r.Raw)
	} else if _, scored := items[0].(map[string]any)["score"]; scored {
		t.Error("a match not started has a score")
	}

	for _, bad := range []string{"live=maybe", "featured=x", "competition=0", "competition=x", "limit=0", "limit=101", "cursor=garbage"} {
		if r := b.Do(http.MethodGet, "/api/events?"+bad, nil, ""); r.Status != http.StatusBadRequest || r.Code() != "VALIDATION" {
			t.Errorf("?%s: %d %s, want 400 VALIDATION", bad, r.Status, r.Raw)
		}
	}
}

// TestEventDetail: an event's page has every market, its outcomes at the cache's prices (none without one); a
// finished event is still there (my bets link to it); an unknown one is 404.
func TestEventDetail(t *testing.T) {
	doc := authtest.Contract(t, "../../api/openapi.yaml")
	c := cache{}
	super, b := newServer(t, c)
	k := seed(t, super)
	c[k.f1Home] = quote{145, 7, true}

	r := b.Do(http.MethodGet, "/api/events/"+strconv.FormatInt(k.f1, 10), nil, "")
	authtest.Check(t, doc, http.MethodGet, "/events/{id}", r)
	markets, _ := r.Body["markets"].([]any)
	var got []string
	for _, m := range markets {
		m := m.(map[string]any)
		got = append(got, m["type"].(string)+"/"+m["status"].(string))
	}
	if want := []string{"total/open", "1x2/open", "btts/suspended"}; !reflect.DeepEqual(got, want) || r.Body["home"] != "Home f1" {
		t.Fatalf("f1's markets: %v, want %v (%s)", got, want, r.Raw)
	}
	draw := markets[1].(map[string]any)["outcomes"].([]any)[1].(map[string]any)
	if _, priced := draw["oddsCenti"]; priced || draw["open"] != false {
		t.Errorf("an outcome without a price: %v", draw)
	}
	// A pre-match event past its start time that the feed hasn't put in play takes no bets (S6 review): its prices
	// show, closed, as bet placement refuses them.
	c[k.t1Home] = quote{150, 3, true}
	if _, err := super.Exec(context.Background(), `UPDATE events SET start_time = now() - interval '1 minute' WHERE id = $1`, k.t1); err != nil {
		t.Fatal(err)
	}
	r = b.Do(http.MethodGet, "/api/events/"+strconv.FormatInt(k.t1, 10), nil, "")
	authtest.Check(t, doc, http.MethodGet, "/events/{id}", r)
	home := r.Body["markets"].([]any)[0].(map[string]any)["outcomes"].([]any)[0].(map[string]any)
	if home["oddsCenti"] != 150.0 || home["open"] != false {
		t.Errorf("a kicked-off pre-match outcome: %v, want priced 150 and closed", home)
	}
	if r := b.Do(http.MethodGet, "/api/events/"+strconv.FormatInt(k.f4, 10), nil, ""); r.Status != http.StatusOK || r.Body["status"] != "finished" {
		t.Errorf("the finished event: %d %s", r.Status, r.Raw)
	}
	for _, bad := range []string{"999999", "abc", "0"} {
		r := b.Do(http.MethodGet, "/api/events/"+bad, nil, "")
		authtest.Check(t, doc, http.MethodGet, "/events/{id}", r)
		if r.Status != http.StatusNotFound || r.Code() != "NOT_FOUND" {
			t.Errorf("/api/events/%s: %d %s, want 404 NOT_FOUND", bad, r.Status, r.Raw)
		}
	}
}
