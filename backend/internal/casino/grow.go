package casino

import (
	"context"
	"time"

	"soussabet/backend/internal/money"
)

// Grown is a jackpot tier's amount (player site refresh, piece B; spec 2026-12-05 § B): its starting amount plus its
// share of the stakes, in parts per million, floored.
// shortcut: int64 math overflows past ~9.2×10¹³ TND of stakes in one week at the 10 % maximum; switch to math/big if
// that ever becomes possible.
func Grown(amount money.Millimes, stakes int64, ppm int32) money.Millimes {
	return amount + money.Millimes(stakes*int64(ppm)/1_000_000)
}

// AmountNow is a started, unwon tier's amount at now: grown with its share of the stakes from its week's start to now,
// or to its week's end for a tier left over. The stake path's claim and the banner both read it.
func AmountNow(ctx context.Context, q *Queries, amount int64, ppm int32, start, end, now time.Time) (money.Millimes, error) {
	if ppm == 0 {
		return money.Millimes(amount), nil
	}
	if now.Before(end) {
		end = now
	}
	stakes, err := q.JackpotStakes(ctx, JackpotStakesParams{FromAt: start, ToAt: end})
	if err != nil {
		return 0, err
	}
	return Grown(money.Millimes(amount), stakes, ppm), nil
}
