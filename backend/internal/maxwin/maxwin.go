// Package maxwin is the monthly maximum winnings (spec 2026-12-05 § C): a player is paid at most Cap of gross winnings
// per Tunis calendar month. Every payout calls Pay in its own transaction after the player's row lock, so two payouts
// at once can't both pass the cap; at the cap real-money play pauses until the 1st (Paused, through safer.CheckAt).
package maxwin

import (
	"context"
	"net/http"
	"time"

	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/tunis"
)

// Cap is the most a player is paid per Tunis calendar month: 100,000 TND.
// shortcut: a constant, not an owner setting; make it one if the owner wants to change it.
const Cap money.Millimes = 100_000_000

// Month is the key of now's Tunis month: its 1st, as a date.
func Month(now time.Time) time.Time {
	d, _ := tunis.MonthOf(now)
	return time.Date(d.Year, d.Month, 1, 0, 0, 0, 0, time.UTC)
}

// Left is what the player can still be paid in now's month.
func Left(ctx context.Context, q DBTX, player int64, now time.Time) (money.Millimes, error) {
	paid, err := New(q).MonthPaid(ctx, MonthPaidParams{PlayerID: player, Month: Month(now)})
	return max(Cap-money.Millimes(paid), 0), err
}

// Pay counts up to amount as paid to the player in now's month and returns what may be paid: amount, or what's left.
// The caller holds the player's row lock and pays what it returns.
func Pay(ctx context.Context, q DBTX, player int64, amount money.Millimes, now time.Time) (money.Millimes, error) {
	left, err := Left(ctx, q, player, now)
	if err != nil {
		return 0, err
	}
	pay := min(amount, left)
	if pay <= 0 {
		return 0, nil
	}
	return pay, New(q).AddPaid(ctx, AddPaidParams{PlayerID: player, Month: Month(now), Amount: int64(pay)})
}

// Unpay lowers the month's count (its key from Month) by a win taken back, never below 0.
func Unpay(ctx context.Context, q DBTX, player int64, month time.Time, amount money.Millimes) error {
	if amount <= 0 {
		return nil
	}
	return New(q).TakePaid(ctx, TakePaidParams{PlayerID: player, Month: month, Amount: int64(amount)})
}

// Paused refuses real-money play once the player's month is at the cap, until the next month's 1st in Tunis.
func Paused(ctx context.Context, q DBTX, player int64, now time.Time) error {
	left, err := Left(ctx, q, player, now)
	if err != nil || left > 0 {
		return err
	}
	_, until := tunis.MonthOf(now)
	return httpx.Problem{Status: http.StatusConflict, Code: "MONTHLY_MAX_REACHED", Message: "You've reached this month's maximum winnings.",
		Details: map[string]any{"until": until}}
}

// Over refuses a bet or a cash-out that could pay more than the player can still be paid this month.
func Over(left money.Millimes) error {
	return httpx.Problem{Status: http.StatusConflict, Code: "MAX_WINNINGS", Message: "This could win more than you can still win this month.",
		Details: map[string]any{"leftMillimes": left}}
}
