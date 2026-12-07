package cashback_test

import (
	"testing"
	"time"

	"soussabet/backend/internal/cashback"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/tunis"
)

// day17 is Tunis day 2026-10-17, paid on the 18th at 09:00 Tunis (08:00 UTC).
var (
	day17    = tunis.Day{Year: 2026, Month: time.October, Day: 17}
	payout18 = time.Date(2026, 10, 18, 8, 0, 0, 0, time.UTC)
)

func lost(withdrawals ...time.Time) cashback.Inputs {
	return cashback.Inputs{Day: day17, Stakes: 50_000, Wins: 20_000, Withdrawals: withdrawals, RateBP: 1000, PayoutAt: payout18}
}

func TestPayoutAtIsTheNextTunisDay(t *testing.T) {
	got, err := cashback.PayoutAt(day17, "09:00")
	if err != nil || !got.Equal(payout18) {
		t.Fatalf("PayoutAt(2026-10-17, 09:00) = %v, %v; want %v", got, err, payout18)
	}
	end := tunis.Day{Year: 2026, Month: time.December, Day: 31}
	if got, _ := cashback.PayoutAt(end, "00:30"); !got.Equal(time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC)) {
		t.Errorf("PayoutAt(2026-12-31, 00:30) = %v; want 2027-01-01 00:30 Tunis", got)
	}
	if _, err := cashback.PayoutAt(day17, "9:00"); err == nil {
		t.Error("PayoutAt accepted a malformed time")
	}
}

// TestWithdrawalWithin24hSkips: a withdrawal in (PayoutAt − 24 h, PayoutAt] skips the day, which still keeps its
// net loss for the "Not paid" row.
func TestWithdrawalWithin24hSkips(t *testing.T) {
	for name, w := range map[string]time.Time{
		"a minute before payout":           payout18.Add(-time.Minute),
		"at the payout time":               payout18,
		"24 hours less a second before":    payout18.Add(-24*time.Hour + time.Second),
		"during the day the loss was made": payout18.Add(-20 * time.Hour),
	} {
		got := cashback.Compute(lost(w))
		if got.Status != cashback.StatusSkipped || got.Amount != 0 || got.NetLoss != 30_000 {
			t.Errorf("%s: %+v; want skipped_withdrawal, amount 0, net loss 30 000", name, got)
		}
	}
}

func TestWithdrawalJustOutside24hPays(t *testing.T) {
	for name, w := range map[string]time.Time{
		"24 hours and a second before": payout18.Add(-24*time.Hour - time.Second),
		"exactly 24 hours before":      payout18.Add(-24 * time.Hour),
		"a second after payout":        payout18.Add(time.Second),
	} {
		got := cashback.Compute(lost(w))
		if got.Status != cashback.StatusPaid || got.Amount != 3_000 {
			t.Errorf("%s: %+v; want paid 3 000", name, got)
		}
	}
	if got := cashback.Compute(lost()); got.Status != cashback.StatusPaid || got.Amount != 3_000 || got.NetLoss != 30_000 {
		t.Errorf("no withdrawal: %+v; want paid 3 000 on a net loss of 30 000", got)
	}
}

func TestNetWinNoRow(t *testing.T) {
	for name, in := range map[string]cashback.Inputs{
		"net win":         {Stakes: 20_000, Wins: 50_000, RateBP: 1000, PayoutAt: payout18},
		"break even":      {Stakes: 20_000, Wins: 20_000, RateBP: 1000, PayoutAt: payout18},
		"no play":         {RateBP: 1000, PayoutAt: payout18, Withdrawals: []time.Time{payout18}},
		"net win, w/draw": {Stakes: 20_000, Wins: 50_000, RateBP: 1000, PayoutAt: payout18, Withdrawals: []time.Time{payout18}},
	} {
		if got := cashback.Compute(in); got.Status != cashback.StatusNone || got.Amount != 0 {
			t.Errorf("%s: %+v; want none", name, got)
		}
	}
}

func TestRateRoundsDown(t *testing.T) {
	in := cashback.Inputs{Stakes: 12_345, RateBP: 1000, PayoutAt: payout18} // net loss 12.345 TND at 10 %
	if got := cashback.Compute(in); got.Amount != money.Millimes(1_234) || got.Status != cashback.StatusPaid {
		t.Fatalf("%+v; want paid 1.234 TND", got)
	}
}

// TestNothingOwedNoRow: a day whose cashback rounds to 0 (a tiny loss, or the rate set to 0) writes no row, not even
// a "Not paid" one: the withdrawal cost the player nothing.
func TestNothingOwedNoRow(t *testing.T) {
	for name, in := range map[string]cashback.Inputs{
		"rounds to 0":      {Stakes: 9, RateBP: 1000, PayoutAt: payout18},
		"rate 0":           {Stakes: 50_000, RateBP: 0, PayoutAt: payout18},
		"rate 0, withdrew": {Stakes: 50_000, RateBP: 0, PayoutAt: payout18, Withdrawals: []time.Time{payout18}},
	} {
		if got := cashback.Compute(in); got.Status != cashback.StatusNone || got.Amount != 0 {
			t.Errorf("%s: %+v; want none", name, got)
		}
	}
}
