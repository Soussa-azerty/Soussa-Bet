//go:build integration

package realtime_test

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/config"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/realtime"
)

type world struct {
	t                    *testing.T
	pool                 *pgxpool.Pool
	hub                  *realtime.Hub
	srv                  *httptest.Server
	owner, yassine, nour accounts.Account
}

func newWorld(t *testing.T) *world {
	t.Helper()
	pool := dbtest.AsApp(t, dbtest.New(t))
	w := &world{t: t, pool: pool, hub: &realtime.Hub{}}
	ctx := context.Background()
	err := db.WithTx(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		var err error
		mk := func(dst *accounts.Account, parent accounts.Account, role accounts.Role, name string) {
			if err == nil {
				*dst, err = accounts.Create(ctx, tx, accounts.CreateInput{ParentID: parent.ID, Role: role, DisplayName: name, CreatedBy: parent.ID})
			}
		}
		var sa, admin accounts.Account
		mk(&w.owner, accounts.Account{}, accounts.Owner, "Owner")
		mk(&sa, w.owner, accounts.SuperAdmin, "Tunis North")
		mk(&admin, sa, accounts.Admin, "Ariana Soghra")
		mk(&w.yassine, admin, accounts.Player, "Yassine Mansouri")
		mk(&w.nour, admin, accounts.Player, "Nour Ben Salah")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	// MaxAge also bounds every test: a stream that never shows what a test waits for ends after it.
	(&realtime.Stream{Hub: w.hub, Heartbeat: 50 * time.Millisecond, MaxAge: 5 * time.Second}).Routes(mux)
	api := (&auth.Service{Pool: pool, PlayerHost: "localhost"}).Handler(mux)
	cfg := config.Config{Env: "dev", TrustCloudflare: true}
	cfg.Hosts.Player, cfg.Hosts.Office, cfg.Hosts.Hooks = "localhost", "office.localhost", "hooks.localhost"
	w.srv = httptest.NewServer(httpx.NewServer(cfg, api, api, http.NotFoundHandler()).Handler)
	t.Cleanup(w.srv.Close)
	return w
}

func (w *world) as(a accounts.Account) *authtest.Browser {
	host := "office.localhost"
	if a.Role == accounts.Player {
		host = "localhost"
	}
	return authtest.SignIn(w.t, w.pool, w.srv.URL, host, a.ID, "196.203.1.14")
}

func (w *world) anon() *authtest.Browser {
	return authtest.Anonymous(w.t, w.srv.URL, "localhost", "196.203.1.15")
}

// firstData reads a stream until its first data line and returns it ("" if the stream ended first). opened runs
// once the stream is subscribed (its retry line has arrived).
func firstData(b *authtest.Browser, path string, opened func()) (string, int) {
	var got string
	_, status := b.Stream(http.MethodGet, path, func(sc *bufio.Scanner) int {
		for sc.Scan() {
			line := sc.Text()
			switch {
			case strings.HasPrefix(line, "retry:") && opened != nil:
				opened()
			case strings.HasPrefix(line, "data: "):
				got = line
				return 0
			}
		}
		return 0
	})
	return got, status
}

// TestSSEHeartbeat (plan Task 11.4): an open stream gets a comment line every Heartbeat (20 s in production, under
// the proxy's idle timeout), so neither Cloudflare nor the browser closes a quiet stream.
func TestSSEHeartbeat(t *testing.T) {
	w := newWorld(t)
	start := time.Now()
	beats, status := w.anon().Stream(http.MethodGet, "/api/stream?topics=event:1", func(sc *bufio.Scanner) int {
		n := 0
		for n < 3 && sc.Scan() {
			if sc.Text() == ": heartbeat" {
				n++
			}
		}
		return n
	})
	if status != http.StatusOK || beats != 3 {
		t.Fatalf("GET /api/stream: %d, %d heartbeats, want 200 and 3", status, beats)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("3 heartbeats took %s at a 50 ms heartbeat", took)
	}
}

// TestSSEOutlivesServerTimeouts: the API server's read and write timeouts (15 s and 30 s in production) don't end a
// stream: it lifts them for itself. Here they're 200 and 300 ms, and the stream must keep beating past a second.
func TestSSEOutlivesServerTimeouts(t *testing.T) {
	mux := http.NewServeMux()
	(&realtime.Stream{Hub: &realtime.Hub{}, Heartbeat: 50 * time.Millisecond, MaxAge: 5 * time.Second}).Routes(mux)
	cfg := config.Config{Env: "dev", TrustCloudflare: true}
	cfg.Hosts.Player, cfg.Hosts.Office, cfg.Hosts.Hooks = "localhost", "office.localhost", "hooks.localhost"
	ts := httptest.NewUnstartedServer(httpx.NewServer(cfg, mux, mux, http.NotFoundHandler()).Handler)
	ts.Config.ReadTimeout, ts.Config.WriteTimeout = 200*time.Millisecond, 300*time.Millisecond
	ts.Start()
	defer ts.Close()
	start := time.Now()
	beats, status := authtest.Anonymous(t, ts.URL, "localhost", "196.203.1.15").Stream(http.MethodGet, "/api/stream?topics=event:1", func(sc *bufio.Scanner) int {
		n := 0
		for time.Since(start) < 1200*time.Millisecond && sc.Scan() {
			if sc.Text() == ": heartbeat" {
				n++
			}
		}
		return n
	})
	if status != http.StatusOK || time.Since(start) < 1200*time.Millisecond || beats < 15 {
		t.Errorf("the stream: %d, %d heartbeats in %s, want 200 and beating past 1.2 s", status, beats, time.Since(start))
	}
}

// TestSSEDeliversToTopic: what the hub publishes on an event's topic reaches each stream subscribed to it, as an
// SSE event of its name; other events' topics don't.
func TestSSEDeliversToTopic(t *testing.T) {
	w := newWorld(t)
	var name string
	_, status := w.anon().Stream(http.MethodGet, "/api/stream?topics=event:7,event:9", func(sc *bufio.Scanner) int {
		for sc.Scan() {
			line := sc.Text()
			switch {
			case strings.HasPrefix(line, "retry:"):
				_ = w.hub.Publish(realtime.EventTopic(8), realtime.Event{Name: "price", Data: map[string]int{"n": 8}})
				_ = w.hub.Publish(realtime.EventTopic(9), realtime.Event{Name: "price", Data: map[string]int{"n": 9}})
			case strings.HasPrefix(line, "event: "):
				name = line
			case strings.HasPrefix(line, "data: "):
				if name != "event: price" || line != `data: {"n":9}` {
					t.Errorf("got %q then %q, want event: price and event 9's data", name, line)
				}
				return 0
			}
		}
		t.Error("the stream ended before the event")
		return 0
	})
	if status != http.StatusOK {
		t.Fatalf("GET /api/stream: %d", status)
	}
}

// TestSSETopicsAuthorized (plan Task 11.4): wallet, bets and notifications are only ever the signed-in player's
// own (the topic names no account, so there is no one else's to ask for); signed out they're 401, for staff 403;
// an unknown or malformed topic is 400.
func TestSSETopicsAuthorized(t *testing.T) {
	w := newWorld(t)
	for _, topic := range []string{"wallet", "bets", "notifications"} {
		if r := w.anon().Do(http.MethodGet, "/api/stream?topics=event:1,"+topic, nil, ""); r.Status != http.StatusUnauthorized {
			t.Errorf("%s signed out: %d %s, want 401", topic, r.Status, r.Raw)
		}
		if r := w.as(w.owner).Do(http.MethodGet, "/api/stream?topics="+topic, nil, ""); r.Status != http.StatusForbidden || r.Code() != "FORBIDDEN" {
			t.Errorf("%s as the owner: %d %s, want 403 FORBIDDEN", topic, r.Status, r.Raw)
		}
	}
	nour := strconv.FormatInt(w.nour.ID, 10)
	for _, bad := range []string{"", "topics=", "topics=wallet:" + nour, "topics=event:0", "topics=event:x", "topics=prices", "topics=event:1,,event:2"} {
		if r := w.as(w.yassine).Do(http.MethodGet, "/api/stream?"+bad, nil, ""); r.Status != http.StatusBadRequest || r.Code() != "VALIDATION" {
			t.Errorf("?%s: %d %s, want 400 VALIDATION", bad, r.Status, r.Raw)
		}
	}
	got, status := firstData(w.as(w.yassine), "/api/stream?topics=wallet,bets", func() {
		_ = w.hub.Publish(realtime.WalletTopic(w.nour.ID), realtime.Event{Name: "wallet", Data: map[string]string{"who": "nour"}})
		_ = w.hub.Publish(realtime.BetsTopic(w.nour.ID), realtime.Event{Name: "bet", Data: map[string]string{"who": "nour"}})
		_ = w.hub.Publish(realtime.WalletTopic(w.yassine.ID), realtime.Event{Name: "wallet", Data: map[string]string{"who": "yassine"}})
	})
	if status != http.StatusOK || got != `data: {"who":"yassine"}` {
		t.Errorf("Yassine's stream: %d, first data %q, want only his own wallet", status, got)
	}
}

// TestSSEConnectionCap (plan Task 11.4): a session keeps at most 3 streams open; a 4th is 429 RATE_LIMITED until
// one closes. Another session (another device) has its own 3.
func TestSSEConnectionCap(t *testing.T) {
	w := newWorld(t)
	b := w.as(w.yassine)
	release := make([]chan struct{}, 3)
	closed := make(chan struct{}, 3)
	for i := range release {
		release[i] = make(chan struct{})
		opened := make(chan struct{})
		go func(release chan struct{}) {
			defer func() { closed <- struct{}{} }()
			b.Stream(http.MethodGet, "/api/stream?topics=wallet", func(sc *bufio.Scanner) int {
				for sc.Scan() {
					if strings.HasPrefix(sc.Text(), "retry:") {
						close(opened)
						<-release
						return 0
					}
				}
				return 0
			})
		}(release[i])
		select {
		case <-opened:
		case <-time.After(3 * time.Second):
			t.Fatalf("stream %d didn't open", i+1)
		}
	}
	defer func() {
		for _, r := range release[1:] {
			close(r)
		}
	}()
	if r := b.Do(http.MethodGet, "/api/stream?topics=event:1", nil, ""); r.Status != http.StatusTooManyRequests || r.Code() != "RATE_LIMITED" {
		t.Errorf("a 4th stream: %d %s, want 429 RATE_LIMITED", r.Status, r.Raw)
	}
	publish := func() { _ = w.hub.Publish(realtime.WalletTopic(w.yassine.ID), realtime.Event{Name: "wallet", Data: 1}) }
	if _, status := firstData(w.as(w.yassine), "/api/stream?topics=wallet", publish); status != http.StatusOK {
		t.Errorf("another session's stream: %d, want 200", status)
	}
	close(release[0])
	<-closed
	deadline := time.Now().Add(3 * time.Second)
	for {
		if _, status := firstData(b, "/api/stream?topics=wallet", publish); status == http.StatusOK {
			break
		} else if time.Now().After(deadline) {
			t.Fatalf("after one closed, a new stream is still %d", status)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestHubDropsSlowStream: a stream that can't keep up is ended rather than blocking the publisher (the browser
// reconnects and reloads); Publish never waits on a stream.
func TestHubDropsSlowStream(t *testing.T) {
	h := &realtime.Hub{}
	sub := h.Subscribe([]string{"event:1"})
	done := make(chan struct{})
	go func() {
		for i := 0; i < 10_000; i++ {
			_ = h.Publish("event:1", realtime.Event{Name: "price", Data: i})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Publish blocked on a stream nobody reads")
	}
	n := 0
	for range sub.C { // closed once dropped
		n++
	}
	if n == 0 || n >= 10_000 {
		t.Errorf("the slow stream got %d events before being dropped", n)
	}
	h.Unsubscribe(sub) // after a drop: no panic
}
