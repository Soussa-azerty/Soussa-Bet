//go:build integration

package wallet_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/casino/casinotest"
	"soussabet/backend/internal/maxwin"
	"soussabet/backend/internal/money"
)

// setMonth sets p's winnings counted in the month of the world's clock.
func setMonth(w *casinotest.World, p accounts.Account, paid money.Millimes) {
	w.T.Helper()
	w.Exec(`INSERT INTO monthly_payouts (player_id, month, paid) VALUES ($1, $2, $3)
		ON CONFLICT (player_id, month) DO UPDATE SET paid = excluded.paid`, p.ID, maxwin.Month(w.Clock.Now()), int64(paid))
}

func monthPaid(w *casinotest.World, p accounts.Account) int {
	w.T.Helper()
	return w.Count(`SELECT paid FROM monthly_payouts WHERE player_id = $1 AND month = $2`, p.ID, maxwin.Month(w.Clock.Now()))
}

// lastRound is the newest round in p's game history: what it won and what it left unpaid.
func lastRound(t *testing.T, w *casinotest.World, p accounts.Account) (win, unpaid int64) {
	t.Helper()
	r := w.As(p).Do(http.MethodGet, "/api/me/game-rounds", nil, "")
	items, _ := r.Body["items"].([]any)
	if r.Status != http.StatusOK || len(items) == 0 {
		t.Fatalf("game history: %d %s", r.Status, r.Raw)
	}
	round := items[0].(map[string]any)
	return casinotest.Num(round["winMillimes"]), casinotest.Num(round["unpaidMillimes"])
}

// TestCreditCappedAtMonthlyMax (spec 2026-12-05 § C): a win pays at most what's left of the month's maximum, the
// aggregator still hears success, the round keeps what wasn't paid, and real-money play then pauses.
func TestCreditCappedAtMonthlyMax(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 10_000)
	s := sit(w, w.Yassine, "bulldog-bonanza")
	wantBalance(t, "the stake", s.debit("d-1", "r-1", 1_000), 9_000)
	setMonth(w, w.Yassine, maxwin.Cap-1_000_000)
	wantBalance(t, "a win past what's left", s.credit("c-1", "r-1", 5_000_000), 1_009_000)
	wantBalance(t, "the same credit again", s.credit("c-1", "r-1", 5_000_000), 1_009_000)
	if win, unpaid := lastRound(t, w, w.Yassine); win != 1_000_000 || unpaid != 4_000_000 {
		t.Errorf("round won %d, unpaid %d; want 1.000.000 and 4.000.000", win, unpaid)
	}
	if got := monthPaid(w, w.Yassine); got != int(maxwin.Cap) {
		t.Errorf("month at %d, want the cap", got)
	}
	if r := s.debit("d-2", "r-2", 1_000); r.Status != http.StatusConflict || r.Body["code"] != "MONTHLY_MAX_REACHED" {
		t.Errorf("a stake at the cap: %d %s, want 409 MONTHLY_MAX_REACHED", r.Status, r.Raw)
	}
}

// TestCreditAtCapPaysNothing: a round staked before the cap and won after it pays nothing and posts nothing.
func TestCreditAtCapPaysNothing(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 10_000)
	s := sit(w, w.Yassine, "bulldog-bonanza")
	wantBalance(t, "the stake", s.debit("d-1", "r-1", 1_000), 9_000)
	setMonth(w, w.Yassine, maxwin.Cap)
	wantBalance(t, "a win at the cap", s.credit("c-1", "r-1", 2_000_000), 9_000)
	if n := w.Count(`SELECT count(*) FROM ledger_txns WHERE kind = 'win'`); n != 0 {
		t.Errorf("%d win postings, want 0", n)
	}
	if win, unpaid := lastRound(t, w, w.Yassine); win != 0 || unpaid != 2_000_000 {
		t.Errorf("round won %d, unpaid %d; want 0 and 2.000.000", win, unpaid)
	}
}

// TestJackpotCappedAtMonthlyMax: a prize pays at most what's left; the drop and the notification say what was paid
// and what wasn't.
func TestJackpotCappedAtMonthlyMax(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 10_000)
	due(w, "minor", 50_000, time.Hour)
	setMonth(w, w.Yassine, maxwin.Cap-10_000)
	s := sit(w, w.Yassine, "bulldog-bonanza")
	wantBalance(t, "the capped prize", s.debit("d-1", "r-1", 1_000), 10_000-1_000+10_000)
	if p := paid(w); p != 10_000 {
		t.Errorf("paid %d, want 10000", p)
	}
	var data string
	if err := w.Pool.QueryRow(context.Background(), `SELECT data::text FROM notifications WHERE player_id = $1`, w.Yassine.ID).Scan(&data); err != nil {
		t.Fatal(err)
	}
	if data != `{"tier": "minor", "amountMillimes": 10000, "unpaidMillimes": 40000}` {
		t.Errorf("notification %s", data)
	}
}
