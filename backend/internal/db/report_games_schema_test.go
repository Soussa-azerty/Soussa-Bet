//go:build integration

package db_test

import (
	"context"
	"testing"

	"soussabet/backend/internal/db/dbtest"
)

// TestReportGamesSchema (casino extras, piece 6; migration 0017): one row per player, Tunis day, product and game; the
// products are sports, casino, liveCasino and jackpot; the report job updates the sums but never deletes a row.
func TestReportGamesSchema(t *testing.T) {
	super := dbtest.New(t)
	app := dbtest.AsApp(t, super)
	ctx := context.Background()
	var player int64
	// The table doesn't check the role (the job writes players' rows); the owner is the account with no parent to make.
	if err := super.QueryRow(ctx, `INSERT INTO accounts (public_id, role, display_name) VALUES ('OWNER', 'owner', 'Owner') RETURNING id`).Scan(&player); err != nil {
		t.Fatal(err)
	}
	const insert = `INSERT INTO report_daily_games (account_id, business_date, product, game, stakes, wins, ggr, rounds)
	VALUES ($1, '2026-11-29', $2, $3, 1000, 400, 600, 2)`
	if _, err := app.Exec(ctx, insert, player, "casino", "bulldog-bonanza"); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string][]any{
		"another product": {player, "virtual", ""},
		"the same key":    {player, "casino", "bulldog-bonanza"},
	} {
		if _, err := app.Exec(ctx, insert, args...); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := app.Exec(ctx, `UPDATE report_daily_games SET stakes = 2000, wins = 0, ggr = 2000, rounds = 3`); err != nil {
		t.Errorf("the app can't update the sums: %v", err)
	}
	if _, err := app.Exec(ctx, `DELETE FROM report_daily_games`); err == nil {
		t.Error("the app deleted a row")
	}
}
