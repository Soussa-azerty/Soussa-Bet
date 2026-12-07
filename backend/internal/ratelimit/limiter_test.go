//go:build integration

package ratelimit

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"soussabet/backend/internal/db/dbtest"
)

var t0 = time.Date(2026, 10, 17, 17, 1, 0, 0, time.UTC) // 1 minute into a 15-minute window

func TestAllowUpToLimit(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	ctx := context.Background()
	for i := 1; i <= 5; i++ {
		if ok, _, err := allow(ctx, pool, "login:m:abc", 5, 15*time.Minute, t0); !ok || err != nil {
			t.Fatalf("attempt %d: ok=%v err=%v; want allowed", i, ok, err)
		}
	}
	ok, retry, err := allow(ctx, pool, "login:m:abc", 5, 15*time.Minute, t0)
	if ok || err != nil || retry != 14*time.Minute {
		t.Fatalf("6th attempt: ok=%v retry=%v err=%v; want refused, retry in 14m (end of the window)", ok, retry, err)
	}
	if ok, _, _ := allow(ctx, pool, "login:m:other", 5, 15*time.Minute, t0); !ok {
		t.Fatal("another key shares the bucket")
	}
}

func TestWindowRollsOver(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	ctx := context.Background()
	for range 6 {
		_, _, _ = allow(ctx, pool, "reset:m:abc", 5, 15*time.Minute, t0)
	}
	if ok, _, err := allow(ctx, pool, "reset:m:abc", 5, 15*time.Minute, t0.Add(13*time.Minute)); ok || err != nil {
		t.Fatalf("same window: ok=%v err=%v; want refused", ok, err)
	}
	if ok, _, err := allow(ctx, pool, "reset:m:abc", 5, 15*time.Minute, t0.Add(14*time.Minute)); !ok || err != nil {
		t.Fatalf("next window: ok=%v err=%v; want allowed", ok, err)
	}
}

func TestConcurrentCallsCountExactly(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	var allowed atomic.Int32
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			ok, _, err := Allow(context.Background(), pool, "login:ip:196.203.1.14", 30, 15*time.Minute)
			if err != nil {
				t.Errorf("Allow: %v", err)
			}
			if ok {
				allowed.Add(1)
			}
		})
	}
	wg.Wait()
	if n := allowed.Load(); n != 30 {
		t.Fatalf("%d of 100 parallel calls allowed, want exactly 30", n)
	}
}

func TestSweepDeletesOldWindows(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	ctx := context.Background()
	_, _, _ = allow(ctx, pool, "otp:m:abc", 5, time.Hour, t0.Add(-72*time.Hour))
	_, _, _ = allow(ctx, pool, "otp:m:abc", 5, time.Hour, t0)
	n, err := Sweep(ctx, pool, t0.Add(-48*time.Hour))
	if err != nil || n != 1 {
		t.Fatalf("Sweep = %d, %v; want the one old window", n, err)
	}
}
