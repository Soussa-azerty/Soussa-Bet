package jobs

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
)

func TestDailyNextIsTunisWallClock(t *testing.T) {
	job, err := Daily("reconcile", "00:30", func(context.Context) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ now, want string }{
		{"2026-10-17T22:00:00Z", "2026-10-17T23:30:00Z"}, // 23:00 in Tunis: tonight's 00:30 is 23:30 UTC
		{"2026-10-17T23:40:00Z", "2026-10-18T23:30:00Z"}, // 00:40 in Tunis on the 18th: already past
		{"2026-10-17T23:30:00Z", "2026-10-18T23:30:00Z"}, // exactly on time: it just ran, so tomorrow
	} {
		now, _ := time.Parse(time.RFC3339, c.now)
		if got := job.next(now).Format(time.RFC3339); got != c.want {
			t.Errorf("next after %s = %s, want %s", c.now, got, c.want)
		}
	}
	if _, err := Daily("bad", "24:00", nil); err == nil {
		t.Fatal("24:00 accepted")
	}
}

func TestHourlyNext(t *testing.T) {
	job := Hourly("reports", 5, func(context.Context) error { return nil })
	for _, c := range []struct{ now, want string }{
		{"2026-10-17T22:00:00Z", "2026-10-17T22:05:00Z"},
		{"2026-10-17T22:05:00Z", "2026-10-17T23:05:00Z"}, // exactly on time: it just ran
		{"2026-10-17T23:59:00Z", "2026-10-18T00:05:00Z"},
	} {
		now, _ := time.Parse(time.RFC3339, c.now)
		if got := job.next(now).UTC().Format(time.RFC3339); got != c.want {
			t.Errorf("after %s: next %s, want %s", c.now, got, c.want)
		}
	}
}

// TestEveryNext (plan Task 6.5: the code expiry runs every minute): the next run is the next whole interval.
func TestEveryNext(t *testing.T) {
	job := Every("cashout-expiry", time.Minute, func(context.Context) error { return nil })
	for _, c := range []struct{ now, want string }{
		{"2026-10-17T22:00:30Z", "2026-10-17T22:01:00Z"},
		{"2026-10-17T22:01:00Z", "2026-10-17T22:02:00Z"}, // exactly on time: it just ran
		{"2026-10-17T23:59:59Z", "2026-10-18T00:00:00Z"},
	} {
		now, _ := time.Parse(time.RFC3339, c.now)
		if got := job.next(now).UTC().Format(time.RFC3339); got != c.want {
			t.Errorf("after %s: next %s, want %s", c.now, got, c.want)
		}
	}
}

// A timer can fire a few ms before its time: the run after it is the next slot, never the same one again; a run
// that overruns skips the slots it missed.
func TestNextRunAfterAnEarlyTimer(t *testing.T) {
	job := Every("cashout-expiry", time.Minute, func(context.Context) error { return nil })
	due, _ := time.Parse(time.RFC3339, "2026-10-17T22:01:00Z")
	for _, c := range []struct {
		done time.Duration // when the run ended, from due
		want string
	}{
		{-5 * time.Millisecond, "2026-10-17T22:02:00Z"},
		{200 * time.Millisecond, "2026-10-17T22:02:00Z"},
		{150 * time.Second, "2026-10-17T22:04:00Z"},
	} {
		if got := job.after(due, due.Add(c.done)).UTC().Format(time.RFC3339); got != c.want {
			t.Errorf("done at due%+v: next %s, want %s", c.done, got, c.want)
		}
	}
}

func TestRunRunsDueJobsUntilCancelled(t *testing.T) {
	var runs atomic.Int32
	job := Job{name: "tick", next: func(t time.Time) time.Time { return t.Add(20 * time.Millisecond) },
		fn: func(context.Context) error {
			runs.Add(1)
			return errors.New("a failure is logged and the job runs again")
		}}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if err := Run(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)), job); err != nil {
		t.Fatalf("Run = %v, want nil when its context ends", err)
	}
	if n := runs.Load(); n < 3 {
		t.Fatalf("the job ran %d times in 300 ms, want ≥ 3", n)
	}
}
