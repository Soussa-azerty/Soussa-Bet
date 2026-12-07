//go:build integration

package realtime_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/realtime"
)

// listening waits for the relay's LISTEN connection, and returns its backend's pid.
func listening(t *testing.T, super *pgxpool.Pool) int32 {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var pid int32
		err := super.QueryRow(context.Background(), `SELECT pid FROM pg_stat_activity WHERE query LIKE '%LISTEN realtime%' AND pid <> pg_backend_pid()`).Scan(&pid)
		if err == nil {
			return pid
		}
		if time.Now().After(deadline) {
			t.Fatalf("the relay never listened: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestRelayDeliversCommittedEvents(t *testing.T) {
	super := dbtest.New(t)
	pool := dbtest.AsApp(t, super)
	hub := &realtime.Hub{}
	sub := hub.Subscribe([]string{realtime.BetsTopic(7)})
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		_ = (&realtime.Relay{Pool: pool, Hub: hub, Retry: 50 * time.Millisecond}).Run(ctx)
	}()
	t.Cleanup(func() { cancel(); <-stopped })
	pid := listening(t, super)

	send := func(commit bool, ref string, topic string) {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err = realtime.Notify(ctx, tx, topic, realtime.Event{Name: "bet", Data: map[string]string{"ref": ref, "status": "open"}}); err != nil {
			t.Fatal(err)
		}
		if commit {
			err = tx.Commit(ctx)
		} else {
			err = tx.Rollback(ctx)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	receive := func(what, want string) {
		t.Helper()
		select {
		case got := <-sub.C:
			if string(got) != want {
				t.Errorf("%s: %q, want %q", what, got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: nothing reached the hub", what)
		}
	}
	send(false, "BT-0", realtime.BetsTopic(7)) // rolled back: never sent (it would arrive first)
	send(true, "BT-9", realtime.BetsTopic(8))  // another player's
	send(true, "BT-1", realtime.BetsTopic(7))
	receive("a committed event", "event: bet\ndata: {\"ref\":\"BT-1\",\"status\":\"open\"}\n\n")

	// The relay loses its connection: it listens again, and what's sent after reaches the hub.
	if _, err := super.Exec(ctx, `SELECT pg_terminate_backend($1)`, pid); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for listening(t, super) == pid {
		if time.Now().After(deadline) {
			t.Fatal("the relay never listened again")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := db.WithTx(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		return realtime.Notify(ctx, tx, realtime.BetsTopic(7), realtime.Event{Name: "bet", Data: map[string]string{"ref": "BT-2", "status": "open"}})
	}); err != nil {
		t.Fatal(err)
	}
	receive("after a reconnect", "event: bet\ndata: {\"ref\":\"BT-2\",\"status\":\"open\"}\n\n")
}
