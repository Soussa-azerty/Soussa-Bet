// Package safer is safer gambling (spec §5.10): a loss limit, a reality check, breaks and self-exclusion, set by
// the player and enforced by the server at bet placement, casino debit, deposit and promotion opt-in. There is no
// deposit limit and no session timer, on purpose.
package safer

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/maxwin"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/tunis"
)

// Action is what Check is asked about.
type Action string

const (
	Bet         Action = "bet"
	CasinoDebit Action = "casino_debit"
	Deposit     Action = "deposit" // online (M9) or cash at the counter
	PromoOptIn  Action = "promo_opt_in"
)

// coolOff: raising, loosening or removing a loss limit waits this long (spec §5.10, Recommended).
const coolOff = 24 * time.Hour

// Check says whether the player may do action for amount now: refused while excluded (SELF_EXCLUDED) or on a
// break (ON_BREAK), with the end date; stakes and casino debits also within the loss limit (LIMIT_REACHED
// LOSS_LIMIT). Callers run it in the transaction that moves the money (9.3, 10.5, 11.5, 12.1, counter top-ups).
func Check(ctx context.Context, q DBTX, playerID int64, action Action, amount money.Millimes) error {
	return CheckAt(ctx, q, playerID, action, amount, time.Now())
}

// CheckAt is Check at the instant now.
func CheckAt(ctx context.Context, q DBTX, playerID int64, action Action, amount money.Millimes, now time.Time) error {
	s, err := load(ctx, q, playerID, now)
	if err != nil {
		return err
	}
	switch {
	case s.ExcludedUntil != nil && now.Before(*s.ExcludedUntil):
		return httpx.Problem{Status: http.StatusForbidden, Code: "SELF_EXCLUDED", Message: "You've excluded yourself until this date.",
			Details: map[string]any{"until": s.ExcludedUntil.UTC()}}
	case s.BreakUntil != nil && now.Before(*s.BreakUntil):
		return httpx.Problem{Status: http.StatusForbidden, Code: "ON_BREAK", Message: "You're taking a break until this date.",
			Details: map[string]any{"until": s.BreakUntil.UTC()}}
	case action != Bet && action != CasinoDebit:
		return nil
	}
	// At the monthly maximum winnings, real-money play pauses until the 1st (spec 2026-12-05 § C).
	if err = maxwin.Paused(ctx, q, playerID, now); err != nil || s.LossLimit == nil {
		return err
	}
	loss, err := lossIn(ctx, q, playerID, *s.LossLimitPeriod, now)
	if err != nil {
		return err
	}
	if loss+int64(amount) > *s.LossLimit {
		return httpx.Problem{Status: http.StatusConflict, Code: "LIMIT_REACHED", Message: "This would go past your loss limit.",
			Details: map[string]any{"limit": "LOSS_LIMIT", "remainingMillimes": max(*s.LossLimit-loss, 0)}}
	}
	return nil
}

// load is the player's settings at now, with a pending change whose time has come already applied (the row is
// brought up to date on the next save). No row: nothing set.
func load(ctx context.Context, q DBTX, playerID int64, now time.Time) (SettingsRow, error) {
	s, err := New(q).Settings(ctx, playerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return SettingsRow{}, nil
	}
	if err != nil {
		return s, err
	}
	if s.PendingFrom != nil && !now.Before(*s.PendingFrom) {
		s.LossLimitPeriod, s.LossLimit = s.PendingPeriod, s.PendingLimit
		s.PendingPeriod, s.PendingLimit, s.PendingFrom = nil, nil, nil
	}
	return s, nil
}

// lossIn is the player's stakes − wins in the period around now.
func lossIn(ctx context.Context, q DBTX, playerID int64, period string, now time.Time) (int64, error) {
	from, to := Period(now, period)
	return New(q).NetLoss(ctx, NetLossParams{AccountID: &playerID, FromAt: from, ToAt: to})
}

// Period is the Tunis calendar day, week (from Monday) or month that holds now, as [start, end).
func Period(now time.Time, period string) (start, end time.Time) {
	d := tunis.DayOf(now)
	switch period {
	case "week":
		d.Day -= (int(tunis.In(now).Weekday()) + 6) % 7
		start, _ = tunis.Bounds(d)
		end, _ = tunis.Bounds(tunis.Day{Year: d.Year, Month: d.Month, Day: d.Day + 7})
		return start, end
	case "month":
		start, _ = tunis.Bounds(tunis.Day{Year: d.Year, Month: d.Month, Day: 1})
		end, _ = tunis.Bounds(tunis.Day{Year: d.Year, Month: d.Month + 1, Day: 1})
		return start, end
	}
	return tunis.Bounds(d)
}

// periodDays orders the periods: the same amount over a longer period is a stricter limit.
var periodDays = map[string]int{"day": 1, "week": 7, "month": 31}
