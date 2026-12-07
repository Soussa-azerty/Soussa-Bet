// Package cashback pays the daily cashback (spec §5.9): a rate of each player's net loss (stakes − wins) on the
// previous Tunis day, as cash at the payout time, unless the player withdrew in the 24 hours before it.
package cashback

import (
	"time"

	"soussabet/backend/internal/money"
	"soussabet/backend/internal/tunis"
)

// A day's result. None writes no row.
const (
	StatusPaid    = "paid"
	StatusSkipped = "skipped_withdrawal" // "Not paid · withdrawal within 24h", 0.000 TND
	StatusNone    = "none"
)

// Inputs are one player's figures for Tunis day Day.
type Inputs struct {
	Day         tunis.Day
	Stakes      money.Millimes // Σ stakes in [Day 00:00, Day+1 00:00) Tunis, enabled products only
	Wins        money.Millimes // Σ wins in the same window (rollbacks net out)
	Withdrawals []time.Time    // online withdrawal requests, cash-out code requests, counter cash-outs
	RateBP      int
	PayoutAt    time.Time // Day+1 at the payout time, Tunis
}

// Result is what the day pays.
type Result struct {
	NetLoss, Amount money.Millimes
	Status          string
}

// Compute is the day's cashback: ⌊net loss × rate⌋, or a skipped day when the player withdrew in
// (PayoutAt − 24 h, PayoutAt]. A day with no net loss, or whose cashback rounds to 0, has no row.
func Compute(in Inputs) Result {
	netLoss := in.Stakes - in.Wins
	if netLoss <= 0 {
		return Result{Status: StatusNone}
	}
	amount := money.BasisPoints(netLoss, in.RateBP)
	if amount <= 0 {
		return Result{NetLoss: netLoss, Status: StatusNone}
	}
	if withdrew(in) {
		return Result{NetLoss: netLoss, Status: StatusSkipped}
	}
	return Result{NetLoss: netLoss, Amount: amount, Status: StatusPaid}
}

// withdrew says whether the player withdrew in (PayoutAt − 24 h, PayoutAt].
func withdrew(in Inputs) bool {
	from := in.PayoutAt.Add(-24 * time.Hour)
	for _, w := range in.Withdrawals {
		if w.After(from) && !w.After(in.PayoutAt) {
			return true
		}
	}
	return false
}

// PayoutAt is when day d's cashback is paid: d+1 at hhmm ("09:00") in Tunis.
func PayoutAt(d tunis.Day, hhmm string) (time.Time, error) {
	_, end := tunis.Bounds(d)
	return tunis.At(tunis.DayOf(end), hhmm)
}
