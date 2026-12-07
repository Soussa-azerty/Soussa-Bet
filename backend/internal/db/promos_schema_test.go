//go:build integration

package db_test

import (
	"context"
	"testing"

	"soussabet/backend/internal/db/dbtest"
)

// TestPromosSchema (plan Task 12.1, 0013): the page's offers hold together (a code offer has an upper-case code and
// nothing else has one, no live welcome offer) and the app only reads them; an opt-in and a grant count once per
// player and offer; a player has one active grant, and a closed one says when; a stake counts once toward a grant and
// can be taken off; a deposit names a real offer; BN- references come from their own sequence.
func TestPromosSchema(t *testing.T) {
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

	// Offers: the page's seven, read by the app; the owner's rows (as the migrating login) hold together.
	var offers, info int
	if err := app.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE key = 'cashback' AND kind = 'info') FROM promotions`).Scan(&offers, &info); err != nil || offers != 7 || info != 1 {
		t.Fatalf("seeded offers as app = %d (cashback info: %d), %v; want 7 with cashback info only", offers, info, err)
	}
	// 0021 (user, 2026-12-07): only cashback runs for now; the jackpot isn't an offer row.
	var on string
	if err := app.QueryRow(ctx, `SELECT coalesce(string_agg(key, ',' ORDER BY rank), '') FROM promotions WHERE enabled`).Scan(&on); err != nil || on != "cashback" {
		t.Fatalf("enabled offers = %q, %v; want cashback only", on, err)
	}
	offer := `INSERT INTO promotions (key, area, kind, code, rank) VALUES ($1, $2, $3, $4, 9)`
	if _, err := super.Exec(ctx, offer, "reload", "casino", "code", "RELOAD50"); err != nil {
		t.Fatalf("a code offer: %v", err)
	}
	for _, bad := range []struct{ name, key, area, kind, code string }{
		{"a code offer without a code", "noCode", "sports", "code", ""},
		{"an opt-in with a code", "withCode", "sports", "opt_in", "ACCA"},
		{"a lower-case code", "lower", "sports", "code", "acca10"},
		{"a live welcome offer", "liveWelcome", "live", "welcome", ""},
		{"an unknown kind", "lottery", "sports", "draw", ""},
		{"an unknown area", "poker", "poker", "opt_in", ""},
		{"a key that isn't a frontend key", "Bad-Key", "sports", "opt_in", ""},
	} {
		var code any
		if bad.code != "" {
			code = bad.code
		}
		if _, err := super.Exec(ctx, offer, bad.key, bad.area, bad.kind, code); !isCode(err, "23514") {
			t.Errorf("%s: err = %v, want a check violation", bad.name, err)
		}
	}
	if _, err := super.Exec(ctx, offer, "reload2", "casino", "code", "RELOAD50"); !isCode(err, "23505") {
		t.Errorf("a code twice: err = %v, want a unique violation", err)
	}
	for _, sql := range []string{`INSERT INTO promotions (key, area, kind, rank) VALUES ('x', 'sports', 'opt_in', 1)`,
		`UPDATE promotions SET enabled = false`, `DELETE FROM promotions WHERE key = 'reload'`} {
		if _, err := app.Exec(ctx, sql); !isCode(err, "42501") {
			t.Errorf("%s: err = %v, want permission denied", sql, err)
		}
	}
	promo := func(key string) int64 { return id(`SELECT id FROM promotions WHERE key = $1`, key) }
	welcome, acca, reload := promo("welcome"), promo("acca"), promo("reload")

	// Opt-ins: once per player and offer, never changed.
	optIn := `INSERT INTO promo_opt_ins (player_id, promotion_id) VALUES ($1, $2)`
	if _, err := app.Exec(ctx, optIn, yassine, acca); err != nil {
		t.Fatalf("an opt-in as app: %v", err)
	}
	if _, err := app.Exec(ctx, optIn, yassine, acca); !isCode(err, "23505") {
		t.Errorf("an opt-in twice: err = %v, want a unique violation", err)
	}
	for _, sql := range []string{`UPDATE promo_opt_ins SET created_at = now()`, `DELETE FROM promo_opt_ins`} {
		if _, err := app.Exec(ctx, sql); !isCode(err, "42501") {
			t.Errorf("%s: err = %v, want permission denied", sql, err)
		}
	}

	// Grants: BN- references; once per player and offer; one active per player; closing says when.
	var ref string
	if err := app.QueryRow(ctx, `SELECT 'BN-' || nextval('ref_bn')`).Scan(&ref); err != nil || ref != "BN-1" {
		t.Fatalf("the BN- sequence as app = %q, %v", ref, err)
	}
	n := 1
	txn := func(kind string) int64 {
		n++
		return id(`INSERT INTO ledger_txns (ref, kind, created_at) VALUES ('BN-' || $1::int, $2, now()) RETURNING id`, n, kind)
	}
	grant := `INSERT INTO bonus_grants (player_id, promotion_id, amount, wagering_required, txn_id) VALUES ($1, $2, $3, $4, $5)`
	var first int64
	if err := app.QueryRow(ctx, grant+` RETURNING id`, yassine, welcome, 50_000, 250_000, txn("bonus_grant")).Scan(&first); err != nil {
		t.Fatalf("a grant as app: %v", err)
	}
	if _, err := app.Exec(ctx, grant, yassine, reload, 10_000, 0, txn("bonus_grant")); !isCode(err, "23505") {
		t.Errorf("a second active grant: err = %v, want a unique violation", err)
	}
	for _, bad := range []struct {
		name     string
		amount   int64
		wagering int64
	}{{"a grant of nothing", 0, 0}, {"a negative wagering requirement", 10_000, -1}} {
		if _, err := app.Exec(ctx, grant, amira, welcome, bad.amount, bad.wagering, txn("bonus_grant")); !isCode(err, "23514") {
			t.Errorf("%s: err = %v, want a check violation", bad.name, err)
		}
	}
	for _, bad := range []struct{ name, sql string }{
		{"closed without a time", `UPDATE bonus_grants SET status = 'converted' WHERE id = $1`},
		{"active with a time", `UPDATE bonus_grants SET closed_at = now() WHERE id = $1`},
		{"active with a closing movement", `UPDATE bonus_grants SET close_txn_id = (SELECT max(id) FROM ledger_txns) WHERE id = $1`},
		{"an unknown status", `UPDATE bonus_grants SET status = 'paused', closed_at = now() WHERE id = $1`},
	} {
		if _, err := app.Exec(ctx, bad.sql, first); !isCode(err, "23514") {
			t.Errorf("%s: err = %v, want a check violation", bad.name, err)
		}
	}
	for _, sql := range []string{`UPDATE bonus_grants SET amount = 1`, `UPDATE bonus_grants SET wagering_required = 0`, `DELETE FROM bonus_grants`} {
		if _, err := app.Exec(ctx, sql); !isCode(err, "42501") {
			t.Errorf("%s: err = %v, want permission denied", sql, err)
		}
	}

	// Wagering: a stake counts once per grant and can be taken off; a count is never changed.
	count := `INSERT INTO bonus_wagering (grant_id, stake_txn_id, amount) VALUES ($1, $2, $3)`
	stake := txn("stake")
	if _, err := app.Exec(ctx, count, first, stake, 20_000); err != nil {
		t.Fatalf("a stake counted as app: %v", err)
	}
	if _, err := app.Exec(ctx, count, first, stake, 20_000); !isCode(err, "23505") {
		t.Errorf("a stake counted twice: err = %v, want a unique violation", err)
	}
	if _, err := app.Exec(ctx, count, first, txn("stake"), 0); !isCode(err, "23514") {
		t.Errorf("a stake of nothing counted: err = %v, want a check violation", err)
	}
	if _, err := app.Exec(ctx, `UPDATE bonus_wagering SET amount = 1`); !isCode(err, "42501") {
		t.Errorf("a count changed: err = %v, want permission denied", err)
	}
	if _, err := app.Exec(ctx, `DELETE FROM bonus_wagering WHERE stake_txn_id = $1`, stake); err != nil {
		t.Errorf("a stake given back taken off as app: %v", err)
	}

	// Closing: converted, with its movement; then the player may hold a new active grant, but never a second one
	// from the same offer.
	if _, err := app.Exec(ctx, `UPDATE bonus_grants SET status = 'converted', close_txn_id = $2, closed_at = now() WHERE id = $1`, first, txn("bonus_conversion")); err != nil {
		t.Fatalf("convert a grant as app: %v", err)
	}
	if _, err := app.Exec(ctx, grant, yassine, reload, 10_000, 0, txn("bonus_grant")); err != nil {
		t.Errorf("a new grant once the first closed: %v", err)
	}
	if _, err := app.Exec(ctx, grant, yassine, welcome, 10_000, 0, txn("bonus_grant")); !isCode(err, "23505") {
		t.Errorf("an offer granted twice: err = %v, want a unique violation", err)
	}

	// A deposit's code names a real offer.
	if _, err := super.Exec(ctx, `INSERT INTO payments (ref, player_id, direction, method, provider, amount, status, promotion_id)
		VALUES ('DP-1', $1, 'deposit', 'card', 'fake', 10_000, 'pending', 999999)`, yassine); !isCode(err, "23503") {
		t.Errorf("a deposit naming no offer: err = %v, want a foreign key violation", err)
	}
}
