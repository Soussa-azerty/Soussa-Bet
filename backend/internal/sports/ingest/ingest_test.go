//go:build integration

package ingest_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/sports/feed"
	"soussabet/backend/internal/sports/feed/fake"
	"soussabet/backend/internal/sports/ingest"
	"soussabet/backend/internal/sports/prices"
	"soussabet/backend/internal/sports/settlement"
)

type world struct {
	t          *testing.T
	pool       *pgxpool.Pool // the app role, as ingestion runs
	super      *pgxpool.Pool
	bus        *prices.PG
	mu         sync.Mutex
	changes    []prices.PriceChange
	keepalives int
	log        logBuffer
}

type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}
func (b *logBuffer) String() string { b.mu.Lock(); defer b.mu.Unlock(); return b.buf.String() }

func newWorld(t *testing.T) *world {
	t.Helper()
	super := dbtest.New(t)
	w := &world{t: t, pool: dbtest.AsApp(t, super), super: super}
	w.bus = &prices.PG{Pool: w.pool}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	sub, err := w.bus.Subscribe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for part := range sub {
			w.mu.Lock()
			if len(part) == 0 {
				w.keepalives++
			}
			w.changes = append(w.changes, part...)
			w.mu.Unlock()
		}
	}()
	return w
}

// run starts ingesting f (as the leader would) with the test's short intervals, changed by set; stop ends it.
func (w *world) run(f feed.Feed, set func(*ingest.Ingest)) (stop func()) {
	in := &ingest.Ingest{Pool: w.pool, Feed: f, Bus: w.bus, Provider: "fake", Flush: 20 * time.Millisecond,
		Silence: time.Minute, Keepalive: 50 * time.Millisecond, Log: slog.New(slog.NewTextHandler(&w.log, nil)), Now: time.Now}
	if set != nil {
		set(in)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- in.Run(ctx) }()
	stopped := false
	stop = func() {
		if stopped {
			return
		}
		stopped = true
		cancel()
		if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
			w.t.Errorf("ingest: %v", err)
		}
	}
	w.t.Cleanup(stop)
	return stop
}

func (w *world) waitFor(what string, cond func() bool) {
	w.t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !cond(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			w.t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// price is the stored price of a market's outcome (feed ids); ok is false while there is none.
func (w *world) price(market, outcome string) (odds money.OddsCenti, version int64, ok bool) {
	err := w.super.QueryRow(context.Background(), `SELECT cp.odds_centi, cp.version FROM current_prices cp
		JOIN outcomes o ON o.id = cp.outcome_id JOIN markets m ON m.id = o.market_id
		WHERE m.provider_id = $1 AND o.provider_id = $2`, market, outcome).Scan(&odds, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, false
	}
	if err != nil {
		w.t.Fatal(err)
	}
	return odds, version, true
}

func (w *world) status(market string) string {
	var s string
	if err := w.super.QueryRow(context.Background(), `SELECT status FROM markets WHERE provider_id = $1`, market).Scan(&s); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		w.t.Fatal(err)
	}
	return s
}

func (w *world) id(sql, arg string) int64 {
	w.t.Helper()
	var id int64
	if err := w.super.QueryRow(context.Background(), sql, arg).Scan(&id); err != nil {
		w.t.Fatal(err)
	}
	return id
}

func (w *world) marketID(market string) int64 {
	return w.id(`SELECT id FROM markets WHERE provider_id = $1`, market)
}

func (w *world) outcomeID(market, outcome string) int64 {
	return w.id(`SELECT o.id FROM outcomes o JOIN markets m ON m.id = o.market_id WHERE m.provider_id || '#' || o.provider_id = $1`, market+"#"+outcome)
}

// published is what the bus carried so far that matches keep.
func (w *world) published(keep func(prices.PriceChange) bool) []prices.PriceChange {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []prices.PriceChange
	for _, c := range w.changes {
		if keep(c) {
			out = append(out, c)
		}
	}
	return out
}

func (w *world) suspensionPublished(market int64) bool {
	return len(w.published(func(c prices.PriceChange) bool {
		return c.Market == market && c.Outcome == 0 && c.Status == feed.Suspended
	})) > 0
}

func fixture(id, status string) feed.Fixture {
	f := feed.Fixture{EventID: id, Sport: "football", Category: "Tunisia", CompetitionID: "tn-l1", Competition: "Ligue 1",
		Home: "Espérance de Tunis", Away: "Club Africain", Start: time.Now().Add(time.Hour), Status: status}
	if status != feed.NotStarted {
		f.Start, f.Score = time.Now().Add(-time.Hour), []int{1, 0}
	}
	return f
}

// market is a 1x2 market of event with odds for 1, X and 2.
func market(event, id, status string, odds ...string) feed.MarketUpdate {
	m := feed.MarketUpdate{EventID: event, MarketID: id, Type: "1x2", Status: status}
	for i, d := range odds {
		o := []string{"1", "X", "2"}[i]
		m.Prices = append(m.Prices, feed.Price{OutcomeID: o, Name: o, Decimal: d})
	}
	return m
}

func msgs(m ...feed.Message) fake.Step { return fake.Step{Msgs: m} }

func waitDone(t *testing.T, f *fake.Feed) {
	t.Helper()
	select {
	case <-f.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the fake feed didn't finish its script")
	}
}

// TestOddsRoundedDownAtIngest (plan Task 11.3): the feed's prices keep two decimals, rounded down ("1.459" → 1.45),
// so a bet never pays more than the feed's price; a price the API can't take (below 1.01) isn't stored.
func TestOddsRoundedDownAtIngest(t *testing.T) {
	w := newWorld(t)
	f := fake.New([]fake.Step{msgs(fixture("e1", feed.Live), market("e1", "e1/1x2", feed.Open, "1.459", "3.999", "1.009"))})
	w.run(f, nil)
	w.waitFor("the prices stored", func() bool { _, _, ok := w.price("e1/1x2", "X"); return ok })
	for outcome, want := range map[string]money.OddsCenti{"1": 145, "X": 399} {
		if odds, _, _ := w.price("e1/1x2", outcome); odds != want {
			t.Errorf("outcome %s: odds %d, want %d", outcome, odds, want)
		}
	}
	one := w.outcomeID("e1/1x2", "1")
	if got := w.published(func(c prices.PriceChange) bool { return c.Outcome == one }); len(got) != 1 || got[0].Odds != 145 {
		t.Errorf("bus: %+v, want outcome 1 at 145", got)
	}
	if _, _, ok := w.price("e1/1x2", "2"); ok {
		t.Error("a price of 1.009 was stored")
	}
}

// TestPriceVersionMonotonic (plan Task 11.3): every new price of an outcome gets a higher version, an unchanged
// price none, and a new leader (another worker after a failover) carries on above the old one's versions, even
// those it published but hadn't stored yet.
func TestPriceVersionMonotonic(t *testing.T) {
	w := newWorld(t)
	f := fake.New([]fake.Step{
		msgs(fixture("e1", feed.Live), market("e1", "e1/1x2", feed.Open, "1.50", "3.00", "5.00")),
		msgs(market("e1", "e1/1x2", feed.Open, "1.50", "3.00", "5.00")),
		msgs(market("e1", "e1/1x2", feed.Open, "1.60", "3.00", "5.00")),
		msgs(market("e1", "e1/1x2", feed.Open, "1.50", "3.00", "5.00")),
	})
	// The first leader stores no price before it stops: its versions are only on the bus.
	stop := w.run(f, func(in *ingest.Ingest) { in.Flush = time.Hour })
	waitDone(t, f)
	w.waitFor("outcome 1 stored", func() bool {
		var n int
		_ = w.super.QueryRow(context.Background(), `SELECT count(*) FROM outcomes WHERE provider_id = '1'`).Scan(&n)
		return n == 1
	})
	one := w.outcomeID("e1/1x2", "1")
	ofOne := func(c prices.PriceChange) bool { return c.Outcome == one }
	w.waitFor("three prices of outcome 1", func() bool { return len(w.published(ofOne)) == 3 })
	got := w.published(ofOne)
	for i, want := range []money.OddsCenti{150, 160, 150} {
		if got[i].Odds != want || (i > 0 && got[i].Version <= got[i-1].Version) {
			t.Fatalf("outcome 1's prices %+v: want 1.50, 1.60, 1.50 with rising versions", got)
		}
	}
	last := got[2].Version
	stop()
	if _, _, ok := w.price("e1/1x2", "1"); ok {
		t.Fatal("the first leader stored a price; the test needs it to store none")
	}

	f2 := fake.New([]fake.Step{{Disconnect: true, Missed: []feed.Message{fixture("e1", feed.Live), market("e1", "e1/1x2", feed.Open, "1.70", "3.00", "5.00")}}})
	w.run(f2, nil)
	w.waitFor("the new leader's price", func() bool { odds, _, _ := w.price("e1/1x2", "1"); return odds == 170 })
	got = w.published(ofOne)
	if n := got[len(got)-1]; n.Odds != 170 || n.Version <= last {
		t.Errorf("after the failover: %+v, want 1.70 above version %d", n, last)
	}
	if _, v, _ := w.price("e1/1x2", "1"); v != got[len(got)-1].Version {
		t.Errorf("stored version %d, published %d", v, got[len(got)-1].Version)
	}
}

// TestSuspensionPublishedImmediately (plan Task 11.3): a suspended market (from its update or the event's bet
// stop) is stored and published at once, not with the next price snapshot.
func TestSuspensionPublishedImmediately(t *testing.T) {
	w := newWorld(t)
	f := fake.New([]fake.Step{
		msgs(fixture("e1", feed.Live), fixture("e2", feed.Live),
			market("e1", "e1/1x2", feed.Open, "2.00", "3.00", "4.00"), market("e2", "e2/1x2", feed.Open, "2.00", "3.00", "4.00")),
		msgs(market("e1", "e1/1x2", feed.Suspended, "2.00", "3.00", "4.00")),
		msgs(feed.BetStop{EventID: "e2"}),
	})
	w.run(f, func(in *ingest.Ingest) { in.Flush = time.Hour })
	waitDone(t, f)
	w.waitFor("both markets stored", func() bool { return w.status("e1/1x2") != "" && w.status("e2/1x2") != "" })
	m1, m2 := w.marketID("e1/1x2"), w.marketID("e2/1x2")
	w.waitFor("both suspensions on the bus", func() bool { return w.suspensionPublished(m1) && w.suspensionPublished(m2) })
	if s1, s2 := w.status("e1/1x2"), w.status("e2/1x2"); s1 != feed.Suspended || s2 != feed.Suspended {
		t.Errorf("stored statuses %s, %s, want both suspended", s1, s2)
	}
	if _, _, ok := w.price("e1/1x2", "1"); ok {
		t.Error("a price was stored: the test's snapshot interval is an hour, so the suspension waited for it")
	}
}

// TestReconnectSnapshotReconciles (plan Task 11.3): after a disconnect the feed's snapshot corrects what changed
// meanwhile (a price, a suspension), and a market known from before that the snapshot doesn't list is suspended.
func TestReconnectSnapshotReconciles(t *testing.T) {
	w := newWorld(t)
	f := fake.New([]fake.Step{
		msgs(fixture("e1", feed.Live), market("e1", "e1/a", feed.Open, "2.00", "3.00", "4.00"),
			market("e1", "e1/b", feed.Open, "2.00", "3.00", "4.00"), market("e1", "e1/c", feed.Open, "2.00", "3.00", "4.00")),
		{Disconnect: true, Missed: []feed.Message{market("e1", "e1/a", feed.Open, "2.50", "3.00", "4.00"), market("e1", "e1/b", feed.Suspended, "2.00", "3.00", "4.00")}},
	})
	stop := w.run(f, nil)
	waitDone(t, f)
	w.waitFor("the missed price", func() bool { odds, _, _ := w.price("e1/a", "1"); return odds == 250 })
	w.waitFor("the missed suspension", func() bool { return w.status("e1/b") == feed.Suspended })
	if s := w.status("e1/c"); s != feed.Open {
		t.Errorf("e1/c is %s, want open (the snapshot lists it open)", s)
	}
	stop()

	// The next connection's snapshot no longer lists e1/c.
	f2 := fake.New([]fake.Step{{Disconnect: true, Missed: []feed.Message{fixture("e1", feed.Live),
		market("e1", "e1/a", feed.Open, "2.50", "3.00", "4.00"), market("e1", "e1/b", feed.Suspended, "2.00", "3.00", "4.00")}}})
	w.run(f2, nil)
	waitDone(t, f2)
	c := w.marketID("e1/c")
	w.waitFor("e1/c suspended", func() bool { return w.status("e1/c") == feed.Suspended && w.suspensionPublished(c) })
	w.waitFor("e1/a open again", func() bool { return w.status("e1/a") == feed.Open })
}

// TestFeedSilenceSuspendsLiveMarkets (plan Task 11.3): with no message from the feed for Silence (60 s; its
// keepalives count), every live event's open market is suspended and an error is logged for the alert; a
// pre-match market stays open. Ingestion's own keepalive tells the API instances it's alive.
func TestFeedSilenceSuspendsLiveMarkets(t *testing.T) {
	w := newWorld(t)
	steps := []fake.Step{msgs(fixture("e1", feed.Live), fixture("e2", feed.NotStarted),
		market("e1", "e1/1x2", feed.Open, "2.00", "3.00", "4.00"), market("e2", "e2/1x2", feed.Open, "2.00", "3.00", "4.00"))}
	for range 6 {
		steps = append(steps, msgs(feed.Alive{}))
	}
	f := fake.New(steps)
	f.Tick = 100 * time.Millisecond
	w.run(f, func(in *ingest.Ingest) { in.Silence = 300 * time.Millisecond })
	waitDone(t, f) // 700 ms of keepalives: longer than Silence
	if s := w.status("e1/1x2"); s != feed.Open {
		t.Fatalf("e1/1x2 is %q while the feed sent keepalives, want open", s)
	}
	m1 := w.marketID("e1/1x2")
	w.waitFor("the live market suspended", func() bool { return w.status("e1/1x2") == feed.Suspended && w.suspensionPublished(m1) })
	if s := w.status("e2/1x2"); s != feed.Open {
		t.Errorf("the pre-match market is %s, want open", s)
	}
	if log := w.log.String(); !strings.Contains(log, "level=ERROR") || !strings.Contains(log, "sports feed silent") {
		t.Errorf("no error logged for the alert:\n%s", log)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.keepalives == 0 {
		t.Error("ingestion published no keepalive")
	}
}

// settled is the market's settled_version (0 while none) and how many results were recorded for it.
func (w *world) settled(market string) (version, results int64) {
	if err := w.super.QueryRow(context.Background(), `SELECT coalesce(settled_version, 0),
		(SELECT count(*) FROM settlement_events s WHERE s.market_id = m.id) FROM markets m WHERE provider_id = $1`, market).Scan(&version, &results); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		w.t.Fatal(err)
	}
	return version, results
}

// TestResultsAreSettled (plan Task 11.6): a result from the feed is settled; one that fails is tried again on the next
// keepalive while ingestion carries on (a failing settlement must not stop the price bus, and with it all betting);
// a reconnect's snapshot repeats the latest result (applied once) and carries a correction made while disconnected.
func TestResultsAreSettled(t *testing.T) {
	w := newWorld(t)
	won := func(version int64, outcome string) feed.Result {
		r := feed.Result{MarketID: "e1/1x2", Version: version, Outcomes: map[string]feed.Outcome{"1": feed.Lost, "X": feed.Lost, "2": feed.Lost}}
		r.Outcomes[outcome] = feed.Won
		return r
	}
	f := fake.New([]fake.Step{
		msgs(fixture("e1", feed.Live), market("e1", "e1/1x2", feed.Open, "1.50", "3.00", "5.00"), won(1, "1")),
		msgs(market("e1", "e1/other", feed.Open, "2.00", "3.00", "4.00")),
	})
	failed := false
	stop := w.run(f, func(in *ingest.Ingest) {
		in.Settle = func(ctx context.Context, r feed.Result) error {
			if !failed { // only ingestion's goroutine calls it
				failed = true
				return errors.New("the database went away")
			}
			return settlement.Apply(ctx, w.pool, "fake", r)
		}
	})
	waitDone(t, f)
	w.waitFor("the result settled on a retry", func() bool { v, _ := w.settled("e1/1x2"); return v == 1 })
	if odds, _, ok := w.price("e1/other", "1"); !ok || odds != 200 {
		t.Error("ingestion stopped after a settlement failed")
	}
	if !strings.Contains(w.log.String(), "sports settlement failed") {
		t.Errorf("the failure wasn't logged:\n%s", w.log.String())
	}
	stop()

	// After a reconnect the snapshot repeats v1 (applied already), then the next carries v2 (made while disconnected).
	f2 := fake.New([]fake.Step{
		{Disconnect: true, Missed: []feed.Message{fixture("e1", feed.Live), market("e1", "e1/1x2", feed.Open, "1.50", "3.00", "5.00"), won(1, "1")}},
		{Disconnect: true, Missed: []feed.Message{won(2, "2")}},
	})
	w.run(f2, nil)
	waitDone(t, f2)
	w.waitFor("the correction settled", func() bool { v, _ := w.settled("e1/1x2"); return v == 2 })
	if _, n := w.settled("e1/1x2"); n != 2 {
		t.Errorf("%d results recorded, want versions 1 and 2 once each", n)
	}
	var won1 string
	if err := w.super.QueryRow(context.Background(), `SELECT result FROM outcomes WHERE id = $1`, w.outcomeID("e1/1x2", "2")).Scan(&won1); err != nil || won1 != "won" {
		t.Errorf("outcome 2 is %q (%v), want won after the correction", won1, err)
	}
}
