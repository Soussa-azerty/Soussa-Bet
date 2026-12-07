//go:build integration

package betting_test

import (
	"encoding/json"
	"testing"
	"time"

	"soussabet/backend/internal/maxwin"
	"soussabet/backend/internal/money"
)

func (w *world) setMonth(paid money.Millimes) {
	w.t.Helper()
	w.exec(`INSERT INTO monthly_payouts (player_id, month, paid) VALUES ($1, $2, $3)
		ON CONFLICT (player_id, month) DO UPDATE SET paid = excluded.paid`, w.yassine.ID, maxwin.Month(time.Now()), int64(paid))
}

func leftIn(t *testing.T, raw string) int64 {
	t.Helper()
	var out struct{ Details struct{ LeftMillimes int64 } }
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatal(err)
	}
	return out.Details.LeftMillimes
}

// TestPlaceRefusedOverMonthlyMax (spec 2026-12-05 § C): a bet that could return more than what's left of the month's
// maximum winnings is refused and nothing is taken; within it, it's placed.
func TestPlaceRefusedOverMonthlyMax(t *testing.T) {
	w := newWorld(t)
	w.give(w.yassine, "cash", 1_000_000)
	b := w.as(w.yassine)
	w.setMonth(maxwin.Cap - 50_000)
	r := b.Do("POST", "/api/bets", single(100_000, pick{w.f2Home, 172, 1}), key()) // returns 172.000
	want(t, "a return past what's left", r, 409, "MAX_WINNINGS")
	if l := leftIn(t, r.Raw); l != 50_000 {
		t.Errorf("leftMillimes %d, want 50.000", l)
	}
	w.noStake(t, 1_000_000)
	w.setMonth(maxwin.Cap - 172_000)
	want(t, "a return of exactly what's left", b.Do("POST", "/api/bets", single(100_000, pick{w.f2Home, 172, 1}), key()), 201, "")
}

// TestCashOutRefusedOverMonthlyMax: a cash-out is refused, never cut, past what's left; within it, it counts.
func TestCashOutRefusedOverMonthlyMax(t *testing.T) {
	w := newWorld(t)
	w.give(w.yassine, "cash", 100_000)
	w.margin(500)
	b := w.as(w.yassine)
	ref := place(t, b, multiple(20_000, pick{w.f2Home, 172, 1}, pick{w.f3Home, 250, 1})) // offers 19.000
	w.setMonth(maxwin.Cap - 10_000)
	r := cashOut(b, ref, 19_000, key())
	want(t, "a cash-out past what's left", r, 409, "MAX_WINNINGS")
	if l := leftIn(t, r.Raw); l != 10_000 {
		t.Errorf("leftMillimes %d, want 10.000", l)
	}
	if s, _ := w.betStatus(ref); s != "open" {
		t.Errorf("bet %s after a refused cash-out, want open", s)
	}
	w.setMonth(maxwin.Cap - 19_000)
	want(t, "a cash-out within what's left", cashOut(b, ref, 19_000, key()), 200, "")
	month := maxwin.Month(time.Now())
	if got := w.count(`SELECT paid FROM monthly_payouts WHERE player_id = $1 AND month = $2`, w.yassine.ID, month); got != int64(maxwin.Cap) {
		t.Errorf("month at %d, want the cap", got)
	}
	if n := w.count(`SELECT count(*) FROM bets WHERE ref = $1 AND paid_month = $2`, ref, month); n != 1 {
		t.Error("the cashed-out bet's paid_month isn't this month")
	}
}
