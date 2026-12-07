//go:build integration

package prices_test

import (
	"bufio"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/realtime"
	"soussabet/backend/internal/sports/prices"
)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time      { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *clock) Add(d time.Duration) { c.mu.Lock(); defer c.mu.Unlock(); c.now = c.now.Add(d) }

// book is a live event with an open market (outcomes a at 1.50 and b at 2.50, version 10) and a suspended one (c).
type book struct{ event, open, suspended, a, b, c int64 }

func seed(t *testing.T, super *pgxpool.Pool) book {
	t.Helper()
	ctx := context.Background()
	var k book
	id := func(sql string, args ...any) int64 {
		t.Helper()
		var v int64
		if err := super.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	if _, err := super.Exec(ctx, `INSERT INTO sports (key) VALUES ('football')`); err != nil {
		t.Fatal(err)
	}
	comp := id(`INSERT INTO competitions (provider, provider_id, sport, category, name) VALUES ('fake', 'tn-l1', 'football', 'Tunisia', 'Ligue 1') RETURNING id`)
	k.event = id(`INSERT INTO events (provider, provider_id, competition_id, home, away, start_time, status, score_home, score_away)
		VALUES ('fake', 'e1', $1, 'Espérance de Tunis', 'Club Africain', now(), 'live', 0, 0) RETURNING id`, comp)
	market := func(pid, status string) int64 {
		return id(`INSERT INTO markets (provider, provider_id, event_id, type, status) VALUES ('fake', $1, $2, '1x2', $3) RETURNING id`, pid, k.event, status)
	}
	outcome := func(market int64, pid string, odds int) int64 {
		o := id(`INSERT INTO outcomes (market_id, provider_id, name) VALUES ($1, $2, $2) RETURNING id`, market, pid)
		if _, err := super.Exec(ctx, `INSERT INTO current_prices (outcome_id, odds_centi, version) VALUES ($1, $2, 10)`, o, odds); err != nil {
			t.Fatal(err)
		}
		return o
	}
	k.open, k.suspended = market("e1/1x2", "open"), market("e1/total", "suspended")
	k.a, k.b, k.c = outcome(k.open, "a", 150), outcome(k.open, "b", 250), outcome(k.suspended, "c", 300)
	return k
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !cond(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func is(c *prices.Cache, outcome int64, odds money.OddsCenti, version int64, open bool) func() bool {
	return func() bool { o, v, ok := c.Get(outcome); return o == odds && v == version && ok == open }
}

// TestCacheLoadsSnapshotThenFollowsBus (plan Task 11.4): an API instance's cache starts from current_prices, then
// follows the bus: a newer version replaces a price, an older one changes nothing, a suspended market's outcomes take
// no bets; the snapshot is loaded once more after Reload, for a price stored between the first load and the bus. With
// nothing on the bus for Silence (ingestion's keepalive stopped), nothing takes bets.
func TestCacheLoadsSnapshotThenFollowsBus(t *testing.T) {
	super := dbtest.New(t)
	pool := dbtest.AsApp(t, super)
	k := seed(t, super)
	bus := &prices.PG{Pool: pool}
	clk := &clock{now: time.Now()}
	c := &prices.Cache{Pool: pool, Bus: bus, Reload: 2 * time.Second, Silence: 45 * time.Second, Now: clk.Now, Log: slog.Default()}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = c.Run(ctx) }()
	pub := func(changes ...prices.PriceChange) {
		t.Helper()
		if err := bus.Publish(ctx, changes); err != nil {
			t.Fatal(err)
		}
	}

	// The snapshot is the database's, whatever ingestion's state: only the bus says ingestion is alive, so an
	// instance that (re)starts while ingestion is dead takes no bets at the stored prices.
	waitFor(t, "the snapshot", is(c, k.a, 150, 10, false))
	pub() // ingestion's keepalive
	waitFor(t, "open after the first keepalive", is(c, k.a, 150, 10, true))
	if o, v, open := c.Get(k.c); o != 300 || v != 10 || open {
		t.Errorf("the suspended market's outcome: %d v%d open %v, want 300 v10 closed", o, v, open)
	}
	if _, _, open := c.Get(999_999); open {
		t.Error("an unknown outcome is open")
	}
	// Stored after the first load, never on the bus: the reload picks it up.
	if _, err := super.Exec(ctx, `UPDATE current_prices SET odds_centi = 270, version = 20 WHERE outcome_id = $1`, k.b); err != nil {
		t.Fatal(err)
	}
	pub(prices.PriceChange{Event: k.event, Market: k.open, Outcome: k.a, Odds: 160, Version: 11})
	waitFor(t, "a newer price", is(c, k.a, 160, 11, true))
	pub(prices.PriceChange{Event: k.event, Market: k.open, Outcome: k.a, Odds: 140, Version: 5},
		prices.PriceChange{Event: k.event, Market: k.open, Outcome: k.b, Odds: 260, Version: 12})
	waitFor(t, "the batch", func() bool { _, v, _ := c.Get(k.b); return v >= 12 })
	if o, v, _ := c.Get(k.a); o != 160 || v != 11 {
		t.Errorf("an older version replaced the price: %d v%d, want 160 v11", o, v)
	}
	waitFor(t, "the reload's price", is(c, k.b, 270, 20, true))

	pub(prices.PriceChange{Event: k.event, Market: k.open, Status: "suspended"})
	waitFor(t, "the suspension", is(c, k.a, 160, 11, false))
	pub(prices.PriceChange{Event: k.event, Market: k.open, Status: "open"})
	waitFor(t, "the reopening", is(c, k.a, 160, 11, true))

	clk.Add(46 * time.Second)
	if _, _, open := c.Get(k.a); open {
		t.Error("open with nothing on the bus for 46 s")
	}
	pub() // ingestion's keepalive
	waitFor(t, "open again after a keepalive", is(c, k.a, 160, 11, true))
}

// TestSSEDeliversPriceUpdate (plan Task 11.4): a price on the bus reaches a browser following its event in well under
// 500 ms (locally), as an SSE "price" event; a market's status as a "market" event.
func TestSSEDeliversPriceUpdate(t *testing.T) {
	super := dbtest.New(t)
	pool := dbtest.AsApp(t, super)
	k := seed(t, super)
	bus := &prices.PG{Pool: pool}
	hub := &realtime.Hub{}
	c := &prices.Cache{Pool: pool, Bus: bus, Hub: hub, Reload: time.Minute, Silence: time.Minute, Now: time.Now, Log: slog.Default()}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = c.Run(ctx) }()
	waitFor(t, "the snapshot", is(c, k.a, 150, 10, false)) // closed until the bus speaks

	mux := http.NewServeMux()
	(&realtime.Stream{Hub: hub, Heartbeat: time.Minute, MaxAge: 10 * time.Second}).Routes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/stream?topics=event:"+strconv.FormatInt(k.event, 10), nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	sc := bufio.NewScanner(resp.Body)
	var sent time.Time
	var events []string
	for sc.Scan() && len(events) < 4 {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "retry:"):
			sent = time.Now()
			if err := bus.Publish(ctx, []prices.PriceChange{{Event: k.event, Market: k.open, Outcome: k.a, Odds: 175, Version: 11},
				{Event: k.event, Market: k.suspended, Status: "open"}}); err != nil {
				t.Fatal(err)
			}
		case strings.HasPrefix(line, "event: "), strings.HasPrefix(line, "data: "):
			events = append(events, line)
		}
	}
	if took := time.Since(sent); took > 500*time.Millisecond {
		t.Errorf("the updates took %s", took)
	}
	want := []string{"event: price", `data: {"marketId":` + strconv.FormatInt(k.open, 10) + `,"outcomeId":` + strconv.FormatInt(k.a, 10) + `,"oddsCenti":175,"version":11}`,
		"event: market", `data: {"marketId":` + strconv.FormatInt(k.suspended, 10) + `,"status":"open"}`}
	if strings.Join(events, "\n") != strings.Join(want, "\n") {
		t.Errorf("stream:\n%s\nwant:\n%s", strings.Join(events, "\n"), strings.Join(want, "\n"))
	}
}
