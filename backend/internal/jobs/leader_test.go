//go:build integration

package jobs_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/jobs"
)

// TestSilentLeaderIsReplaced: a leader whose VM drops off the network stops talking to the database without its
// session ending; the server ends the idle lock session, so a standby takes over (Task 13.4 Step 3: within 30 s).
func TestSilentLeaderIsReplaced(t *testing.T) {
	defer jobs.SetLockTimings(time.Hour, time.Second)() // the leader never pings: as silent as a cut-off VM
	pool := dbtest.AsApp(t, dbtest.New(t))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan int, 2)
	for i := range 2 {
		go func() {
			_ = jobs.Leader(ctx, pool, 4343, func(ctx context.Context) error {
				started <- i
				<-ctx.Done()
				return nil
			})
		}()
	}
	select {
	case <-started:
	case <-time.After(20 * time.Second):
		t.Fatal("no leader")
	}
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("the standby didn't take over from a silent leader within 10 s")
	}
}

// TestLeaderRunsOnce: two workers share one lock and only one runs; when the leader's lock session dies (a crashed
// VM), it stops and the other takes over.
func TestLeaderRunsOnce(t *testing.T) {
	super := dbtest.New(t)
	pool := dbtest.AsApp(t, super)
	const key = 4242
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	started, stopped := make(chan int, 2), make(chan int, 2)
	results := make(chan error, 2)
	for i := range 2 {
		go func() {
			results <- jobs.Leader(ctx, pool, key, func(ctx context.Context) error {
				started <- i
				<-ctx.Done()
				stopped <- i
				return nil
			})
		}()
	}
	wait := func(ch chan int, what string) int {
		t.Helper()
		select {
		case i := <-ch:
			return i
		case <-time.After(20 * time.Second):
			t.Fatalf("timed out waiting for %s", what)
			return -1
		}
	}
	first := wait(started, "a leader")
	select {
	case <-started:
		t.Fatal("both workers run at once")
	case <-time.After(time.Second):
	}

	if _, err := super.Exec(context.Background(), `SELECT pg_terminate_backend(pid) FROM pg_locks
		WHERE locktype = 'advisory' AND objid::bigint = $1 AND granted`, key); err != nil {
		t.Fatal(err)
	}
	if s := wait(stopped, "the first leader to stop"); s != first {
		t.Fatalf("worker %d stopped, want the leader %d", s, first)
	}
	if err := <-results; !errors.Is(err, jobs.ErrLostLock) {
		t.Fatalf("the killed leader returned %v, want ErrLostLock", err)
	}
	if second := wait(started, "the other worker to take over"); second == first {
		t.Fatalf("worker %d led twice", second)
	}
	cancel()
	if err := <-results; err != nil {
		t.Fatalf("the second leader returned %v on shutdown, want nil", err)
	}
}
