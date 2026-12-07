package casino

import (
	"errors"
	"math/big"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/office"
	"soussabet/backend/internal/settings"
)

const (
	// flagStake: a player is flagged only past 50 TND staked in the period (spec 2026-11-28 §4: one lucky spin isn't a
	// pattern).
	flagStake = money.Millimes(50_000)
	// shortcut: the first 200 players (flagged first); page the report when players run to thousands.
	maxReturnRows = 200
)

type returnView struct {
	Rounds         int64          `json:"rounds"`
	StakedMillimes money.Millimes `json:"stakedMillimes"`
	WonMillimes    money.Millimes `json:"wonMillimes"`
	RTPBP          *int64         `json:"rtpBP,omitempty"`
}

// rtpOf is won × 10 000 ÷ staked in basis points, floored, exactly (math/big: no overflow, no float); none when
// nothing was staked.
func rtpOf(staked, won int64) *int64 {
	if staked <= 0 {
		return nil
	}
	v := new(big.Int).Div(new(big.Int).Mul(big.NewInt(won), big.NewInt(10_000)), big.NewInt(staked)).Int64()
	return &v
}

// reportSince is the period's start: ?days=7, 30 or 90 (7 when absent); false once it has answered a refusal.
func (s *Service) reportSince(w http.ResponseWriter, r *http.Request) (time.Time, int, bool) {
	days := map[string]int{"": 7, "7": 7, "30": 30, "90": 90}[r.URL.Query().Get("days")]
	if days == 0 {
		invalid(w, "days", "common.validation.range")
		return time.Time{}, 0, false
	}
	return s.Now().Add(-time.Duration(days) * 24 * time.Hour), days, true
}

// playerReturns is GET /api/office/rtp/players?days=7|30|90 (the owner): each player's real return over the period
// with the owner's flags; flagged players first, then by staked.
func (s *Service) playerReturns(w http.ResponseWriter, r *http.Request) {
	since, days, ok := s.reportSince(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	set, err := settings.Get(ctx, s.Pool)
	if err != nil {
		internal(w, r, err)
		return
	}
	rows, err := New(s.Pool).PlayerReturns(ctx, since)
	if err != nil {
		internal(w, r, err)
		return
	}
	type playerView struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Counter string `json:"counter"`
		returnView
		Flagged bool `json:"flagged"`
	}
	lo, hi := set.RTP.PlayerMinBP, set.RTP.PlayerMaxBP
	players := make([]playerView, 0, len(rows))
	for _, row := range rows {
		p := playerView{ID: row.PublicID, Name: row.DisplayName, Counter: row.Counter,
			returnView: returnView{Rounds: row.Rounds, StakedMillimes: money.Millimes(row.Staked), WonMillimes: money.Millimes(row.Won), RTPBP: rtpOf(row.Staked, row.Won)}}
		p.Flagged = p.StakedMillimes >= flagStake && p.RTPBP != nil &&
			((lo != nil && *p.RTPBP < int64(*lo)) || (hi != nil && *p.RTPBP > int64(*hi)))
		players = append(players, p)
	}
	// Flagged first; the query's order (most staked) within each.
	slices.SortStableFunc(players, func(a, b playerView) int {
		switch {
		case a.Flagged == b.Flagged:
			return 0
		case a.Flagged:
			return -1
		default:
			return 1
		}
	})
	office.WriteJSON(w, map[string]any{"days": days, "playerMinBP": lo, "playerMaxBP": hi, "players": players[:min(len(players), maxReturnRows)]})
}

// playerGameReturns is GET /api/office/rtp/players/{id}?days= (the owner): one player's real return by game.
func (s *Service) playerGameReturns(w http.ResponseWriter, r *http.Request) {
	since, days, ok := s.reportSince(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	q := New(s.Pool)
	player, err := q.PlayerByPublicID(ctx, r.PathValue("id"))
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteProblem(w, http.StatusNotFound, "NOT_FOUND", "Not found.", nil)
		return
	}
	if err != nil {
		internal(w, r, err)
		return
	}
	rows, err := q.PlayerGameReturns(ctx, PlayerGameReturnsParams{PlayerID: player, Since: since})
	if err != nil {
		internal(w, r, err)
		return
	}
	type gameReturn struct {
		Slug  string `json:"slug"`
		Title string `json:"title"`
		returnView
	}
	games := make([]gameReturn, 0, len(rows))
	for _, row := range rows {
		games = append(games, gameReturn{Slug: row.Slug, Title: row.Title,
			returnView: returnView{Rounds: row.Rounds, StakedMillimes: money.Millimes(row.Staked), WonMillimes: money.Millimes(row.Won), RTPBP: rtpOf(row.Staked, row.Won)}})
	}
	office.WriteJSON(w, map[string]any{"days": days, "games": games})
}
