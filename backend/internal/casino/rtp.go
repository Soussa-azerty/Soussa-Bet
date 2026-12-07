package casino

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/office"
	"soussabet/backend/internal/settings"
)

var errNoRTPAggregator = errors.New("casino: no aggregator to send RTP choices to")

// RTP is the RTP page's game side (spec §5.13): the owner picks among each game's certified variants; the choice is
// pushed to the aggregator, and a game the aggregator can't change shows read-only from then on.
type RTP struct {
	Aggregator Aggregator
	Provider   string
}

type rtpGame struct {
	Slug     string  `json:"slug"`
	Title    string  `json:"title"`
	Kind     string  `json:"kind"`
	Variants []int32 `json:"variants"`
	RTPBP    int32   `json:"rtpBP"`
	Editable bool    `json:"editable"`
}

// rtpPush is one RTP the aggregator is asked for once the owner's save has committed.
type rtpPush struct {
	id     int64
	gameID string
	slug   string
	bp     int
}

// Plan checks every choice inside the owner's save (a game of this aggregator, one of its certified variants, and
// unchanged when the game is read-only) and plans what to ask the aggregator for once the save has committed: each
// choice not in force yet, and for every other game the certified variant nearest the network target within the
// guardrails. A choice removed from the page leaves its game to the target.
func (p *RTP) Plan(ctx context.Context, tx pgx.Tx, old map[string]int, rtp settings.RTP) (any, error) {
	q := New(tx)
	var plan []rtpPush
	for _, slug := range slices.Sorted(maps.Keys(rtp.Overrides)) {
		g, err := q.GameForRTP(ctx, GameForRTPParams{Slug: slug, Provider: p.Provider})
		bp, was := rtp.Overrides[slug], old[slug]
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return nil, office.Invalid("rtp.overrides", "common.validation.range")
		case err != nil:
			return nil, err
		case !slices.Contains(g.RtpVariants, int32(bp)) || (!g.RtpEditable && was != bp): //nolint:gosec // basis points
			return nil, office.Invalid("rtp.overrides", "common.validation.range")
		}
		if g.RtpEditable && int32(bp) != g.RtpBp { //nolint:gosec // basis points
			plan = append(plan, rtpPush{id: g.ID, gameID: g.ProviderGameID, slug: slug, bp: bp})
		}
	}
	if rtp.TargetBP == nil {
		return plan, nil
	}
	games, err := q.RTPGames(ctx)
	if err != nil {
		return nil, err
	}
	for _, g := range games {
		if _, chosen := rtp.Overrides[g.Slug]; chosen || g.Provider != p.Provider || !g.RtpEditable {
			continue
		}
		if bp, ok := nearest(g.RtpVariants, *rtp.TargetBP, rtp.FloorBP, rtp.CeilingBP); ok && bp != g.RtpBp {
			plan = append(plan, rtpPush{id: g.ID, gameID: g.ProviderGameID, slug: g.Slug, bp: int(bp)})
		}
	}
	return plan, nil
}

// nearest is the variant nearest target inside the guardrails (the lower one on a tie); none when no variant fits.
func nearest(variants []int32, target int, floor, ceiling *int) (int32, bool) {
	var best int32
	found := false
	for _, v := range variants {
		if (floor != nil && int(v) < *floor) || (ceiling != nil && int(v) > *ceiling) {
			continue
		}
		d, bd := abs(int(v)-target), abs(int(best)-target)
		if !found || d < bd || (d == bd && v < best) {
			best, found = v, true
		}
	}
	return best, found
}

func abs(n int) int { return max(n, -n) }

// Push asks the aggregator for each planned RTP, outside any transaction (up to 5 s each, so a slow aggregator holds
// no lock): applied, it's recorded as in force; refused as unsupported, the game turns read-only; any other failure
// leaves the game as it was, and the next save asks again.
// shortcut: one game at a time in the owner's request; a target change over thousands of games wants a background job.
func (p *RTP) Push(ctx context.Context, pool *pgxpool.Pool, plan any) {
	q := New(pool)
	pushes, _ := plan.([]rtpPush)
	for _, c := range pushes {
		var err error
		switch err = p.push(ctx, c.gameID, c.bp); {
		case err == nil:
			err = q.SetRTPInForce(ctx, SetRTPInForceParams{RtpBp: int32(c.bp), ID: c.id}) //nolint:gosec // basis points
		case errors.Is(err, ErrUnsupported):
			err = q.SetRTPReadOnly(ctx, c.id)
		default:
			slog.WarnContext(ctx, "casino: RTP choice not applied", "game", c.slug, "rtpBP", c.bp, "error", err.Error())
			continue
		}
		if err != nil {
			slog.ErrorContext(ctx, "casino: RTP applied but not recorded", "game", c.slug, "rtpBP", c.bp, "error", err.Error())
		}
	}
}

func (p *RTP) push(ctx context.Context, gameID string, bp int) error {
	if p.Aggregator == nil {
		return errNoRTPAggregator
	}
	ctx, cancel := context.WithTimeout(ctx, launchTimeout)
	defer cancel()
	return p.Aggregator.SetRTP(ctx, gameID, bp)
}

// List is every enabled game with its certified variants, the one in force and whether the owner can change it.
func (p *RTP) List(ctx context.Context, tx pgx.Tx) (any, error) {
	rows, err := New(tx).RTPGames(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]rtpGame, len(rows))
	for i, g := range rows {
		out[i] = rtpGame{Slug: g.Slug, Title: g.Title, Kind: g.Kind, Variants: g.RtpVariants, RTPBP: g.RtpBp, Editable: g.RtpEditable}
	}
	return out, nil
}
