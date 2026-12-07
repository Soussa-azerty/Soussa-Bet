package dbtest

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Fault fails one query of a pool made by Faulty, standing in for a database that goes away mid-request: the
// query's context is cancelled before it's sent. FailAt picks the query; 0 fails none.
type Fault struct {
	at   atomic.Int64
	seen atomic.Int64
}

// FailAt makes the n-th query from now fail (0: none).
func (f *Fault) FailAt(n int) {
	f.at.Store(int64(n))
	f.seen.Store(0)
}

// Fired says whether the failing query was reached.
func (f *Fault) Fired() bool { at := f.at.Load(); return at > 0 && f.seen.Load() >= at }

func (f *Fault) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	if f.seen.Add(1) == f.at.Load() {
		done, cancel := context.WithCancel(ctx)
		cancel()
		return done
	}
	return ctx
}

func (f *Fault) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// Faulty is a second pool on like's database, as like's role, whose queries fail as its Fault says. Tests run an
// operation with FailAt(1), FailAt(2), … until it no longer fires, checking every failure is reported and nothing
// is half written.
func Faulty(t testing.TB, like *pgxpool.Pool) (*pgxpool.Pool, *Fault) {
	t.Helper()
	cfg := like.Config()
	f := &Fault{}
	cfg.ConnConfig.Tracer = f
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool, f
}
