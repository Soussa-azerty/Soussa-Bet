//go:build integration

package db_test

import (
	"context"
	"testing"

	"soussabet/backend/internal/db/dbtest"
)

// TestJackpotSchema (casino extras, piece 3; migration 0016): a tier is minor or major with money in it, drops within
// its week, once per week; a won row names its winner, game and time together; the app claims a tier but can't change
// its amount or its drop moment.
func TestJackpotSchema(t *testing.T) {
	super := dbtest.New(t)
	app := dbtest.AsApp(t, super)
	ctx := context.Background()
	var owner int64
	if err := super.QueryRow(ctx, `INSERT INTO accounts (public_id, role, display_name) VALUES ('OWNER', 'owner', 'Owner') RETURNING id`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	const insert = `INSERT INTO jackpot_drops (tier, amount, starts_at, ends_at, drop_at, set_by, won_by)
	VALUES ($1, $2, $3::timestamptz, $3::timestamptz + interval '7 days', $4, $5, $6)`
	week := "2026-12-01T00:00:00Z"
	if _, err := app.Exec(ctx, insert, "minor", 1000, week, "2026-12-03T10:00:00Z", owner, nil); err != nil {
		t.Fatal(err)
	}
	bad := map[string][]any{
		"another tier":           {"grand", 1000, week, "2026-12-03T10:00:00Z", owner, nil},
		"no money":               {"major", 0, week, "2026-12-03T10:00:00Z", owner, nil},
		"drop before the week":   {"major", 1000, week, "2026-11-30T10:00:00Z", owner, nil},
		"drop at the week's end": {"major", 1000, week, "2026-12-08T00:00:00Z", owner, nil},
		"half won":               {"major", 1000, week, "2026-12-03T10:00:00Z", owner, owner},
		"a tier twice a week":    {"minor", 1000, week, "2026-12-04T10:00:00Z", owner, nil},
	}
	for name, args := range bad {
		if _, err := app.Exec(ctx, insert, args...); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	for what, sql := range map[string]string{
		"its amount":      `UPDATE jackpot_drops SET amount = 5000`,
		"its drop moment": `UPDATE jackpot_drops SET drop_at = starts_at`,
		"deleting it":     `DELETE FROM jackpot_drops`,
	} {
		if _, err := app.Exec(ctx, sql); err == nil {
			t.Errorf("the app changed %s", what)
		}
	}
	if _, err := app.Exec(ctx, `UPDATE jackpot_drops SET won_by = NULL, game_id = NULL, won_at = NULL, ledger_txn_id = NULL`); err != nil {
		t.Errorf("the app can't set the winning columns: %v", err)
	}
}

// TestJackpotGrowthSchema (player site refresh, piece B; migration 0018): a tier takes 0–100 000 parts per million of
// each stake; paid is set only on a won tier; the app may set paid but never the share.
func TestJackpotGrowthSchema(t *testing.T) {
	super := dbtest.New(t)
	app := dbtest.AsApp(t, super)
	ctx := context.Background()
	var owner int64
	if err := super.QueryRow(ctx, `INSERT INTO accounts (public_id, role, display_name) VALUES ('OWNER', 'owner', 'Owner') RETURNING id`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	const insert = `INSERT INTO jackpot_drops (tier, amount, starts_at, ends_at, drop_at, set_by, stake_share_ppm, paid)
	VALUES ($1, 1000, '2026-12-01T00:00:00Z', '2026-12-08T00:00:00Z', '2026-12-03T10:00:00Z', $2, $3, $4)`
	if _, err := app.Exec(ctx, insert, "minor", owner, 2500, nil); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string][]any{
		"a negative share":     {"major", owner, -1, nil},
		"a share above 10 %":   {"major", owner, 100_001, nil},
		"paid on an unwon one": {"major", owner, 0, 500},
	} {
		if _, err := app.Exec(ctx, insert, args...); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := app.Exec(ctx, `UPDATE jackpot_drops SET paid = 500`); err == nil {
		t.Error("paid set on an unwon tier")
	}
	if _, err := app.Exec(ctx, `UPDATE jackpot_drops SET paid = NULL`); err != nil {
		t.Errorf("the app can't set paid: %v", err)
	}
	if _, err := app.Exec(ctx, `UPDATE jackpot_drops SET stake_share_ppm = 1`); err == nil {
		t.Error("the app changed a tier's share")
	}
}
