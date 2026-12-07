// Package reports keeps report_daily (per player and Tunis business day) and serves the back-office reports from
// it: the overview, transfers, gaming and counter reports (spec §4, §8.3).
package reports

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/tunis"
)

// catchUpDays bounds how far back a run reaches after the worker was down.
const catchUpDays = 31

// AggregateHour brings report_daily up to the Tunis business day of hour: it recomputes every day from the last
// one aggregated (at most catchUpDays back, and always yesterday, for entries posted around midnight) through
// that day, in one pass over the ledger. Idempotent; the worker runs it hourly under its leader lock.
func AggregateHour(ctx context.Context, pool *pgxpool.Pool, hour time.Time) error {
	q := New(pool)
	last, err := q.LastAggregated(ctx)
	if err != nil {
		return err
	}
	today := tunis.DayOf(hour)
	todayStart, end := tunis.Bounds(today)
	start := todayStart.Add(-24 * time.Hour) // yesterday 00:00 in Tunis (no DST in Tunisia)
	if lastStart, _ := tunis.Bounds(tunis.Day{Year: last.Year(), Month: last.Month(), Day: last.Day()}); lastStart.Before(start) {
		start = lastStart
		if limit := todayStart.Add(-catchUpDays * 24 * time.Hour); start.Before(limit) {
			start = limit
		}
	}
	if err = q.Aggregate(ctx, AggregateParams{StartAt: start, EndAt: end}); err != nil {
		return err
	}
	// The split by product and game (casino extras, piece 6), over the same days; while it has no row yet, from the
	// ledger's first day. shortcut: that first fill is one statement over the whole ledger; batch it by month if a big
	// ledger makes it too slow for the worker's hour.
	empty, err := q.GamesEmpty(ctx)
	if err != nil {
		return err
	}
	if empty != nil && *empty {
		start = time.Unix(0, 0)
	}
	return q.AggregateGames(ctx, AggregateGamesParams{StartAt: start, EndAt: end})
}
