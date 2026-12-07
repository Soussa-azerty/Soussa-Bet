package cashback

import (
	"context"
	"fmt"
	"time"

	"soussabet/backend/internal/money"
	"soussabet/backend/internal/tunis"
)

// Terms are what a day is paid with: the rate, the payout instant (the 24-hour withdrawal window ends there) and the
// products whose stakes and wins count. A day's run keeps the terms it opened with.
type Terms struct {
	RateBP   int
	PayoutAt time.Time
	Products []string
}

// Player is one player's inputs for a day.
type Player struct {
	ID     int64
	Inputs Inputs
}

// Page reads the inputs for day d of up to lim players after player ID after, in ID order, leaving out those
// who already have a result for d.
func Page(ctx context.Context, q DBTX, d tunis.Day, t Terms, after int64, lim int32) ([]Player, error) {
	from, to := tunis.Bounds(d)
	rows, err := New(q).DayTotals(ctx, DayTotalsParams{AfterID: after, BusinessDate: date(d), Lim: lim, FromAt: from, ToAt: to,
		Products: t.Products, Since: t.PayoutAt.Add(-24 * time.Hour), PayoutAt: t.PayoutAt})
	if err != nil {
		return nil, fmt.Errorf("cashback: day totals: %w", err)
	}
	page := make([]Player, len(rows))
	for i, r := range rows {
		page[i] = Player{ID: r.PlayerID, Inputs: Inputs{Day: d, Stakes: money.Millimes(r.Stakes), Wins: money.Millimes(r.Wins),
			Withdrawals: r.Withdrawals, RateBP: t.RateBP, PayoutAt: t.PayoutAt}}
	}
	return page, nil
}

// date is d as a SQL date (midnight UTC: pgx sends a date's calendar fields).
func date(d tunis.Day) time.Time { return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC) }
