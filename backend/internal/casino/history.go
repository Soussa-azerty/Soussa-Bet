package casino

import (
	"encoding/base64"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/office"
	"soussabet/backend/internal/reports"
)

const maxRounds = 200

type roundView struct {
	Round          string         `json:"round"`
	Game           string         `json:"game"`
	Slug           string         `json:"slug"`
	Kind           string         `json:"kind"`
	At             time.Time      `json:"at"`
	StakeMillimes  money.Millimes `json:"stakeMillimes"`
	WinMillimes    money.Millimes `json:"winMillimes"`
	UnpaidMillimes money.Millimes `json:"unpaidMillimes"` // a win over the monthly maximum, not paid
	Status         string         `json:"status"`
	CashedOutAt    *string        `json:"cashedOutAt,omitempty"`
	CrashedAt      *string        `json:"crashedAt,omitempty"`
}

type totalsView struct {
	StakeMillimes money.Millimes `json:"stakeMillimes"`
	WinMillimes   money.Millimes `json:"winMillimes"`
	Rounds        int64          `json:"rounds"`
}

// multiplier writes a crash multiplier kept ×100 as the frontend shows odds: "1.85".
func multiplier(c *int32) *string {
	if c == nil {
		return nil
	}
	s := fmt.Sprintf("%d.%02d", *c/100, *c%100)
	return &s
}

// rounds is GET /api/me/game-rounds?type&from&to&limit&cursor (the player): their rounds in the Tunis days asked for
// (today when absent), newest first, of the kinds asked for (type repeats; all when absent); with the period's
// totals for those kinds and its count of rounds per kind (the page's filter chips).
func (s *Service) rounds(w http.ResponseWriter, r *http.Request) {
	in := r.URL.Query()
	kinds := in["type"]
	for _, k := range kinds {
		if !slices.Contains(Kinds, k) {
			invalid(w, "type", "common.validation.range")
			return
		}
	}
	limit := 50
	if v := in.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxRounds {
			invalid(w, "limit", "common.validation.range")
			return
		}
		limit = n
	}
	beforeAt, beforeID := time.Unix(1<<40, 0), int64(math.MaxInt64)
	if c := in.Get("cursor"); c != "" {
		raw, err := base64.RawURLEncoding.DecodeString(c)
		at, id, found := strings.Cut(string(raw), "|")
		t, terr := time.Parse(time.RFC3339Nano, at)
		n, nerr := strconv.ParseInt(id, 10, 64)
		if err != nil || !found || terr != nil || nerr != nil {
			invalid(w, "cursor", "common.validation.cursor")
			return
		}
		beforeAt, beforeID = t, n
	}
	start, end, ok := reports.ReadPeriod(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	if kinds == nil { // every kind the casino offers: a round of one dropped since (virtuals) isn't shown
		kinds = Kinds
	}
	q := New(s.Pool)
	rows, err := q.Rounds(ctx, RoundsParams{PlayerID: actor.AccountID, StartAt: start, EndAt: end, Kinds: kinds,
		BeforeAt: beforeAt, BeforeID: beforeID, PageSize: int32(limit + 1)}) //nolint:gosec // ≤ maxRounds + 1
	if err != nil {
		internal(w, r, err)
		return
	}
	totals, err := q.RoundTotals(ctx, RoundTotalsParams{PlayerID: actor.AccountID, StartAt: start, EndAt: end, Kinds: kinds})
	if err != nil {
		internal(w, r, err)
		return
	}
	byKind, err := q.RoundCounts(ctx, RoundCountsParams{PlayerID: actor.AccountID, StartAt: start, EndAt: end})
	if err != nil {
		internal(w, r, err)
		return
	}
	out := map[string]any{}
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[limit-1]
		out["nextCursor"] = base64.RawURLEncoding.EncodeToString([]byte(last.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + strconv.FormatInt(last.ID, 10)))
	}
	items := make([]roundView, len(rows))
	for i, g := range rows {
		items[i] = roundView{Round: g.RoundID, Game: g.Title, Slug: g.Slug, Kind: g.Kind, At: g.CreatedAt.UTC(), Status: g.Status,
			StakeMillimes: money.Millimes(g.Stake), WinMillimes: money.Millimes(g.Win), UnpaidMillimes: money.Millimes(g.Unpaid),
			CashedOutAt: multiplier(g.CashedOutCenti), CrashedAt: multiplier(g.CrashedCenti)}
	}
	counts := map[string]int64{}
	for _, c := range byKind {
		if slices.Contains(Kinds, c.Kind) {
			counts[c.Kind] = c.Rounds
		}
	}
	out["items"], out["counts"] = items, counts
	out["totals"] = totalsView{StakeMillimes: money.Millimes(totals.Stake), WinMillimes: money.Millimes(totals.Win), Rounds: totals.Rounds}
	office.WriteJSON(w, out)
}
