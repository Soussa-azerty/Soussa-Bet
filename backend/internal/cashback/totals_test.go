//go:build integration

package cashback_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/cashback"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/tunis"
)

var allProducts = []string{"sports", "casino", "liveCasino"}

// inputsOf is one player's inputs for d, read through the page the job reads.
func (w *world) inputsOf(id int64, d tunis.Day, terms cashback.Terms) cashback.Inputs {
	w.t.Helper()
	page, err := cashback.Page(context.Background(), w.pool, d, terms, id-1, 1)
	if err != nil {
		w.t.Fatal(err)
	}
	if len(page) != 1 || page[0].ID != id {
		w.t.Fatalf("page after %d = %+v; want player %d", id-1, page, id)
	}
	return page[0].Inputs
}

func termsFor(t *testing.T, d tunis.Day, products ...string) cashback.Terms {
	t.Helper()
	at, err := cashback.PayoutAt(d, "09:00")
	if err != nil {
		t.Fatal(err)
	}
	return cashback.Terms{RateBP: 1000, PayoutAt: at, Products: products}
}

// TestCashbackUsesTunisDay (Review Focus #3): 23:00–24:00 UTC is already the next day in Tunis. A stake at
// 2026-10-16 23:30 UTC belongs to Tunis day 2026-10-17; on a recent day, a stake at 00:30 Tunis (23:30 UTC the day
// before) counts, and one at 00:00 Tunis the next day doesn't.
func TestCashbackUsesTunisDay(t *testing.T) {
	if got := tunis.DayOf(time.Date(2026, 10, 16, 23, 30, 0, 0, time.UTC)); got != (tunis.Day{Year: 2026, Month: time.October, Day: 17}) {
		t.Fatalf("2026-10-16 23:30 UTC is Tunis day %v; want 2026-10-17", got)
	}
	w := newWorld(t)
	p, pw := w.player("Yassine")
	d := pastDay()
	start, end := tunis.Bounds(d)
	early := start.Add(30 * time.Minute)
	if early.UTC().Day() == start.Add(time.Hour).Day() || early.UTC().Hour() != 23 {
		t.Fatalf("test setup: %v should be 23:30 UTC on the day before", early)
	}
	w.stake(pw, "sports", 10_000, early)
	w.win(pw, "sports", 4_000, end.Add(-time.Second))
	w.stake(pw, "sports", 7_000, end) // 00:00 Tunis on d+1

	got := w.inputsOf(p.ID, d, termsFor(t, d, allProducts...))
	if got.Stakes != 10_000 || got.Wins != 4_000 {
		t.Errorf("day %v: stakes %d, wins %d; want 10 000 and 4 000", d, got.Stakes, got.Wins)
	}
	before := tunis.DayOf(start.Add(-time.Hour))
	if got := w.inputsOf(p.ID, before, termsFor(t, before, allProducts...)); got.Stakes != 0 || got.Wins != 0 {
		t.Errorf("day %v (UTC date of the early stake): stakes %d, wins %d; want none", before, got.Stakes, got.Wins)
	}
}

// TestDisabledProductExcluded: only the products enabled in settings count, stakes and wins alike.
func TestDisabledProductExcluded(t *testing.T) {
	w := newWorld(t)
	p, pw := w.player("Yassine")
	d := pastDay()
	start, _ := tunis.Bounds(d)
	w.stake(pw, "sports", 10_000, start.Add(time.Hour))
	w.stake(pw, "casino", 5_000, start.Add(2*time.Hour))
	w.win(pw, "casino", 1_000, start.Add(3*time.Hour))

	if got := w.inputsOf(p.ID, d, termsFor(t, d, "sports")); got.Stakes != 10_000 || got.Wins != 0 {
		t.Errorf("sports only: stakes %d, wins %d; want 10 000 and 0", got.Stakes, got.Wins)
	}
	if got := w.inputsOf(p.ID, d, termsFor(t, d, "sports", "casino")); got.Stakes != 15_000 || got.Wins != 1_000 {
		t.Errorf("sports and casino: stakes %d, wins %d; want 15 000 and 1 000", got.Stakes, got.Wins)
	}
	if got := w.inputsOf(p.ID, d, termsFor(t, d)); got.Stakes != 0 || got.Wins != 0 {
		t.Errorf("no product: stakes %d, wins %d; want none", got.Stakes, got.Wins)
	}
}

// TestWinRepayingDebtCounts: a win that goes to the debt first is still a win; counting only cash would pay
// cashback on a loss the player didn't make.
func TestWinRepayingDebtCounts(t *testing.T) {
	w := newWorld(t)
	p, pw := w.player("Yassine")
	d := pastDay()
	start, _ := tunis.Bounds(d)
	w.post(ledger.KindTopUp, ledger.PrefixTP, nil, pw.Debt, w.mint, 3_000) // owes 3 TND
	w.stake(pw, "sports", 10_000, start.Add(time.Hour))
	var ref string
	w.tx(func(tx pgx.Tx) error {
		legs, err := ledger.CreditPlayerLegs(context.Background(), tx, pw, 8_000)
		if err != nil {
			return err
		}
		txn, err := ledger.Post(context.Background(), tx, ledger.Posting{Kind: ledger.KindWin, Prefix: ledger.PrefixBT,
			Meta: map[string]any{"product": "sports"}, Legs: append(legs, ledger.Leg{WalletID: w.house, Amount: -8_000})})
		ref = txn.Ref
		return err
	})
	w.moveTo(ref, start.Add(2*time.Hour))
	if got := w.inputsOf(p.ID, d, termsFor(t, d, allProducts...)); got.Stakes != 10_000 || got.Wins != 8_000 {
		t.Errorf("stakes %d, wins %d; want 10 000 and 8 000 (3 of them repaid the debt)", got.Stakes, got.Wins)
	}
}

// withdraw posts each withdrawal the spec names (online request, cash-out code request, counter cash-out).
func (w *world) withdraw(kind string, pw ledger.PlayerWallets) string {
	switch kind {
	case "counter cash-out":
		return w.post(ledger.KindWithdrawal, ledger.PrefixWD, map[string]any{"channel": "counter"}, pw.Cash, w.mint, 1_000)
	case "online withdrawal":
		return w.post(ledger.KindWithdrawal, ledger.PrefixWD, map[string]any{"channel": "online"}, pw.Cash, pw.Hold, 1_000)
	default: // a cash-out code request
		return w.post(ledger.KindCodeRequest, ledger.PrefixCC, nil, pw.Cash, pw.Hold, 1_000)
	}
}

// TestCodeRequestCountsAsWithdrawal ("brief rules easy to drop"): a cash-out code request, like a counter cash-out
// or an online withdrawal, in the 24 hours before the payout skips the day; one before the window doesn't.
func TestCodeRequestCountsAsWithdrawal(t *testing.T) {
	w := newWorld(t)
	d := pastDay()
	start, _ := tunis.Bounds(d)
	terms := termsFor(t, d, allProducts...)
	for _, kind := range []string{"cash-out code request", "counter cash-out", "online withdrawal"} {
		p, pw := w.player(kind)
		w.stake(pw, "sports", 10_000, start.Add(time.Hour))
		w.moveTo(w.withdraw(kind, pw), terms.PayoutAt.Add(-time.Hour))
		in := w.inputsOf(p.ID, d, terms)
		if got := cashback.Compute(in); got.Status != cashback.StatusSkipped {
			t.Errorf("%s an hour before payout: %+v (withdrawals %v); want skipped_withdrawal", kind, got, in.Withdrawals)
		}

		q, qw := w.player(kind + " early")
		w.stake(qw, "sports", 10_000, start.Add(time.Hour))
		w.moveTo(w.withdraw(kind, qw), terms.PayoutAt.Add(-25*time.Hour))
		if got := cashback.Compute(w.inputsOf(q.ID, d, terms)); got.Status != cashback.StatusPaid || got.Amount != 1_000 {
			t.Errorf("%s 25 hours before payout: %+v; want paid 1 000", kind, got)
		}
	}
}

// TestCancelledCodeStillCounts (O8's default): cancelling the code gives the hold back, but the request still
// counts as a withdrawal.
func TestCancelledCodeStillCounts(t *testing.T) {
	w := newWorld(t)
	p, pw := w.player("Yassine")
	d := pastDay()
	start, _ := tunis.Bounds(d)
	terms := termsFor(t, d, allProducts...)
	w.stake(pw, "sports", 10_000, start.Add(time.Hour))
	w.moveTo(w.post(ledger.KindCodeRequest, ledger.PrefixCC, nil, pw.Cash, pw.Hold, 1_000), terms.PayoutAt.Add(-2*time.Hour))
	w.moveTo(w.post(ledger.KindCodeRelease, ledger.PrefixCC, nil, pw.Hold, pw.Cash, 1_000), terms.PayoutAt.Add(-time.Hour))
	if got := cashback.Compute(w.inputsOf(p.ID, d, terms)); got.Status != cashback.StatusSkipped {
		t.Fatalf("%+v; want skipped_withdrawal", got)
	}
}

// TestPageSkipsPaidPlayers: pages run in player order after the cursor, and a player with a result for the day is
// left out (a rerun reads only who is still unpaid).
func TestPageSkipsPaidPlayers(t *testing.T) {
	w := newWorld(t)
	a, _ := w.player("Yassine")
	b, _ := w.player("Ines")
	c, _ := w.player("Mehdi")
	d := pastDay()
	terms := termsFor(t, d, allProducts...)
	if _, err := w.super.Exec(context.Background(), `INSERT INTO cashback_results (player_id, business_date, net_loss, amount, status, ref)
		VALUES ($1, $2, 1, 0, 'skipped_withdrawal', 'CB-' || nextval('ref_cb'))`, b.ID, d.String()); err != nil {
		t.Fatal(err)
	}
	page, err := cashback.Page(context.Background(), w.pool, d, terms, 0, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 2 || page[0].ID != a.ID || page[1].ID != c.ID {
		t.Fatalf("page = %+v; want players %d and %d", page, a.ID, c.ID)
	}
	if page, err = cashback.Page(context.Background(), w.pool, d, terms, c.ID, 2); err != nil || len(page) != 0 {
		t.Fatalf("page after the last = %+v, %v; want empty", page, err)
	}
}

// TestBonusStakesEarnNoCashback (the user's M12 ruling): net loss counts cash-funded stakes only: a stake from the
// bonus wallet, and the bonus part of a win, leave it alone.
func TestBonusStakesEarnNoCashback(t *testing.T) {
	w := newWorld(t)
	p, pw := w.player("Yassine")
	d := pastDay()
	start, _ := tunis.Bounds(d)
	w.post(ledger.KindTopUp, ledger.PrefixTP, nil, w.mint, pw.Bonus, 20_000)
	w.stake(pw, "sports", 10_000, start.Add(time.Hour))
	w.moveTo(w.post(ledger.KindStake, ledger.PrefixBT, map[string]any{"product": "sports"}, pw.Bonus, w.house, 8_000), start.Add(2*time.Hour))
	w.moveTo(w.post(ledger.KindWin, ledger.PrefixBT, map[string]any{"product": "sports"}, w.house, pw.Bonus, 3_000), start.Add(3*time.Hour))
	if got := w.inputsOf(p.ID, d, termsFor(t, d, allProducts...)); got.Stakes != 10_000 || got.Wins != 0 {
		t.Errorf("stakes %d, wins %d; want the cash stake 10 000 and no win", got.Stakes, got.Wins)
	}
}
