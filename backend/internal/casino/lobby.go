package casino

import (
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/office"
)

const maxPage = 100

// gameView is a game as the lobby and the game page show it: provider is the game's studio (the lobby's provider
// filter); live tables carry their stake limits.
type gameView struct {
	Slug        string          `json:"slug"`
	Title       string          `json:"title"`
	Provider    string          `json:"provider"`
	Kind        string          `json:"kind"`
	Category    *string         `json:"category,omitempty"`
	Badge       *string         `json:"badge,omitempty"`
	Featured    bool            `json:"featured"`
	RTPBP       int32           `json:"rtpBP"`
	MinMillimes *money.Millimes `json:"minMillimes,omitempty"`
	MaxMillimes *money.Millimes `json:"maxMillimes,omitempty"`
}

func view(g GameRow) gameView {
	v := gameView{Slug: g.Slug, Title: g.Title, Provider: g.Studio, Kind: g.Kind, Category: g.Category, Badge: g.Badge,
		Featured: g.Featured, RTPBP: g.RtpBp}
	if g.MinMillimes != nil && g.MaxMillimes != nil {
		lo, hi := money.Millimes(*g.MinMillimes), money.Millimes(*g.MaxMillimes)
		v.MinMillimes, v.MaxMillimes = &lo, &hi
	}
	return v
}

// lobby is GET /api/games?kind&category&provider&q&featured&limit&cursor (anyone): enabled games in catalog order;
// q matches the title, any case. nextCursor, when present, gives the next page.
func (s *Service) lobby(w http.ResponseWriter, r *http.Request) {
	in := r.URL.Query()
	p := LobbyParams{PageSize: maxPage + 1}
	optional := map[string]**string{"kind": &p.Kind, "category": &p.Category, "provider": &p.Studio, "q": &p.Q}
	for name, dst := range optional {
		if v := strings.TrimSpace(in.Get(name)); v != "" {
			*dst = &v
		}
	}
	switch {
	case p.Kind != nil && !slices.Contains(Kinds, *p.Kind):
		invalid(w, "kind", "common.validation.range")
		return
	case p.Q != nil && len(*p.Q) > 100:
		invalid(w, "q", "common.validation.tooLong")
		return
	}
	switch in.Get("featured") {
	case "", "false":
	case "true":
		p.FeaturedOnly = true
	default:
		invalid(w, "featured", "common.validation.range")
		return
	}
	limit := maxPage
	if v := in.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxPage {
			invalid(w, "limit", "common.validation.range")
			return
		}
		limit = n
	}
	p.PageSize = int32(limit + 1) //nolint:gosec // ≤ maxPage + 1
	if c := in.Get("cursor"); c != "" {
		raw, err := base64.RawURLEncoding.DecodeString(c)
		after, perr := strconv.ParseInt(string(raw), 10, 64)
		if err != nil || perr != nil || after < 0 {
			invalid(w, "cursor", "common.validation.cursor")
			return
		}
		p.After = after
	}
	rows, err := New(s.Pool).Lobby(r.Context(), p)
	if err != nil {
		internal(w, r, err)
		return
	}
	out := map[string]any{}
	if len(rows) > limit {
		rows = rows[:limit]
		out["nextCursor"] = base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(rows[limit-1].ID, 10)))
	}
	items := make([]gameView, len(rows))
	for i, g := range rows {
		items[i] = view(g)
	}
	out["items"] = items
	office.WriteJSON(w, out)
}

// game is GET /api/games/{slug} (anyone): an enabled game, with its RTP and a live table's limits.
func (s *Service) game(w http.ResponseWriter, r *http.Request) {
	g, err := New(s.Pool).GameBySlug(r.Context(), r.PathValue("slug"))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		httpx.WriteProblem(w, http.StatusNotFound, "NOT_FOUND", "Not found.", nil)
	case err != nil:
		internal(w, r, err)
	default:
		office.WriteJSON(w, view(g))
	}
}

func invalid(w http.ResponseWriter, field, key string) {
	httpx.WriteProblem(w, http.StatusBadRequest, "VALIDATION", "Check the highlighted fields.", map[string]any{"fields": map[string]string{field: key}})
}

func internal(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "casino", "error", err.Error())
	httpx.WriteProblem(w, http.StatusInternalServerError, "INTERNAL", "Something went wrong. Please try again.", nil)
}
