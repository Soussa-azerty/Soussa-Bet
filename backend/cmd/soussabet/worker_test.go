//go:build integration

package main

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/tunis"
)

// syncBuffer is a log sink the test can read while the worker writes to it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// seed --demo fills a migrated dev database once; a second run is refused.
func TestSeedDemoCommand(t *testing.T) {
	url := dbtest.NewServer(t)
	if err := db.Migrate(url); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := seedDemo("dev", url, "", &out, &errOut); code != 0 || !strings.Contains(out.String(), "seeded") {
		t.Fatalf("seed: exit %d, out %q, err %q", code, out.String(), errOut.String())
	}
	if code := seedDemo("dev", url, "", &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "already has accounts") {
		t.Fatalf("second seed: exit %d, err %q; want 1, already has accounts", code, errOut.String())
	}
}

// reconcile prints the day's report and exits 0 on clean books, 1 once a balance isn't the sum of its entries.
func TestReconcileCommand(t *testing.T) {
	pool := dbtest.New(t)
	t.Setenv("DATABASE_URL", pool.Config().ConnString())
	day := tunis.DayOf(time.Now()).String()
	var out, errOut bytes.Buffer
	if code := run([]string{"reconcile", day}, &out, &errOut); code != 0 || !strings.Contains(out.String(), `"clean": true`) {
		t.Fatalf("clean books: exit %d, out %q, err %q", code, out.String(), errOut.String())
	}
	tag, err := pool.Exec(context.Background(), `UPDATE wallets SET balance = balance + 1 WHERE kind = 'house'`)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("tamper: %v, %d rows", err, tag.RowsAffected())
	}
	out.Reset()
	if code := run([]string{"reconcile", day}, &out, &errOut); code != 1 || !strings.Contains(out.String(), `"clean": false`) {
		t.Fatalf("tampered books: exit %d, out %q, err %q; want 1", code, out.String(), errOut.String())
	}
}

// The worker command takes the jobs lock on a migrated database and stops cleanly when its context ends.
func TestWorkerLeadsThenStops(t *testing.T) {
	url := dbtest.NewServer(t)
	if err := db.Migrate(url); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{
		"ENV": "dev", "DATABASE_URL": url,
		"HOST_PLAYER": "localhost", "HOST_OFFICE": "office.localhost", "HOST_HOOKS": "hooks.localhost",
	}
	ctx, stop := context.WithCancel(context.Background())
	var logs syncBuffer
	done := make(chan int, 1)
	go func() { done <- runWorker(ctx, func(k string) string { return env[k] }, &logs) }()

	deadline := time.Now().Add(15 * time.Second)
	for !strings.Contains(logs.String(), "worker leading") || !strings.Contains(logs.String(), "sports ingestion leading") {
		if time.Now().After(deadline) {
			t.Fatalf("worker never took the lock (logs: %s)", logs.String())
		}
		time.Sleep(100 * time.Millisecond)
	}
	stop()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("exit code = %d after shutdown, want 0 (logs: %s)", code, logs.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("worker didn't stop within 10 s of its context ending")
	}
}
