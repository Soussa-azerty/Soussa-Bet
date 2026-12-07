package settlement

import "soussabet/backend/internal/money"

// Leg is a bet's selection as settlement sees it: the odds it was placed at and its outcome's latest result (won,
// lost, void; "" while there is none).
type Leg struct {
	Odds   money.OddsCenti
	Result string
}

// BetOutcome is a bet's state from its legs (spec §5.12): lost as soon as any leg lost; open while any other leg has no
// result; void when every leg is void; otherwise won, at its legs' odds with void legs at 1.00.
func BetOutcome(legs []Leg) (status string, effectiveOdds []money.OddsCenti) {
	open, won := false, false
	odds := make([]money.OddsCenti, len(legs))
	for i, l := range legs {
		odds[i] = l.Odds
		switch l.Result {
		case "lost":
			return "lost", nil
		case "won":
			won = true
		case "void":
			odds[i] = 100
		default:
			open = true
		}
	}
	switch {
	case open:
		return "open", nil
	case !won:
		return "void", nil
	}
	return "won", odds
}

// Due is what a bet of stake should have paid by now: its return when won (rounded down), the stake when void,
// nothing when lost or still open.
func Due(stake money.Millimes, legs []Leg) (status string, due money.Millimes, err error) {
	status, odds := BetOutcome(legs)
	switch status {
	case "won":
		due, err = money.Return(stake, odds)
	case "void":
		due = stake
	}
	return status, due, err
}
