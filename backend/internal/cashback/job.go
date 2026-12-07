package cashback

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"soussabet/backend/internal/db"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/settings"
	"soussabet/backend/internal/tunis"
)

// Job pays the daily cashback. The worker runs it every minute: each run opens the days whose payout time has
// passed (D+1 at settings.Cashback.PayoutAt, Tunis) and pays every open day, Batch players per transaction. A day
// is paid once per player whatever happens: a rerun, a crash halfway, two workers at once.
type Job struct {
	Pool  *pgxpool.Pool
	Now   func() time.Time
	Batch int32 // players per transaction; 0 is 500
}

// Run opens the due days and pays every open one, oldest first.
func (j *Job) Run(ctx context.Context) error {
	s, err := settings.Get(ctx, j.Pool)
	if err != nil {
		return err
	}
	q := New(j.Pool)
	if err = j.open(ctx, q, s.Cashback); err != nil {
		return err
	}
	days, err := q.RunningDays(ctx)
	if err != nil {
		return fmt.Errorf("cashback: running days: %w", err)
	}
	for _, d := range days {
		if err = j.pay(ctx, dayOf(d)); err != nil {
			return err
		}
	}
	if through, err := q.PaidThrough(ctx); err == nil && through.Unix() > 0 {
		meters().paidThrough.Record(ctx, through.Unix())
	}
	return nil
}

// open opens a run, with today's settings, for each day due since the last run; with no run yet, only for the
// latest due day (not every day since launch). Nothing opens while the rate or the payout time is unset.
func (j *Job) open(ctx context.Context, q *Queries, c settings.Cashback) error {
	if c.RateBP == nil || c.PayoutAt == nil {
		return nil
	}
	now := j.Now()
	latest := before(tunis.DayOf(now))
	if at, err := PayoutAt(latest, *c.PayoutAt); err != nil {
		return err
	} else if at.After(now) {
		latest = before(latest)
	}
	last, err := q.LastRun(ctx)
	if err != nil {
		return fmt.Errorf("cashback: last run: %w", err)
	}
	d := latest
	if last.Year() > 1 {
		d = after(dayOf(last))
	}
	for ; !date(d).After(date(latest)); d = after(d) {
		at, err := PayoutAt(d, *c.PayoutAt)
		if err != nil {
			return err
		}
		// products is NOT NULL: an empty list, never nil.
		products := append([]string{}, c.Products...)
		if err = q.OpenRun(ctx, OpenRunParams{BusinessDate: date(d), RateBp: int32(*c.RateBP), PayoutAt: at, Products: products}); err != nil { //nolint:gosec // 0–10000, checked when saved
			return fmt.Errorf("cashback: open %v: %w", d, err)
		}
	}
	return nil
}

// pay pays day d batch by batch until no player is left, then closes the run. Each batch locks the run row first,
// so a second runner waits and then reads only the players still unpaid.
func (j *Job) pay(ctx context.Context, d tunis.Day) error {
	batch := j.Batch
	if batch == 0 {
		batch = 500
	}
	m := meters()
	var cursor int64
	for {
		var done bool
		var next int64
		var paid, skipped, amount int64
		err := db.WithTx(ctx, j.Pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
			paid, skipped, amount = 0, 0, 0
			q := New(tx)
			run, err := q.LockRun(ctx, date(d))
			if err != nil {
				return fmt.Errorf("cashback: lock %v: %w", d, err)
			}
			if done = run.Status == "done"; done {
				return nil
			}
			terms := Terms{RateBP: int(run.RateBp), PayoutAt: run.PayoutAt, Products: run.Products}
			page, err := Page(ctx, tx, d, terms, cursor, batch)
			if err != nil {
				return err
			}
			for _, p := range page {
				r := Compute(p.Inputs)
				switch r.Status {
				case StatusPaid:
					if err = credit(ctx, tx, q, d, p.ID, r); err != nil {
						return err
					}
					paid, amount = paid+1, amount+int64(r.Amount)
				case StatusSkipped:
					if err = q.AddResult(ctx, AddResultParams{PlayerID: p.ID, BusinessDate: date(d), NetLoss: int64(r.NetLoss),
						Status: StatusSkipped}); err != nil {
						return fmt.Errorf("cashback: skipped result: %w", err)
					}
					skipped++
				}
			}
			if done = len(page) < int(batch); done {
				return q.CloseRun(ctx, date(d))
			}
			next = page[len(page)-1].ID
			return nil
		})
		if err != nil {
			return err
		}
		m.results.Add(ctx, paid, metric.WithAttributes(attribute.String("status", StatusPaid)))
		m.results.Add(ctx, skipped, metric.WithAttributes(attribute.String("status", StatusSkipped)))
		m.amount.Add(ctx, amount)
		if done {
			return nil
		}
		cursor = next
	}
}

// credit pays r to the player from the promotions wallet (debt first, spec §5.12) and records the result.
func credit(ctx context.Context, tx pgx.Tx, q *Queries, d tunis.Day, playerID int64, r Result) error {
	pw, err := ledger.PlayerWalletsOf(ctx, tx, playerID)
	if err != nil {
		return err
	}
	promos, err := q.PromotionsWallet(ctx)
	if err != nil {
		return fmt.Errorf("cashback: promotions wallet: %w", err)
	}
	legs, err := ledger.CreditPlayerLegs(ctx, tx, pw, r.Amount)
	if err != nil {
		return err
	}
	txn, err := ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindCashback, Prefix: ledger.PrefixCB,
		Meta: map[string]any{"businessDate": d.String()}, Legs: append(legs, ledger.Leg{WalletID: promos, Amount: -r.Amount})})
	if err != nil {
		return err
	}
	if err = q.AddResult(ctx, AddResultParams{PlayerID: playerID, BusinessDate: date(d), NetLoss: int64(r.NetLoss),
		Amount: int64(r.Amount), Status: StatusPaid, Ref: &txn.Ref, TxnID: &txn.ID}); err != nil {
		return fmt.Errorf("cashback: paid result: %w", err)
	}
	return nil
}

type instruments struct {
	results, amount metric.Int64Counter
	paidThrough     metric.Int64Gauge
}

// meters are the job's metrics: players paid and skipped, millimes paid, and the payout time of the latest
// finished day (deploy/observability/alerts.yaml pages when it falls 30 minutes behind the next payout).
func meters() instruments {
	m := otel.Meter("soussabet/backend/internal/cashback")
	results, _ := m.Int64Counter("cashback.results", metric.WithUnit("{player}"),
		metric.WithDescription("Players the daily cashback paid or skipped (a withdrawal within 24 h), by status"))
	amount, _ := m.Int64Counter("cashback.paid", metric.WithUnit("{millime}"), metric.WithDescription("Cashback paid, in millimes"))
	through, _ := m.Int64Gauge("cashback.paid_through", metric.WithUnit("s"),
		metric.WithDescription("Payout time of the latest day fully paid, Unix seconds"))
	return instruments{results, amount, through}
}

func dayOf(t time.Time) tunis.Day { return tunis.Day{Year: t.Year(), Month: t.Month(), Day: t.Day()} }

func before(d tunis.Day) tunis.Day {
	start, _ := tunis.Bounds(d)
	return tunis.DayOf(start.Add(-time.Hour))
}

func after(d tunis.Day) tunis.Day {
	_, end := tunis.Bounds(d)
	return tunis.DayOf(end)
}
