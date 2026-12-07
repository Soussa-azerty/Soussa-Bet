//go:build integration

package db_test

import (
	"context"
	"testing"

	"soussabet/backend/internal/db/dbtest"
)

// TestOneOpenRequestPerPair (plan Task 5.1): an admin can't stack open funds requests to its super admin; once one
// is filled or declined, a new one can be opened. The app never deletes requests.
func TestOneOpenRequestPerPair(t *testing.T) {
	super := dbtest.New(t)
	app := dbtest.AsApp(t, super)
	ctx := context.Background()
	var owner, sa int64
	if err := super.QueryRow(ctx, `INSERT INTO accounts (public_id, role, display_name) VALUES ('OWNER', 'owner', 'Owner') RETURNING id`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if err := super.QueryRow(ctx, `INSERT INTO accounts (public_id, role, parent_id, ancestors, display_name)
		VALUES ('SA-01', 'super_admin', $1, ARRAY[$1]::bigint[], 'Tunis North') RETURNING id`, owner).Scan(&sa); err != nil {
		t.Fatal(err)
	}
	open := `INSERT INTO funds_requests (ref, from_id, to_id, amount, note) VALUES ('RQ-' || nextval('ref_rq'), $1, $2, 50000000, 'Weekend demand')`
	if _, err := app.Exec(ctx, open, sa, owner); err != nil {
		t.Fatalf("first open request: %v", err)
	}
	if _, err := app.Exec(ctx, open, sa, owner); !isCode(err, "23505") {
		t.Fatalf("second open request for the same pair: err = %v, want a unique violation", err)
	}
	if _, err := app.Exec(ctx, `UPDATE funds_requests SET status = 'declined', decided_at = now(), decided_by = $1`, owner); err != nil {
		t.Fatalf("declining: %v", err)
	}
	if _, err := app.Exec(ctx, open, sa, owner); err != nil {
		t.Fatalf("a new request after the decline: %v", err)
	}
	if _, err := app.Exec(ctx, `DELETE FROM funds_requests`); !isCode(err, "42501") {
		t.Fatalf("delete as app: err = %v, want 42501", err)
	}
	if _, err := app.Exec(ctx, `INSERT INTO report_daily (account_id, business_date) VALUES ($1, '2026-10-17')
		ON CONFLICT (account_id, business_date) DO UPDATE SET deposits = report_daily.deposits + 1`, sa); err != nil {
		t.Fatalf("report_daily upsert as app: %v", err)
	}
	if _, err := app.Exec(ctx, `INSERT INTO account_profiles (account_id, shop_address, opening_hours) VALUES ($1, 'Rue de Marseille 12', '08:00–22:00')`, sa); err != nil {
		t.Fatalf("counter profile as app: %v", err)
	}
}
