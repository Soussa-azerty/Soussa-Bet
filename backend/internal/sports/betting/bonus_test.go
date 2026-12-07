//go:build integration

package betting_test

import (
	"testing"
)

// TestBonusBetWageringAndCashOut (the user's M12 rulings): an open bet doesn't count toward the wagering yet (settlement
// counts it once it settles won or lost); cashing it out pays the value split by what the stake took from cash and
// from bonus, and it never counts.
func TestBonusBetWageringAndCashOut(t *testing.T) {
	w := newWorld(t)
	w.give(w.yassine, "cash", 10_000)
	w.give(w.yassine, "bonus", 30_000)
	w.exec(`INSERT INTO bonus_grants (player_id, promotion_id, amount, wagering_required, txn_id)
		SELECT $1, p.id, 30000, 1000000, (SELECT max(id) FROM ledger_txns) FROM promotions p WHERE p.key = 'welcome'`, w.yassine.ID)
	b := w.as(w.yassine)
	ref := place(t, b, single(20_000, pick{w.f2Home, 172, 1})) // 10.000 cash, 10.000 bonus
	counted := func() int64 {
		return w.count(`SELECT coalesce(sum(bw.amount), 0) FROM bonus_wagering bw JOIN bets x ON x.stake_txn_id = bw.stake_txn_id WHERE x.ref = $1`, ref)
	}
	if c := counted(); c != 0 {
		t.Fatalf("wagering counted for an open bet = %d, want 0 until it settles", c)
	}
	want(t, "the cash-out", cashOut(b, ref, 20_000, key()), 200, "")
	if c, bo := w.balance(w.yassine.ID, "cash"), w.balance(w.yassine.ID, "bonus"); c != 10_000 || bo != 30_000 {
		t.Errorf("after cashing out 20.000: cash %d, bonus %d; want 10.000 and 30.000 (half each)", c, bo)
	}
	if c := counted(); c != 0 {
		t.Errorf("a cashed-out bet still counts %d toward the wagering, want 0", c)
	}
}

// TestBonusCashOutAfterConvertingStake: a bet that reaches the wagering requirement, cashed out at once, doesn't turn
// its bonus share into cash: the bonus share of the cash-out goes back to bonus (the cash-out ruling's point).
func TestBonusCashOutAfterConvertingStake(t *testing.T) {
	w := newWorld(t)
	w.give(w.yassine, "bonus", 30_000)
	w.exec(`INSERT INTO bonus_grants (player_id, promotion_id, amount, wagering_required, txn_id)
		SELECT $1, p.id, 30000, 20000, (SELECT max(id) FROM ledger_txns) FROM promotions p WHERE p.key = 'welcome'`, w.yassine.ID)
	b := w.as(w.yassine)
	ref := place(t, b, single(20_000, pick{w.f2Home, 172, 1})) // all bonus, the whole requirement
	want(t, "the cash-out", cashOut(b, ref, 20_000, key()), 200, "")
	if c, bo := w.balance(w.yassine.ID, "cash"), w.balance(w.yassine.ID, "bonus"); c != 0 || bo != 30_000 {
		t.Errorf("after staking the requirement from bonus and cashing out: cash %d, bonus %d; want 0 and 30.000", c, bo)
	}
}
