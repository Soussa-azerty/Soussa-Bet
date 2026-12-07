package cashout

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/db"
	"soussabet/backend/internal/httpx"
)

// Expire gives back the hold of every code still waiting past its expiry at now (spec §5.7: expiry moves hold →
// cash), each in its own transaction, and returns how many it closed. The worker runs it every minute under its
// leader lock; checks and payouts refuse an expired code on their own meanwhile.
func Expire(ctx context.Context, pool *pgxpool.Pool, now time.Time) (int, error) {
	n := 0
	for {
		refs, err := New(pool).Expired(ctx, now)
		if err != nil || len(refs) == 0 {
			return n, err
		}
		for _, ref := range refs {
			err := db.WithTx(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
				k, err := lock(ctx, New(tx), LockCodeParams{Ref: ref})
				if err != nil {
					return err
				}
				_, err = release(ctx, tx, k, "expired", nil, now)
				return err
			})
			var p httpx.Problem
			switch {
			case err == nil:
				n++
			case errors.As(err, &p) && p.Code == "CONFLICT": // paid or cancelled since the list was read
			default:
				return n, err
			}
		}
	}
}
