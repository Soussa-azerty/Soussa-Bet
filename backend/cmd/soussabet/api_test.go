//go:build integration

package main

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/db/dbtest"
)

// The api command serves /readyz against a real database and stops cleanly when its context ends.
func TestServeAPIReadyThenShutsDown(t *testing.T) {
	addr := freeAddr(t)
	env := map[string]string{
		"ENV": "dev", "HTTP_ADDR": addr, "DATABASE_URL": dbtest.NewServer(t),
		"HOST_PLAYER": "localhost", "HOST_OFFICE": "office.localhost", "HOST_HOOKS": "hooks.localhost",
	}
	ctx, stop := context.WithCancel(context.Background())
	var logs bytes.Buffer
	done := make(chan int, 1)
	go func() { done <- serveAPI(ctx, func(k string) string { return env[k] }, &logs) }()

	if code := waitStatus(t, "http://"+addr+"/readyz"); code != http.StatusOK {
		t.Fatalf("/readyz = %d, want 200 (logs: %s)", code, logs.String())
	}
	// Sign-in is wired: no cookie → 401 NO_SESSION; in dev the office host lists the fake provider's SMS; the casino
	// lobby checks its filters (before any query: this database has no tables), and the hooks host takes the fake
	// aggregator's wallet calls (POST only, so a GET is 405).
	for _, c := range []struct {
		host, path string
		want       int
	}{{"localhost", "/api/session", http.StatusUnauthorized}, {"localhost", "/api/bets", http.StatusUnauthorized},
		{"office.localhost", "/api/dev/sms", http.StatusOK},
		{"localhost", "/api/games?kind=bingo", http.StatusBadRequest}, {"hooks.localhost", "/hooks/casino/fake/balance", http.StatusMethodNotAllowed}} {
		req, _ := http.NewRequest(http.MethodGet, "http://"+addr+c.path, nil)
		req.Host = c.host
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != c.want {
			t.Errorf("GET %s%s = %d, want %d", c.host, c.path, resp.StatusCode, c.want)
		}
	}
	// The relay listens for the wallet and bet events other instances' transactions send (realtime.Relay).
	conn, err := pgx.Connect(ctx, env["DATABASE_URL"])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		var n int
		if err := conn.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE query LIKE '%LISTEN realtime%' AND pid <> pg_backend_pid()`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d relays listening, want 1", n)
		}
	}
	stop()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("exit code = %d after shutdown, want 0 (logs: %s)", code, logs.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("api didn't stop within 10 s of its context ending")
	}
}

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	return addr
}

func waitStatus(t *testing.T, url string) int {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		resp, err := http.Get(url) //nolint:gosec // test URL
		if err == nil {
			_ = resp.Body.Close()
			return resp.StatusCode
		}
		if time.Now().After(deadline) {
			t.Fatalf("GET %s: %v", url, err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
