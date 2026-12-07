//go:build integration

package promos_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/promos"
	"soussabet/backend/internal/settings"
)

// TestWelcomeOfferChosenAtSignup (plan Task 12.1): the welcome offer the player chose at sign-up is granted on their
// first credited online deposit, by its terms (100 % up to 50.000), once; a later deposit grants nothing, and a
// player who chose none, or whose offer has no terms yet (O12), gets nothing.
func TestWelcomeOfferChosenAtSignup(t *testing.T) {
	w := newWorld(t)
	w.deposited(nil, 80_000)
	w.want("the first deposit of 80.000 with the sports welcome offer", 0, 50_000, 0)
	if n := w.num(`SELECT count(*) FROM bonus_grants g JOIN promotions p ON p.id = g.promotion_id
		WHERE g.player_id = $1 AND p.key = 'welcome' AND g.amount = 50000 AND g.wagering_required = 100000 AND g.status = 'active'`, w.player.ID); n != 1 {
		t.Fatalf("welcome grants = %d, want one of 50.000 to be staked twice", n)
	}
	if ref := w.num(`SELECT count(*) FROM ledger_txns t JOIN bonus_grants g ON g.txn_id = t.id
		WHERE t.ref LIKE 'BN-%' AND t.kind = 'bonus_grant'`); ref != 1 {
		t.Errorf("the grant's movement: %d BN- bonus_grant transactions, want 1", ref)
	}
	// A credited deposit makes the next one not the first.
	w.exec(`WITH t AS (INSERT INTO ledger_txns (ref, kind, created_at) VALUES ('DP-1', 'deposit', now()) RETURNING id)
		INSERT INTO payments (ref, player_id, direction, method, provider, amount, status, settle_txn_id) SELECT 'DP-1', $1, 'deposit', 'card', 'fake', 80000, 'succeeded', id FROM t`, w.player.ID)
	w.exec(`UPDATE bonus_grants SET status = 'converted', closed_at = now()`)
	w.deposited(nil, 80_000)
	w.want("a second deposit", 0, 50_000, 0)

	none := newWorld(t)
	none.exec(`UPDATE players SET welcome_offer = 'none' WHERE account_id = $1`, none.player.ID)
	none.deposited(nil, 80_000)
	none.want("no welcome offer chosen", 0, 0, 0)

	unset := newWorld(t)
	unset.tx(func(ctx context.Context, tx pgx.Tx) error {
		unset.setTerms(ctx, tx, nil)
		return nil
	})
	unset.deposited(nil, 80_000)
	unset.want("welcome terms not decided (O12)", 0, 0, 0)
	small := newWorld(t)
	small.deposited(nil, 9_999)
	small.want("a first deposit under the minimum", 0, 0, 0)
}

// TestDepositCodeGrantsOnce (plan Task 12.1): a bonus code grants once per player: checked when the deposit starts
// (CodeOffer) and again when it's credited; used, or while another grant is active, it gives nothing and the
// deposit is still credited. On a first deposit the welcome offer wins and the code stays unused.
func TestDepositCodeGrantsOnce(t *testing.T) {
	w := newWorld(t)
	w.exec(`INSERT INTO promotions (key, area, kind, code, rank) VALUES ('reload', 'casino', 'code', 'RELOAD50', 9)`)
	w.tx(func(ctx context.Context, tx pgx.Tx) error {
		w.setTerms(ctx, tx, map[string]settings.BonusTerms{"welcome": terms, "reload": {MatchBP: 5_000, MaxMillimes: 20_000, WageringX: 1}})
		return nil
	})
	code := func() (int64, bool) {
		var id int64
		var ok bool
		w.tx(func(ctx context.Context, tx pgx.Tx) (err error) {
			id, ok, err = promos.CodeOffer(ctx, tx, w.player.ID, " reload50 ")
			return err
		})
		return id, ok
	}
	reload, ok := code()
	if !ok {
		t.Fatal("RELOAD50 (typed in lower case, with spaces) refused before any grant")
	}
	w.deposited(&reload, 30_000) // the first deposit: the welcome wins
	w.want("a first deposit with a code", 0, 30_000, 0)
	if _, ok := code(); ok {
		t.Error("the code offered while the welcome grant is active")
	}
	w.exec(`WITH t AS (INSERT INTO ledger_txns (ref, kind, created_at) VALUES ('DP-1', 'deposit', now()) RETURNING id)
		INSERT INTO payments (ref, player_id, direction, method, provider, amount, status, settle_txn_id) SELECT 'DP-1', $1, 'deposit', 'card', 'fake', 30000, 'succeeded', id FROM t`, w.player.ID)
	w.exec(`UPDATE bonus_grants SET status = 'converted', closed_at = now()`)
	w.exec(`UPDATE wallets SET balance = 0 WHERE account_id = $1 AND kind = 'bonus'`, w.player.ID) // as a conversion would
	if _, ok := code(); !ok {
		t.Fatal("the unused code refused once the welcome grant closed")
	}
	w.deposited(&reload, 30_000)
	w.want("a deposit with the code", 0, 15_000, 0)
	w.exec(`UPDATE bonus_grants SET status = 'converted', closed_at = now()`)
	if _, ok := code(); ok {
		t.Error("the code offered again after it granted")
	}
	w.deposited(&reload, 30_000) // a code checked at the start, used meanwhile
	w.want("the code a second time", 0, 15_000, 0)
	if n := w.num(`SELECT count(*) FROM bonus_grants WHERE player_id = $1`, w.player.ID); n != 2 {
		t.Errorf("grants = %d, want the welcome and the code once each", n)
	}
	for _, bad := range []string{"", "NOPE", "ACCA"} {
		w.tx(func(ctx context.Context, tx pgx.Tx) error {
			if _, ok, err := promos.CodeOffer(ctx, tx, w.player.ID, bad); ok || err != nil {
				t.Errorf("code %q: ok %v, %v; want refused", bad, ok, err)
			}
			return nil
		})
	}
}

// TestBonusSpentAfterCash (plan Task 12.1; the stake rule of 10.5 and 11.5): a stake takes the player's cash first,
// then the bonus.
func TestBonusSpentAfterCash(t *testing.T) {
	w := newWorld(t)
	w.fund(20_000)
	w.deposited(nil, 30_000)
	w.want("cash and a welcome bonus", 20_000, 30_000, 0)
	w.stake(25_000)
	w.want("a stake of 25.000", 0, 25_000, 0)
}

// TestWageringProgressCounts (plan Task 12.1): every stake placed while a grant is active counts in full, once (a
// retried count changes nothing); a stake given back stops counting; once the stakes reach the grant's requirement the
// whole bonus turns into cash (debt first) under a BN- conversion and the grant closes; later stakes count toward
// nothing.
func TestWageringProgressCounts(t *testing.T) {
	w := newWorld(t)
	w.fund(100_000)
	w.deposited(nil, 30_000) // 30.000 of bonus, 60.000 to stake
	progress := func() int64 { return w.num(`SELECT coalesce(sum(amount), 0) FROM bonus_wagering`) }
	first := w.stake(25_000)
	w.tx(func(ctx context.Context, tx pgx.Tx) error {
		return promos.CountStake(ctx, tx, w.player.ID, first, 25_000)
	})
	if p := progress(); p != 25_000 {
		t.Fatalf("progress after one stake counted twice = %d, want 25.000", p)
	}
	given := w.stake(10_000)
	w.tx(func(ctx context.Context, tx pgx.Tx) error { return promos.Uncount(ctx, tx, given) })
	if p := progress(); p != 25_000 {
		t.Fatalf("progress after a stake given back = %d, want 25.000", p)
	}
	w.stake(30_000)
	w.owe(40_000) // cash 35.000 → 0 and 5.000 owed
	w.want("55.000 staked, 5.000 owed", 0, 30_000, -5_000)
	if s := w.num(`SELECT count(*) FROM bonus_grants WHERE status = 'active'`); s != 1 {
		t.Fatalf("active grants at 55.000 of 60.000 = %d, want 1", s)
	}
	w.stake(5_000) // from bonus: 60.000 staked, the 25.000 left converts
	w.want("wagering met", 20_000, 0, 0)
	if n := w.num(`SELECT count(*) FROM bonus_grants g JOIN ledger_txns t ON t.id = g.close_txn_id
		WHERE g.status = 'converted' AND g.closed_at IS NOT NULL AND t.kind = 'bonus_conversion' AND t.ref LIKE 'BN-%'`); n != 1 {
		t.Fatalf("converted grants with a BN- conversion = %d, want 1", n)
	}
	rows := w.num(`SELECT count(*) FROM bonus_wagering`)
	w.stake(1_000)
	if n := w.num(`SELECT count(*) FROM bonus_wagering`); n != rows {
		t.Errorf("a stake after the conversion counted (%d rows, was %d)", n, rows)
	}
}

// TestPaybackSplitsByStake (the user's M12 ruling): what a stake brings back is split by what it took from cash and
// from bonus, the bonus part rounded down; a correction moves each wallet to the split of the new amount, so a full
// give-back returns the stake's own legs; once the grant has converted, the bonus part is cash.
func TestPaybackSplitsByStake(t *testing.T) {
	w := newWorld(t)
	w.fund(20_000)
	w.deposited(nil, 30_000)
	s := w.stake(40_000) // 20.000 cash, 20.000 bonus
	w.want("the stake", 0, 10_000, 0)
	w.payback([]int64{s}, 0, 100_001)
	w.want("a win of 100.001", 50_001, 60_000, 0)
	w.payback([]int64{s}, 100_001, 0)
	w.want("corrected to lost", 0, 10_000, 0)
	w.payback([]int64{s}, 0, 40_000)
	w.want("void: the stake given back", 20_000, 30_000, 0)
	w.exec(`UPDATE bonus_grants SET status = 'converted', closed_at = now()`)
	w.payback([]int64{s}, 40_000, 80_000)
	w.want("a correction after the grant converted", 60_000, 30_000, 0)
	cash := w.stake(10_000) // all cash
	w.payback([]int64{cash}, 0, 15_000)
	w.want("a cash stake's win", 65_000, 30_000, 0)
}

// TestStakeBeforeGrantNotCounted: a stake placed before the grant (a bet that settles after a bonus was granted)
// doesn't count toward it.
func TestStakeBeforeGrantNotCounted(t *testing.T) {
	w := newWorld(t)
	w.fund(50_000)
	early := w.stake(20_000) // no grant yet
	w.exec(`UPDATE ledger_txns SET created_at = created_at - interval '1 minute' WHERE id = $1`, early)
	w.deposited(nil, 30_000)
	w.tx(func(ctx context.Context, tx pgx.Tx) error {
		return promos.CountStake(ctx, tx, w.player.ID, early, 20_000)
	})
	if n := w.num(`SELECT count(*) FROM bonus_wagering`); n != 0 {
		t.Errorf("a stake older than the grant counted (%d rows)", n)
	}
}

// TestNoGrantWhileExcluded (spec §5.10): a deposit started before a break or a self-exclusion and credited during it
// credits its cash, but no bonus.
func TestNoGrantWhileExcluded(t *testing.T) {
	w := newWorld(t)
	w.exec(`INSERT INTO safer_settings (player_id, break_until) VALUES ($1, now() + interval '1 day')`, w.player.ID)
	w.deposited(nil, 30_000)
	w.want("a first deposit credited on a break", 0, 0, 0)
	if n := w.num(`SELECT count(*) FROM bonus_grants`); n != 0 {
		t.Errorf("grants on a break = %d, want 0", n)
	}
}
