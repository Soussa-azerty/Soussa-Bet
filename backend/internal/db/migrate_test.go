//go:build integration

package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
)

func TestMigrationsUpDownUp(t *testing.T) {
	// Roles are server-wide, so this test gets its own PostgreSQL.
	url := dbtest.NewServer(t)
	m, err := db.NewMigrator(url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = m.Close() }()
	if err := m.Up(); err != nil {
		t.Fatalf("up: %v", err)
	}
	if err := m.Down(); err != nil {
		t.Fatalf("down to 0: %v", err)
	}
	if err := m.Up(); err != nil {
		t.Fatalf("up again: %v", err)
	}
}

// TestCasinoKindsKeepsOldVirtualGames (0011): a database from before virtuals were dropped keeps its virtual games,
// all disabled, so the catalog sync never writes those rows again.
func TestCasinoKindsKeepsOldVirtualGames(t *testing.T) {
	url := dbtest.NewServer(t)
	m, err := db.NewMigrator(url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = m.Close() }()
	if err = m.Migrate(10); err != nil {
		t.Fatalf("migrate to 10: %v", err)
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, `INSERT INTO games (provider, provider_game_id, slug, title, studio, kind, rtp_variants, rtp_bp, synced_at, enabled)
		VALUES ('fake', 'v1', 'v1', 'Virtual Horses', '[Provider]', 'virtual', '{9600}', 9600, now(), true),
		       ('fake', 'v2', 'v2', 'Virtual Football', '[Provider]', 'virtual', '{9600}', 9600, now(), false),
		       ('fake', 's1', 's1', 'Bulldog Bonanza', '[Provider]', 'slots', '{9600}', 9600, now(), true)`); err != nil {
		t.Fatal(err)
	}
	if err := m.Up(); err != nil {
		t.Fatalf("up: %v", err)
	}
	var total, enabled int
	if err := conn.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE enabled) FROM games WHERE kind = 'virtual'`).Scan(&total, &enabled); err != nil {
		t.Fatal(err)
	}
	if total != 2 || enabled != 0 {
		t.Fatalf("virtual games after 0011: %d (%d enabled), want 2 (0 enabled)", total, enabled)
	}
	var slots bool
	if err := conn.QueryRow(ctx, `SELECT enabled FROM games WHERE slug = 's1'`).Scan(&slots); err != nil || !slots {
		t.Fatalf("the slots game after 0011: enabled = %v (%v), want still enabled", slots, err)
	}
}

func TestAppRoleCannotCreateTables(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err = conn.Exec(ctx, "SET ROLE app"); err != nil {
		t.Fatalf("SET ROLE app: %v", err)
	}
	_, err = conn.Exec(ctx, "CREATE TABLE sneaky (n int)")
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Fatalf("CREATE TABLE as app: err = %v, want 42501 insufficient_privilege", err)
	}
	_, _ = conn.Exec(ctx, "RESET ROLE")
}
