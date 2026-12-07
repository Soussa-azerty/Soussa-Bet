//go:build integration

package db_test

import (
	"context"
	"testing"

	"soussabet/backend/internal/db/dbtest"
)

// TestCasinoSchema (plan Task 10.2): a game's kind, RTP and table limits hold together and a game is disabled, never
// deleted; a launch token is stored once; a round is one player's (a live table's round is shared by its players);
// each provider transaction is stored once, a tombstone holds no money, and a debit is given back at most once. The
// app writes wallet transactions but never changes them, and GR- references come from their own sequence.
func TestCasinoSchema(t *testing.T) {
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
	owner := id(`INSERT INTO accounts (public_id, role, display_name) VALUES ('OWNER', 'owner', 'Owner') RETURNING id`)
	sa := id(`INSERT INTO accounts (public_id, role, parent_id, ancestors, display_name) VALUES ('SA-01', 'super_admin', $1, ARRAY[$1]::bigint[], 'Tunis North') RETURNING id`, owner)
	counter := id(`INSERT INTO accounts (public_id, role, parent_id, ancestors, display_name) VALUES ('0142', 'admin', $2, ARRAY[$1, $2]::bigint[], 'Ariana Soghra') RETURNING id`, owner, sa)
	player := func(publicID string) int64 {
		return id(`INSERT INTO accounts (public_id, role, parent_id, ancestors, display_name) VALUES ($4, 'player', $3, ARRAY[$1, $2, $3]::bigint[], 'Player') RETURNING id`, owner, sa, counter, publicID)
	}
	yassine, amira := player("P-100001"), player("P-100002")

	// Games: the catalog sync inserts and updates them as app.
	game := `INSERT INTO games (provider, provider_game_id, slug, title, studio, kind, category, rtp_variants, rtp_bp, min_millimes, max_millimes, synced_at)
		VALUES ('fake', $1, $2, 'Title', '[Provider]', $3, $4, $5, $6, $7, $8, now())`
	type g struct {
		id, slug, kind string
		category       any
		variants       []int32
		rtp            int32
		min, max       any
	}
	addGame := func(r g) error {
		_, err := app.Exec(ctx, game, r.id, r.slug, r.kind, r.category, r.variants, r.rtp, r.min, r.max)
		return err
	}
	for _, ok := range []g{
		{"fake-bulldog-bonanza", "bulldog-bonanza", "slots", nil, []int32{9_200, 9_600}, 9_600, nil, nil},
		{"fake-blackjack-vip", "blackjack-vip", "live", "blackjack", []int32{9_730}, 9_730, 50_000, 10_000_000},
	} {
		if err := addGame(ok); err != nil {
			t.Fatalf("%s as app: %v", ok.slug, err)
		}
	}
	for _, bad := range []struct {
		name string
		r    g
	}{
		{"an unknown kind", g{"fake-x1", "x1", "bingo", nil, []int32{9_600}, 9_600, nil, nil}},
		{"an RTP that isn't one of its variants", g{"fake-x2", "x2", "slots", nil, []int32{9_200, 9_600}, 9_400, nil, nil}},
		{"no RTP variants", g{"fake-x3", "x3", "slots", nil, []int32{}, 9_600, nil, nil}},
		{"an RTP over 100 %", g{"fake-x4", "x4", "slots", nil, []int32{10_001}, 10_001, nil, nil}},
		{"a live table without limits", g{"fake-x5", "x5", "live", "roulette", []int32{9_730}, 9_730, nil, nil}},
		{"a maximum below the minimum", g{"fake-x6", "x6", "live", "roulette", []int32{9_730}, 9_730, 5_000, 1_000}},
		{"a slot with table limits", g{"fake-x7", "x7", "slots", nil, []int32{9_600}, 9_600, 1_000, 5_000}},
		{"a slot with only a minimum", g{"fake-x8", "x8", "slots", nil, []int32{9_600}, 9_600, 1_000, nil}},
		{"a virtual game (dropped in M10, 0011)", g{"fake-x9", "x9", "virtual", "horses", []int32{9_600}, 9_600, nil, nil}},
	} {
		if err := addGame(bad.r); !isCode(err, "23514") {
			t.Errorf("%s: err = %v, want a check violation", bad.name, err)
		}
	}
	for _, dup := range []g{
		{"fake-other", "bulldog-bonanza", "slots", nil, []int32{9_600}, 9_600, nil, nil},
		{"fake-bulldog-bonanza", "other-slug", "slots", nil, []int32{9_600}, 9_600, nil, nil},
	} {
		if err := addGame(dup); !isCode(err, "23505") {
			t.Errorf("game %s/%s twice: err = %v, want a unique violation", dup.id, dup.slug, err)
		}
	}
	if _, err := app.Exec(ctx, `UPDATE games SET enabled = false, rtp_bp = 9200, rtp_editable = false, synced_at = now() WHERE slug = 'bulldog-bonanza'`); err != nil {
		t.Fatalf("disable a game and change its RTP as app: %v", err)
	}
	for _, sql := range []string{`UPDATE games SET slug = 'x' WHERE slug = 'bulldog-bonanza'`, `DELETE FROM games`} {
		if _, err := app.Exec(ctx, sql); !isCode(err, "42501") {
			t.Errorf("%s: err = %v, want permission denied", sql, err)
		}
	}
	slots := id(`SELECT id FROM games WHERE slug = 'bulldog-bonanza'`)
	table := id(`SELECT id FROM games WHERE slug = 'blackjack-vip'`)

	// Launches: one row per token, authenticated once; nothing else changes.
	launch := `INSERT INTO game_launches (token_hash, player_id, game_id, expires_at) VALUES ($1, $2, $3, now() + interval '5 minutes')`
	if _, err := app.Exec(ctx, launch, []byte("hash-1"), yassine, slots); err != nil {
		t.Fatalf("a launch as app: %v", err)
	}
	if _, err := app.Exec(ctx, launch, []byte("hash-1"), amira, slots); !isCode(err, "23505") {
		t.Errorf("a token twice: err = %v, want a unique violation", err)
	}
	if _, err := app.Exec(ctx, `UPDATE game_launches SET authenticated_at = now() WHERE token_hash = 'hash-1'`); err != nil {
		t.Fatalf("authenticate a launch as app: %v", err)
	}
	for _, sql := range []string{`UPDATE game_launches SET player_id = player_id`, `UPDATE game_launches SET expires_at = now() + interval '1 day'`, `DELETE FROM game_launches`} {
		if _, err := app.Exec(ctx, sql); !isCode(err, "42501") {
			t.Errorf("%s: err = %v, want permission denied", sql, err)
		}
	}

	// Rounds: a live round is shared by the table's players, each with their own row.
	round := `INSERT INTO game_rounds (provider, round_id, player_id, game_id, stake, win, status) VALUES ('fake', $1, $2, $3, $4, $5, $6)`
	for _, p := range []int64{yassine, amira} {
		if _, err := app.Exec(ctx, round, "spin-7", p, table, 10_000, 0, "open"); err != nil {
			t.Fatalf("a live round's player as app: %v", err)
		}
	}
	if _, err := app.Exec(ctx, round, "spin-7", yassine, table, 5_000, 0, "open"); !isCode(err, "23505") {
		t.Errorf("one player's round twice: err = %v, want a unique violation", err)
	}
	for _, bad := range []struct {
		name       string
		stake, win int64
		status     string
	}{{"an unknown status", 1_000, 0, "paused"}, {"a negative stake", -1, 0, "open"}, {"a negative win", 1_000, -1, "settled"}} {
		if _, err := app.Exec(ctx, round, "r-"+bad.name, yassine, slots, bad.stake, bad.win, bad.status); !isCode(err, "23514") {
			t.Errorf("%s: err = %v, want a check violation", bad.name, err)
		}
	}
	if _, err := app.Exec(ctx, `UPDATE game_rounds SET stake = 0, win = 0, status = 'cancelled', updated_at = now() WHERE player_id = $1`, amira); err != nil {
		t.Fatalf("settle a round as app: %v", err)
	}
	for _, sql := range []string{`UPDATE game_rounds SET player_id = player_id`, `DELETE FROM game_rounds`} {
		if _, err := app.Exec(ctx, sql); !isCode(err, "42501") {
			t.Errorf("%s: err = %v, want permission denied", sql, err)
		}
	}

	// Wallet transactions: GR- references from their own sequence.
	var ref string
	if err := app.QueryRow(ctx, `SELECT 'GR-' || nextval('ref_gr')`).Scan(&ref); err != nil || ref != "GR-1" {
		t.Fatalf("the GR- sequence as app = %q, %v", ref, err)
	}
	txn := func(r, kind string) int64 {
		return id(`INSERT INTO ledger_txns (ref, kind, created_at) VALUES ($1, $2, now()) RETURNING id`, r, kind)
	}
	stake, stake2, win, back, back2 := txn("GR-1", "stake"), txn("GR-2", "stake"), txn("GR-3", "win"), txn("GR-4", "win"), txn("GR-5", "win")
	wtx := `INSERT INTO casino_wallet_txns (provider, provider_txn_id, type, tombstone, player_id, round_id, amount, ref_txn_id, ledger_txn_id, balance_after)
		VALUES ('fake', $1, $2, $3, $4, $5, $6, $7, $8, $9)`
	type w struct {
		txnID, typ  string
		tombstone   bool
		player      any
		round       any
		amount      int64
		ref, ledger any
		balance     any
	}
	addW := func(r w) error {
		_, err := app.Exec(ctx, wtx, r.txnID, r.typ, r.tombstone, r.player, r.round, r.amount, r.ref, r.ledger, r.balance)
		return err
	}
	for _, ok := range []w{
		{"d-1", "debit", false, yassine, "spin-7", 10_000, nil, stake, 90_000},
		{"d-2", "debit", false, yassine, "spin-8", 5_000, nil, stake2, 85_000},
		{"c-1", "credit", false, yassine, "spin-7", 25_000, nil, win, 110_000},
		{"c-2", "credit", false, yassine, "spin-8", 0, nil, nil, 85_000}, // a lost round closes with 0
		{"d-9", "debit", true, nil, nil, 0, nil, nil, nil},               // a rollback came first
		{"rb-1", "rollback", false, yassine, nil, 5_000, "d-2", back, 90_000},
		{"rb-9", "rollback", false, nil, nil, 0, "d-9", nil, nil},
	} {
		if err := addW(ok); err != nil {
			t.Fatalf("%s as app: %v", ok.txnID, err)
		}
	}
	if err := addW(w{"d-9", "debit", false, yassine, "spin-9", 5_000, nil, txn("GR-6", "stake"), 80_000}); !isCode(err, "23505") {
		t.Errorf("a debit after its rollback's tombstone: err = %v, want a unique violation", err)
	}
	if err := addW(w{"rb-2", "rollback", false, yassine, nil, 5_000, "d-2", back2, 95_000}); !isCode(err, "23505") {
		t.Errorf("a debit given back twice: err = %v, want a unique violation", err)
	}
	for _, bad := range []struct {
		name string
		r    w
	}{
		{"an unknown type", w{"x-1", "bonus", false, yassine, "r", 1, nil, nil, nil}},
		{"a debit that moved no money", w{"x-2", "debit", false, yassine, "r", 1_000, nil, nil, 1}},
		{"a debit of nothing", w{"x-3", "debit", false, yassine, "r", 0, nil, txn("GR-7", "stake"), 1}},
		{"a tombstone holding money", w{"x-4", "debit", true, nil, nil, 1_000, nil, txn("GR-8", "stake"), nil}},
		{"a credit tombstone", w{"x-5", "credit", true, nil, nil, 0, nil, nil, nil}},
		{"a credit moving money for nothing", w{"x-6", "credit", false, yassine, "r", 0, nil, txn("GR-11", "win"), 1}},
		{"a credit with no round", w{"x-7", "credit", false, yassine, nil, 0, nil, nil, 1}},
		{"a rollback cancelling nothing", w{"x-8", "rollback", false, yassine, nil, 0, nil, nil, 1}},
		{"a debit naming a debit to cancel", w{"x-9", "debit", false, yassine, "r", 1_000, "d-1", txn("GR-9", "stake"), 1}},
		{"a player's debit with no player", w{"x-10", "debit", false, nil, "r", 1_000, nil, txn("GR-10", "stake"), 1}},
	} {
		if err := addW(bad.r); !isCode(err, "23514") {
			t.Errorf("%s: err = %v, want a check violation", bad.name, err)
		}
	}
	// Since 0019 a credit cut to nothing by the monthly maximum keeps its amount and moves no money.
	if err := addW(w{"x-12", "credit", false, yassine, "r", 1_000, nil, nil, 1}); err != nil {
		t.Errorf("a credit cut to nothing by the monthly maximum: %v", err)
	}
	for _, sql := range []string{`UPDATE casino_wallet_txns SET amount = 1`, `DELETE FROM casino_wallet_txns`} {
		if _, err := app.Exec(ctx, sql); !isCode(err, "42501") {
			t.Errorf("%s: err = %v, want permission denied", sql, err)
		}
	}
}
