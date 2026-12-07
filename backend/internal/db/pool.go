// Package db opens the PostgreSQL pool, runs transactions with retries and applies the migrations.
package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Open connects a pool and checks it. Every session gets application_name, a 5 s statement timeout and a 10 s
// idle-in-transaction timeout. The pool size comes from the URL's pool_max_conns. Queries are traced and the pool
// reports its connections through the global OpenTelemetry providers (telemetry.Init).
func Open(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database URL: %w", err)
	}
	params := cfg.ConnConfig.RuntimeParams
	params["application_name"] = "soussabet"
	params["statement_timeout"] = "5000"
	params["idle_in_transaction_session_timeout"] = "10000"
	cfg.ConnConfig.Tracer = queryTracer{}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open database pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	if err := observePool(pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("pool metrics: %w", err)
	}
	return pool, nil
}
