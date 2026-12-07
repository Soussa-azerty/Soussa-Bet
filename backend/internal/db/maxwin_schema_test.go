//go:build integration

package db_test

import (
	"context"
	"testing"

	"soussabet/backend/internal/db/dbtest"
)

// TestMonthlyMaxSchema (player site refresh, piece C; migration 0019): a month is keyed by its 1st and never counts
// below 0; the app adds to a month but never deletes one, and may record what a bet or a round left unpaid.
func TestMonthlyMaxSchema(t *testing.T) {
	super := dbtest.New(t)
	app := dbtest.AsApp(t, super)
	ctx := context.Background()
	var owner int64
	if err := super.QueryRow(ctx, `INSERT INTO accounts (public_id, role, display_name) VALUES ('OWNER', 'owner', 'Owner') RETURNING id`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	const insert = `INSERT INTO monthly_payouts (player_id, month, paid) VALUES ($1, $2::date, $3)`
	if _, err := app.Exec(ctx, insert, owner, "2026-12-01", 5); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string][]any{
		"not the month's 1st": {owner, "2026-11-15", 5},
		"below 0":             {owner, "2026-11-01", -1},
		"the same month":      {owner, "2026-12-01", 5},
	} {
		if _, err := app.Exec(ctx, insert, args...); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	for what, sql := range map[string]string{
		"raise a month":           `UPDATE monthly_payouts SET paid = paid + 1`,
		"record a bet's unpaid":   `UPDATE bets SET unpaid = 0, paid_month = NULL WHERE false`,
		"record a round's unpaid": `UPDATE game_rounds SET unpaid = 0 WHERE false`,
	} {
		if _, err := app.Exec(ctx, sql); err != nil {
			t.Errorf("the app can't %s: %v", what, err)
		}
	}
	if _, err := app.Exec(ctx, `DELETE FROM monthly_payouts`); err == nil {
		t.Error("the app deleted a month")
	}
}
