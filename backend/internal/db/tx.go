package db

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const maxRetries = 3

// WithTx runs fn in a transaction and commits it. A serialization failure (40001) or deadlock (40P01) is retried
// up to 3 times with jitter, so fn must be safe to run again from the start; any other error rolls back and
// is returned as is.
func WithTx(ctx context.Context, pool *pgxpool.Pool, opts pgx.TxOptions, fn func(pgx.Tx) error) error {
	for attempt := 0; ; attempt++ {
		err := pgx.BeginTxFunc(ctx, pool, opts, fn)
		if err == nil || attempt == maxRetries || !retryable(err) {
			return err
		}
		wait := time.Duration(attempt+1)*10*time.Millisecond + time.Duration(rand.Int64N(int64(10*time.Millisecond))) //nolint:gosec // jitter, not a secret
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}

func retryable(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "40001" || pgErr.Code == "40P01")
}
