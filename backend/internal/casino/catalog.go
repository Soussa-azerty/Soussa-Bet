package casino

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/db"
	"soussabet/backend/internal/money"
)

var errEmptyCatalog = errors.New("casino: the aggregator listed no games; the catalog is left as it was")

// Sync makes provider's games match agg's catalog (spec §5.13): listed games are added or brought up to date and
// enabled, the rest disabled, never deleted (rounds and favourites point at them). An empty catalog is refused, so an
// aggregator's glitch can't empty the lobby. The worker runs it every 15 minutes, on the leader only.
// shortcut: one game that can't be stored (its slug already another game's) fails the whole sync; per-game skipping
// when a real aggregator's catalog shows it's needed.
func Sync(ctx context.Context, pool *pgxpool.Pool, agg Aggregator, provider string, now time.Time) error {
	games, err := agg.Catalog(ctx)
	if err != nil {
		return fmt.Errorf("casino: catalog: %w", err)
	}
	// Only the kinds the lobby offers (virtuals were dropped in M10): one stored before is disabled with the unlisted.
	games = slices.DeleteFunc(slices.Clone(games), func(g Game) bool { return !slices.Contains(Kinds, g.Kind) })
	if len(games) == 0 {
		return errEmptyCatalog
	}
	return db.WithTx(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		q := New(tx)
		listed := make([]string, len(games))
		for i, g := range games {
			listed[i] = g.ID
			variants := make([]int32, len(g.RTPVariants))
			for j, v := range g.RTPVariants {
				variants[j] = int32(v) //nolint:gosec // basis points, ≤ 10 000 (games_rtp CHECK)
			}
			if err := q.UpsertGame(ctx, UpsertGameParams{Provider: provider, ProviderGameID: g.ID, Slug: g.Slug, Title: g.Title,
				Studio: g.Provider, Kind: g.Kind, Category: orNil(g.Category), Badge: orNil(g.Badge), Featured: g.Featured,
				RtpVariants: variants, RtpBp: int32(g.RTPBP), MinMillimes: millimesOrNil(g.MinMillimes), //nolint:gosec // as above
				MaxMillimes: millimesOrNil(g.MaxMillimes), SyncedAt: now}); err != nil {
				return fmt.Errorf("casino: game %s: %w", g.Slug, err)
			}
		}
		return q.DisableMissing(ctx, DisableMissingParams{SyncedAt: now, Provider: provider, Listed: listed})
	})
}

func orNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func millimesOrNil(m money.Millimes) *int64 {
	if m == 0 {
		return nil
	}
	v := int64(m)
	return &v
}
