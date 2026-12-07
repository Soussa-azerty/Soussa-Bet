//go:build integration

package db_test

import (
	"context"
	"testing"

	"soussabet/backend/internal/db/dbtest"
)

// TestDemoMoneySchema (0015, casino extras piece 2): 0014's demo time is gone; a launch is real money unless marked
// demo; a player's play money per Tunis day never goes below 0 and only its balance changes; each demo wallet call
// is stored once and never changed, a tombstone holds no money and no player, and a debit is given back at most once.
func TestDemoMoneySchema(t *testing.T) {
	super := dbtest.New(t)
	app := dbtest.AsApp(t, super)
	ctx := context.Background()
	id := func(sql string, args ...any) int64 {
		t.Helper()
		var v int64
		if err := super.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	var gone bool
	if err := super.QueryRow(ctx, `SELECT to_regclass('demo_play_time') IS NULL`).Scan(&gone); err != nil || !gone {
		t.Errorf("demo_play_time still there (err %v)", err)
	}
	owner := id(`INSERT INTO accounts (public_id, role, display_name) VALUES ('OWNER', 'owner', 'Owner') RETURNING id`)
	sa := id(`INSERT INTO accounts (public_id, role, parent_id, ancestors, display_name) VALUES ('SA-01', 'super_admin', $1, ARRAY[$1]::bigint[], 'Tunis North') RETURNING id`, owner)
	counter := id(`INSERT INTO accounts (public_id, role, parent_id, ancestors, display_name) VALUES ('0142', 'admin', $2, ARRAY[$1, $2]::bigint[], 'Ariana Soghra') RETURNING id`, owner, sa)
	player := id(`INSERT INTO accounts (public_id, role, parent_id, ancestors, display_name) VALUES ('P-100001', 'player', $3, ARRAY[$1, $2, $3]::bigint[], 'Player') RETURNING id`, owner, sa, counter)
	game := id(`INSERT INTO games (provider, provider_game_id, slug, title, studio, kind, rtp_variants, rtp_bp, synced_at)
		VALUES ('fake', 'fake-bulldog-bonanza', 'bulldog-bonanza', 'Title', '[Provider]', 'slots', '{9600}', 9600, now()) RETURNING id`)

	if _, err := app.Exec(ctx, `INSERT INTO game_launches (token_hash, player_id, game_id, expires_at) VALUES ('hash-1', $1, $2, now())`, player, game); err != nil {
		t.Fatalf("a launch as app: %v", err)
	}
	var demo bool
	if err := super.QueryRow(ctx, `SELECT demo FROM game_launches WHERE token_hash = 'hash-1'`).Scan(&demo); err != nil || demo {
		t.Errorf("a launch without demo: demo = %v (err %v), want false", demo, err)
	}

	// Play money: the app adds a day's row and moves its balance, never below 0; nothing else changes.
	if _, err := app.Exec(ctx, `INSERT INTO demo_wallets (player_id, day, balance) VALUES ($1, '2026-11-28', 100000)`, player); err != nil {
		t.Fatalf("a day's play money as app: %v", err)
	}
	if _, err := app.Exec(ctx, `UPDATE demo_wallets SET balance = 0 WHERE player_id = $1`, player); err != nil {
		t.Errorf("move the balance as app: %v", err)
	}
	if _, err := app.Exec(ctx, `UPDATE demo_wallets SET balance = -1 WHERE player_id = $1`, player); !isCode(err, "23514") {
		t.Errorf("a negative balance: err = %v, want a check violation", err)
	}
	for _, sql := range []string{`UPDATE demo_wallets SET day = '2026-11-29'`, `DELETE FROM demo_wallets`} {
		if _, err := app.Exec(ctx, sql); !isCode(err, "42501") {
			t.Errorf("%s: err = %v, want permission denied", sql, err)
		}
	}

	// Demo wallet calls.
	txn := `INSERT INTO demo_wallet_txns (provider, provider_txn_id, type, tombstone, player_id, round_id, amount, ref_txn_id, balance_after)
		VALUES ('fake', $1, $2, $3, $4, $5, $6, $7, $8)`
	if _, err := app.Exec(ctx, txn, "d-1", "debit", false, player, "r-1", 1_000, nil, 99_000); err != nil {
		t.Fatalf("a debit as app: %v", err)
	}
	for _, bad := range []struct {
		name string
		args []any
	}{
		{"a debit of 0", []any{"d-2", "debit", false, player, "r-2", 0, nil, 99_000}},
		{"a tombstone with a player", []any{"d-3", "debit", true, player, nil, 0, nil, nil}},
		{"a rollback without its debit", []any{"rb-1", "rollback", false, player, nil, 1_000, nil, 100_000}},
		{"a credit without a round", []any{"c-1", "credit", false, player, nil, 1_000, nil, 100_000}},
		{"a negative amount", []any{"c-2", "credit", false, player, "r-1", -1, nil, 100_000}},
	} {
		if _, err := app.Exec(ctx, txn, bad.args...); !isCode(err, "23514") {
			t.Errorf("%s: err = %v, want a check violation", bad.name, err)
		}
	}
	if _, err := app.Exec(ctx, txn, "d-1", "credit", false, player, "r-1", 1_000, nil, 100_000); !isCode(err, "23505") {
		t.Errorf("a transaction ID twice: err = %v, want a unique violation", err)
	}
	if _, err := app.Exec(ctx, txn, "rb-2", "rollback", false, player, nil, 1_000, "d-1", 100_000); err != nil {
		t.Fatalf("a rollback that gives the debit back: %v", err)
	}
	if _, err := app.Exec(ctx, txn, "rb-3", "rollback", false, player, nil, 1_000, "d-1", 101_000); !isCode(err, "23505") {
		t.Errorf("a debit given back twice: err = %v, want a unique violation", err)
	}
	if _, err := app.Exec(ctx, txn, "rb-4", "rollback", false, player, nil, 0, "d-1", 100_000); err != nil {
		t.Errorf("a second rollback that gives nothing back: %v", err)
	}
	if _, err := app.Exec(ctx, txn, "d-5", "debit", true, nil, nil, 0, nil, nil); err != nil {
		t.Errorf("a tombstone: %v", err)
	}
	for _, sql := range []string{`UPDATE demo_wallet_txns SET amount = 0`, `DELETE FROM demo_wallet_txns`} {
		if _, err := app.Exec(ctx, sql); !isCode(err, "42501") {
			t.Errorf("%s: err = %v, want permission denied", sql, err)
		}
	}
}
