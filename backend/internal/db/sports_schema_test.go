//go:build integration

package db_test

import (
	"context"
	"testing"

	"soussabet/backend/internal/db/dbtest"
)

// TestSportsSchema (plan Task 11.2, migration 0012): the feed's sports, competitions, events, markets, outcomes and
// prices hold together (the brief's three live states, a score from kick-off on, odds from 1.01 to 1000.00, versions
// above 0); a bet's stake, return and paid amount stay consistent with its status; a bet's legs, a price and each
// (market, version) result are stored once. The app inserts and changes only what ingestion, placement and
// settlement change, and deletes nothing.
func TestSportsSchema(t *testing.T) {
	super := dbtest.New(t)
	app := dbtest.AsApp(t, super)
	ctx := context.Background()
	superID := func(sql string, args ...any) int64 {
		t.Helper()
		var v int64
		if err := super.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	one := func(sql string, args ...any) int64 {
		t.Helper()
		var v int64
		if err := app.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatalf("%s as app: %v", sql, err)
		}
		return v
	}
	exec := func(sql string, args ...any) error {
		_, err := app.Exec(ctx, sql, args...)
		return err
	}
	want := func(code, what string, err error) {
		t.Helper()
		if !isCode(err, code) {
			t.Errorf("%s: err = %v, want SQLSTATE %s", what, err, code)
		}
	}
	owner := superID(`INSERT INTO accounts (public_id, role, display_name) VALUES ('OWNER', 'owner', 'Owner') RETURNING id`)
	sa := superID(`INSERT INTO accounts (public_id, role, parent_id, ancestors, display_name) VALUES ('SA-01', 'super_admin', $1, ARRAY[$1]::bigint[], 'Tunis North') RETURNING id`, owner)
	counter := superID(`INSERT INTO accounts (public_id, role, parent_id, ancestors, display_name) VALUES ('0142', 'admin', $2, ARRAY[$1, $2]::bigint[], 'Ariana Soghra') RETURNING id`, owner, sa)
	player := superID(`INSERT INTO accounts (public_id, role, parent_id, ancestors, display_name) VALUES ('P-100001', 'player', $3, ARRAY[$1, $2, $3]::bigint[], 'Yassine') RETURNING id`, owner, sa, counter)

	// The catalog, as ingestion writes it.
	if err := exec(`INSERT INTO sports (key) VALUES ('football')`); err != nil {
		t.Fatalf("a sport as app: %v", err)
	}
	competition := `INSERT INTO competitions (provider, provider_id, sport, category, name, featured_rank) VALUES ('fake', $1, $2, 'Tunisia', 'Ligue 1', $3) RETURNING id`
	ligue1 := one(competition, "tn-1", "football", 1)
	want("23505", "a competition twice", exec(competition, "tn-1", "football", nil))
	want("23503", "a competition of an unknown sport", exec(competition, "x-1", "curling", nil))
	want("23514", "a featured rank of 0", exec(competition, "x-2", "football", 0))

	event := `INSERT INTO events (provider, provider_id, competition_id, home, away, start_time, status, score_home, score_away)
		VALUES ('fake', $1, $2, 'Espérance de Tunis', 'Club Africain', now(), $3, $4, $5) RETURNING id`
	derby := one(event, "derby", ligue1, "not_started", nil, nil)
	one(event, "live", ligue1, "live", 0, 0)
	want("23505", "an event twice", exec(event, "derby", ligue1, "not_started", nil, nil))
	for _, bad := range []struct {
		name       string
		status     string
		home, away any
	}{
		{"an unknown status", "postponed", nil, nil},
		{"a score before kick-off", "not_started", 0, 0},
		{"a live match without a score", "live", nil, nil},
		{"a finished match with half a score", "finished", 2, nil},
		{"a negative score", "live", -1, 0},
	} {
		want("23514", bad.name, exec(event, "x-"+bad.name, ligue1, bad.status, bad.home, bad.away))
	}

	market := `INSERT INTO markets (provider, provider_id, event_id, type, specifiers, status, settled_version) VALUES ('fake', $1, $2, $3, $4, $5, $6) RETURNING id`
	m1x2 := one(market, "derby/1x2", derby, "1x2", "", "open", nil)
	one(market, "derby/total/2.5", derby, "total", "2.5", "suspended", nil)
	want("23505", "a market twice", exec(market, "derby/1x2", derby, "1x2", "", "open", nil))
	want("23514", "a closed market", exec(market, "x-1", derby, "1x2", "", "closed", nil))
	want("23514", "a settled version of 0", exec(market, "x-2", derby, "1x2", "", "open", 0))

	outcome := `INSERT INTO outcomes (market_id, provider_id, name, result) VALUES ($1, $2, $3, $4) RETURNING id`
	home := one(outcome, m1x2, "1", "1", nil)
	draw := one(outcome, m1x2, "x", "X", nil)
	want("23505", "an outcome twice in its market", exec(outcome, m1x2, "1", "1", nil))
	want("23514", "an unknown result", exec(outcome, m1x2, "2", "2", "half_won"))

	price := `INSERT INTO current_prices (outcome_id, odds_centi, version) VALUES ($1, $2, $3)`
	if err := exec(price, home, 145, 1); err != nil {
		t.Fatalf("a price as app: %v", err)
	}
	want("23505", "a price twice", exec(price, home, 150, 2))
	for _, bad := range []struct {
		name    string
		odds    int
		version int64
	}{{"odds of 1.00", 100, 1}, {"odds over 1000.00", 100_001, 1}, {"a version of 0", 390, 0}} {
		want("23514", bad.name, exec(price, draw, bad.odds, bad.version))
	}

	// Bets: BT- references from 0002's sequence, a stake's ledger transaction each.
	var ref string
	if err := app.QueryRow(ctx, `SELECT 'BT-' || nextval('ref_bt')`).Scan(&ref); err != nil || ref != "BT-1" {
		t.Fatalf("the BT- sequence as app = %q, %v", ref, err)
	}
	n := 0
	txn := func() int64 {
		n++
		return superID(`INSERT INTO ledger_txns (ref, kind, created_at) VALUES ('BT-' || $1::int, 'stake', now()) RETURNING id`, n)
	}
	bet := `INSERT INTO bets (ref, player_id, mode, stake, potential_return, status, paid, stake_txn_id, settled_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, CASE WHEN $9::boolean THEN now() END) RETURNING id`
	stake := txn()
	open := one(bet, "BT-1", player, "single", 20_000, 29_000, "open", 0, stake, false)
	one(bet, "BT-2", player, "multiple", 20_000, 49_880, "won", 49_880, txn(), true)
	one(bet, "BT-3", player, "single", 10_000, 14_500, "cashed_out", 9_000, txn(), true)
	want("23505", "a reference twice", exec(bet, "BT-1", player, "single", 20_000, 29_000, "open", 0, txn(), false))
	want("23505", "one stake for two bets", exec(bet, "BT-9", player, "single", 20_000, 29_000, "open", 0, stake, false))
	for _, bad := range []struct {
		name       string
		mode       string
		stake, ret int64
		status     string
		paid       int64
		settled    bool
	}{
		{"an unknown mode", "system", 10_000, 14_500, "open", 0, false},
		{"an unknown status", "single", 10_000, 14_500, "half_won", 0, true},
		{"no stake", "single", 0, 14_500, "open", 0, false},
		{"a return below the stake", "single", 10_000, 9_999, "open", 0, false},
		{"paid above the return", "single", 10_000, 14_500, "won", 14_501, true},
		{"paid while open", "single", 10_000, 14_500, "open", 1, false},
		{"paid while lost", "single", 10_000, 14_500, "lost", 14_500, true},
		{"a negative paid", "single", 10_000, 14_500, "won", -1, true},
		{"settled with no time", "single", 10_000, 14_500, "lost", 0, false},
		{"open with a settled time", "single", 10_000, 14_500, "open", 0, true},
	} {
		want("23514", bad.name, exec(bet, "BT-x-"+bad.name, player, bad.mode, bad.stake, bad.ret, bad.status, bad.paid, txn(), bad.settled))
	}

	leg := `INSERT INTO bet_legs (bet_id, outcome_id, odds_centi, price_version) VALUES ($1, $2, $3, $4)`
	if err := exec(leg, open, home, 145, 1); err != nil {
		t.Fatalf("a leg as app: %v", err)
	}
	want("23505", "a leg twice", exec(leg, open, home, 145, 1))
	want("23514", "a leg at odds of 1.00", exec(leg, open, draw, 100, 1))
	want("23514", "a leg at price version 0", exec(leg, open, draw, 390, 0))

	settlement := `INSERT INTO settlement_events (market_id, version, outcomes) VALUES ($1, $2, '{"1": "won", "x": "lost", "2": "lost"}')`
	if err := exec(settlement, m1x2, 1); err != nil {
		t.Fatalf("a settlement as app: %v", err)
	}
	want("23505", "a result version applied twice", exec(settlement, m1x2, 1))
	want("23514", "a result version of 0", exec(settlement, m1x2, 0))

	// What ingestion and settlement change, as app.
	for _, sql := range []string{
		`UPDATE competitions SET category = 'Tunisia', name = 'Ligue 1', featured_rank = NULL`,
		`UPDATE events SET status = 'live', score_home = 0, score_away = 0, start_time = now(), updated_at = now() WHERE provider_id = 'derby'`,
		`UPDATE markets SET status = 'suspended', settled_version = 1, updated_at = now()`,
		`UPDATE outcomes SET result = 'won'`,
		`UPDATE current_prices SET odds_centi = 150, version = 2, updated_at = now()`,
		`UPDATE bets SET status = 'won', paid = 29000, settled_at = now(), updated_at = now() WHERE ref = 'BT-1'`,
	} {
		if err := exec(sql); err != nil {
			t.Errorf("%s as app: %v", sql, err)
		}
	}
	// What nobody changes, and nothing is deleted.
	for _, sql := range []string{
		`UPDATE competitions SET sport = sport`, `UPDATE events SET provider_id = provider_id`,
		`UPDATE markets SET event_id = event_id`, `UPDATE outcomes SET market_id = market_id`,
		`UPDATE bets SET stake = stake`, `UPDATE bets SET player_id = player_id`, `UPDATE bets SET potential_return = potential_return`,
		`UPDATE bet_legs SET odds_centi = odds_centi`, `UPDATE settlement_events SET version = version`,
		`DELETE FROM sports`, `DELETE FROM competitions`, `DELETE FROM events`, `DELETE FROM markets`, `DELETE FROM outcomes`,
		`DELETE FROM current_prices`, `DELETE FROM bets`, `DELETE FROM bet_legs`, `DELETE FROM settlement_events`,
	} {
		want("42501", sql, exec(sql))
	}
}
