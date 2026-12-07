//go:build integration

package settlement_test

import (
	"context"
	"testing"
	"time"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/maxwin"
	"soussabet/backend/internal/money"
)

// setMonth sets p's winnings counted in month (its key from maxwin.Month).
func (w *world) setMonth(p accounts.Account, month time.Time, paid money.Millimes) {
	w.t.Helper()
	w.exec(`INSERT INTO monthly_payouts (player_id, month, paid) VALUES ($1, $2, $3)
		ON CONFLICT (player_id, month) DO UPDATE SET paid = excluded.paid`, p.ID, month, int64(paid))
}

// monthPaid is p's count in month, -1 without a row.
func (w *world) monthPaid(p accounts.Account, month time.Time) int64 {
	w.t.Helper()
	return w.count(`SELECT coalesce((SELECT paid FROM monthly_payouts WHERE player_id = $1 AND month = $2), -1)`, p.ID, month)
}

func (w *world) unpaid(ref string) (unpaid int64, paidMonth *time.Time) {
	w.t.Helper()
	if err := w.super.QueryRow(context.Background(), `SELECT unpaid, paid_month FROM bets WHERE ref = $1`, ref).Scan(&unpaid, &paidMonth); err != nil {
		w.t.Fatal(err)
	}
	return unpaid, paidMonth
}

// TestSettleCapsWin (spec 2026-12-05 § C): a win pays at most what's left of the month's maximum; the rest is kept on
// the bet as unpaid.
func TestSettleCapsWin(t *testing.T) {
	w := newWorld(t)
	ref := w.bet(w.yassine, 10_000_000, pick{"m1/1", 500}) // returns 50.000.000
	month := maxwin.Month(time.Now())
	w.setMonth(w.yassine, month, 70_000_000)
	w.apply(result("m1", 1, "1"))
	w.wantBet(ref, "won", 30_000_000)
	w.wantWallets(w.yassine, 30_000_000, 0)
	if u, m := w.unpaid(ref); u != 20_000_000 || m == nil || !m.Equal(month) {
		t.Errorf("unpaid %d in month %v, want 20.000.000 in %v", u, m, month)
	}
	if got := w.monthPaid(w.yassine, month); got != int64(maxwin.Cap) {
		t.Errorf("month at %d, want the cap", got)
	}
}

// TestTakeBackLowersPaidMonth: a win taken back lowers the month it was paid in, not this month.
func TestTakeBackLowersPaidMonth(t *testing.T) {
	w := newWorld(t)
	ref := w.bet(w.yassine, 10_000_000, pick{"m1/1", 500})
	month := maxwin.Month(time.Now())
	w.setMonth(w.yassine, month, 70_000_000)
	w.apply(result("m1", 1, "1"))
	if got := w.monthPaid(w.yassine, month); got != int64(maxwin.Cap) {
		t.Fatalf("month at %d after the win, want the cap", got)
	}
	last := maxwin.Month(month.AddDate(0, 0, -1))
	w.exec(`UPDATE monthly_payouts SET month = $1 WHERE player_id = $2`, last, w.yassine.ID)
	w.exec(`UPDATE bets SET paid_month = $1 WHERE ref = $2`, last, ref)
	w.apply(result("m1", 2, "X"))
	w.wantBet(ref, "lost", 0)
	w.wantWallets(w.yassine, 0, 0)
	if got := w.monthPaid(w.yassine, last); got != 70_000_000 {
		t.Errorf("last month at %d, want 70.000.000", got)
	}
	if got := w.monthPaid(w.yassine, month); got != -1 {
		t.Errorf("this month at %d, want no row", got)
	}
	if u, _ := w.unpaid(ref); u != 0 {
		t.Errorf("unpaid %d on a lost bet, want 0", u)
	}
}

// TestVoidRefundAtCap: a void bet gives its whole stake back at the cap; a refund counts nothing.
func TestVoidRefundAtCap(t *testing.T) {
	w := newWorld(t)
	ref := w.bet(w.yassine, 5_000, pick{"m1/X", 390})
	month := maxwin.Month(time.Now())
	w.setMonth(w.yassine, month, maxwin.Cap)
	w.apply(result("m1", 1, ""))
	w.wantBet(ref, "void", 5_000)
	w.wantWallets(w.yassine, 5_000, 0)
	if got := w.monthPaid(w.yassine, month); got != int64(maxwin.Cap) {
		t.Errorf("month at %d, want the cap", got)
	}
}

// TestResettleKeepsUnpaid (final review): a capped win resettled with the same result in a later month pays nothing
// more; what the cap kept back stays unpaid.
func TestResettleKeepsUnpaid(t *testing.T) {
	w := newWorld(t)
	ref := w.bet(w.yassine, 10_000_000, pick{"m1/1", 500}) // returns 50.000.000
	month := maxwin.Month(time.Now())
	w.setMonth(w.yassine, month, 70_000_000)
	w.apply(result("m1", 1, "1"))
	w.wantBet(ref, "won", 30_000_000)
	last := maxwin.Month(month.AddDate(0, 0, -1))
	w.exec(`UPDATE monthly_payouts SET month = $1 WHERE player_id = $2`, last, w.yassine.ID)
	w.exec(`UPDATE bets SET paid_month = $1 WHERE ref = $2`, last, ref)
	w.apply(result("m1", 2, "1"))
	w.wantBet(ref, "won", 30_000_000)
	w.wantWallets(w.yassine, 30_000_000, 0)
	if u, m := w.unpaid(ref); u != 20_000_000 || m == nil || !m.Equal(last) {
		t.Errorf("unpaid %d in month %v, want 20.000.000 in %v", u, m, last)
	}
	if got := w.monthPaid(w.yassine, month); got != -1 {
		t.Errorf("this month at %d, want no row", got)
	}
}
