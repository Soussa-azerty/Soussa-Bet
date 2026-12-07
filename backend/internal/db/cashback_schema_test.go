//go:build integration

package db_test

import (
	"context"
	"testing"

	"soussabet/backend/internal/db/dbtest"
)

// TestOneCashbackResultPerPlayerDay (plan Task 8.1): a player gets one cashback result per Tunis day, a paid result
// points at its CB- transaction and a skipped one pays nothing, and the app can only add results, never change
// them (a rerun can't pay twice). The app opens a day's run with the settings it pays with, and closes it.
func TestOneCashbackResultPerPlayerDay(t *testing.T) {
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
	yassine := id(`INSERT INTO accounts (public_id, role, parent_id, ancestors, display_name) VALUES ('P-100001', 'player', $3, ARRAY[$1, $2, $3]::bigint[], 'Yassine Mansouri') RETURNING id`, owner, sa, counter)
	paid := id(`INSERT INTO ledger_txns (ref, kind, created_at) VALUES ('CB-' || nextval('ref_cb'), 'cashback', now()) RETURNING id`)

	run := `INSERT INTO cashback_runs (business_date, rate_bp, payout_at, products) VALUES ('2026-10-17', $1, '2026-10-18T08:00:00Z', $2)`
	if _, err := app.Exec(ctx, `INSERT INTO cashback_runs (business_date) VALUES ('2026-10-17')`); !isCode(err, "23502") {
		t.Fatalf("a run without the settings it pays with: err = %v, want a not-null violation", err)
	}
	for _, rate := range []int{-1, 10_001} {
		if _, err := app.Exec(ctx, run, rate, []string{"sports"}); !isCode(err, "23514") {
			t.Errorf("rate %d bp: err = %v, want a check violation", rate, err)
		}
	}
	if _, err := app.Exec(ctx, run, 1000, []string{"sports", "casino"}); err != nil {
		t.Fatalf("open a run as app: %v", err)
	}
	if _, err := app.Exec(ctx, run, 1000, []string{"sports"}); !isCode(err, "23505") {
		t.Fatalf("a second run for the day: err = %v, want a unique violation", err)
	}
	if _, err := app.Exec(ctx, `UPDATE cashback_runs SET status = 'done' WHERE business_date = '2026-10-17'`); !isCode(err, "23514") {
		t.Fatalf("done without finished_at: err = %v, want a check violation", err)
	}
	if _, err := app.Exec(ctx, `UPDATE cashback_runs SET status = 'done', finished_at = now() WHERE business_date = '2026-10-17'`); err != nil {
		t.Fatalf("close a run as app: %v", err)
	}

	result := `INSERT INTO cashback_results (player_id, business_date, net_loss, amount, status, ref, txn_id)
		VALUES ($1, $2, $3, $4, $5, 'CB-' || nextval('ref_cb'), $6)`
	if _, err := app.Exec(ctx, result, yassine, "2026-10-17", 12345, 1234, "paid", paid); err != nil {
		t.Fatalf("paid result as app: %v", err)
	}
	if _, err := app.Exec(ctx, result, yassine, "2026-10-17", 12345, 0, "skipped_withdrawal", nil); !isCode(err, "23505") {
		t.Fatalf("a second result for the same player and day: err = %v, want a unique violation", err)
	}
	for _, bad := range []struct {
		name   string
		amount int64
		status string
		txn    any
	}{
		{"paid without its transaction", 1234, "paid", nil},
		{"paid nothing", 0, "paid", paid},
		{"skipped with an amount", 1234, "skipped_withdrawal", nil},
		{"skipped with a transaction", 0, "skipped_withdrawal", paid},
		{"an unknown status", 0, "none", nil},
	} {
		if _, err := app.Exec(ctx, result, yassine, "2026-10-18", 12345, bad.amount, bad.status, bad.txn); !isCode(err, "23514") {
			t.Errorf("%s: err = %v, want a check violation", bad.name, err)
		}
	}
	if _, err := app.Exec(ctx, result, yassine, "2026-10-18", 0, 0, "skipped_withdrawal", nil); !isCode(err, "23514") {
		t.Errorf("a day with no net loss: err = %v, want a check violation", err)
	}
	if _, err := app.Exec(ctx, result, yassine, "2026-10-18", 12345, 0, "skipped_withdrawal", nil); err != nil {
		t.Fatalf("skipped result as app: %v", err)
	}
	if _, err := app.Exec(ctx, `UPDATE cashback_results SET amount = 0`); !isCode(err, "42501") {
		t.Fatalf("update a result as app: err = %v, want 42501", err)
	}
	if _, err := app.Exec(ctx, `DELETE FROM cashback_results`); !isCode(err, "42501") {
		t.Fatalf("delete a result as app: err = %v, want 42501", err)
	}
}
