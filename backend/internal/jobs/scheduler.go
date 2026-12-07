package jobs

import (
	"context"
	"log/slog"
	"time"

	"soussabet/backend/internal/tunis"
)

// Job is one scheduled job.
type Job struct {
	name string
	next func(after time.Time) time.Time
	fn   func(context.Context) error
}

// Daily is a job that runs fn every day at the Tunis wall-clock time at ("00:30").
func Daily(name, at string, fn func(context.Context) error) (Job, error) {
	if _, err := tunis.At(tunis.Day{Year: 2000, Month: time.January, Day: 1}, at); err != nil {
		return Job{}, err
	}
	next := func(after time.Time) time.Time {
		d := tunis.DayOf(after)
		t, _ := tunis.At(d, at)
		if !t.After(after) {
			_, tomorrow := tunis.Bounds(d)
			t, _ = tunis.At(tunis.DayOf(tomorrow), at)
		}
		return t
	}
	return Job{name: name, next: next, fn: fn}, nil
}

// Hourly is a job that runs fn every hour at minute past the hour.
func Hourly(name string, minute int, fn func(context.Context) error) Job {
	next := func(after time.Time) time.Time {
		t := after.Truncate(time.Hour).Add(time.Duration(minute) * time.Minute)
		if !t.After(after) {
			t = t.Add(time.Hour)
		}
		return t
	}
	return Job{name: name, next: next, fn: fn}
}

// after is when the job runs next, after its run due at due ended at now: never due again (a timer can fire a few
// ms early, so now can be before due), and past any slot a long run missed.
func (j Job) after(due, now time.Time) time.Time {
	if now.Before(due) {
		now = due
	}
	return j.next(now)
}

// Every is a job that runs fn at each whole interval (every minute on the minute).
func Every(name string, interval time.Duration, fn func(context.Context) error) Job {
	return Job{name: name, next: func(after time.Time) time.Time { return after.Truncate(interval).Add(interval) }, fn: fn}
}

// Run runs each job at its next time until ctx ends, then returns nil. A failed run is logged and the job runs
// again at its next time.
func Run(ctx context.Context, log *slog.Logger, jobs ...Job) error {
	type slot struct {
		job Job
		at  time.Time
	}
	var slots []*slot
	for _, j := range jobs {
		slots = append(slots, &slot{j, j.next(time.Now())})
	}
	for {
		var due *slot
		for _, s := range slots {
			if due == nil || s.at.Before(due.at) {
				due = s
			}
		}
		if due == nil {
			<-ctx.Done()
			return nil
		}
		timer := time.NewTimer(time.Until(due.at))
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
		if err := due.job.fn(ctx); err != nil {
			log.Error("job failed", "job", due.job.name, "error", err.Error())
		} else {
			log.Info("job done", "job", due.job.name)
		}
		due.at = due.job.after(due.at, time.Now())
	}
}
