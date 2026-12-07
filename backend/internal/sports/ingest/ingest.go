// Package ingest runs the sports feed into the database and onto the price bus (spec §5.12, §6.4), on one worker at a
// time (the caller holds the leader lock). Fixtures, markets and outcomes are stored as they arrive; a market's
// status is stored, then published, at once; prices are published at once and stored in current_prices every Flush.
package ingest

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/money"
	"soussabet/backend/internal/sports/feed"
	"soussabet/backend/internal/sports/prices"
	"soussabet/backend/internal/sports/settlement"
)

// Ingest is one leader's ingestion of Feed.
type Ingest struct {
	Pool      *pgxpool.Pool
	Feed      feed.Feed
	Bus       prices.Bus
	Provider  string        // the feed's name in the provider columns
	Flush     time.Duration // how often prices are stored in current_prices: 1 s
	Silence   time.Duration // live markets suspend after this long without a message from the feed: 60 s
	Keepalive time.Duration // how often an empty batch on the bus says ingestion is alive: 15 s
	Log       *slog.Logger
	Now       func() time.Time
	// Settle applies a market's result to its bets; nil is settlement.Apply on Pool.
	Settle func(ctx context.Context, r feed.Result) error
}

// settleAlert: a result waiting this long for settlement is logged at Error, which pages (plan Task 11.6: backlog
// over 5 minutes); its earlier failures are warnings.
const settleAlert = 5 * time.Minute

// Run ingests until ctx ends or a database or bus call fails; the caller then runs it again, and the feed's snapshot
// after the reconnect puts everything right.
func (in *Ingest) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	b, err := in.load(ctx)
	if err != nil {
		return err
	}
	msgs := make(chan feed.Message, 64)
	ended := make(chan error, 1)
	go func() { ended <- in.Feed.Run(ctx, msgs) }()
	flush := time.NewTicker(in.Flush)
	defer flush.Stop()
	keep := time.NewTicker(in.Keepalive)
	defer keep.Stop()
	silent := time.NewTimer(in.Silence)
	defer silent.Stop()
	for {
		var changes []prices.PriceChange
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err = <-ended:
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("ingest: feed: %w", err)
		case m := <-msgs:
			silent.Reset(in.Silence)
			changes, err = in.handle(ctx, b, m)
		case <-flush.C:
			err = in.flush(ctx, b)
		case <-keep.C:
			for _, p := range b.pending {
				in.settle(ctx, b, p.result)
			}
			err = in.Bus.Publish(ctx, nil)
		case <-silent.C:
			// The alert pages on this log line (spec §11.4: feed disconnected > 60 s); markets reopen with the feed's
			// next updates or its snapshot after reconnecting.
			in.Log.Error("sports feed silent; live markets suspended", "silence", in.Silence.String())
			live := true
			changes, err = in.suspend(ctx, b, SuspendParams{Live: &live})
		}
		if err == nil && len(changes) > 0 {
			err = in.Bus.Publish(ctx, changes)
		}
		if err != nil {
			return err
		}
	}
}

// load starts the book from the database: ids and statuses, not prices. The old leader may have published newer
// prices than it stored, so every price in the feed's first snapshot is published again, with a new version.
func (in *Ingest) load(ctx context.Context) (*book, error) {
	q := New(in.Pool)
	last, err := q.LastVersion(ctx)
	if err != nil {
		return nil, fmt.Errorf("ingest: last version: %w", err)
	}
	rows, err := q.LoadBook(ctx, in.Provider)
	if err != nil {
		return nil, fmt.Errorf("ingest: book: %w", err)
	}
	b := newBook(last)
	for _, r := range rows {
		b.events[r.Event] = r.EventID
		m := b.markets[r.Market]
		if m == nil {
			m = &market{id: r.MarketID, event: r.EventID, typ: r.Type, specifiers: r.Specifiers, status: r.Status, outcomes: map[string]*outcome{}}
			b.add(r.Market, m)
		}
		if r.OutcomeID != nil {
			m.outcomes[*r.Outcome] = &outcome{id: *r.OutcomeID, name: *r.Name}
		}
	}
	return b, nil
}

func (in *Ingest) handle(ctx context.Context, b *book, m feed.Message) ([]prices.PriceChange, error) {
	switch m := m.(type) {
	case feed.Fixture:
		return nil, in.fixture(ctx, b, m)
	case feed.MarketUpdate:
		return in.market(ctx, b, m)
	case feed.BetStop:
		event, ok, err := in.event(ctx, b, m.EventID)
		if err != nil || !ok {
			return nil, err
		}
		return in.suspend(ctx, b, SuspendParams{EventID: &event})
	case feed.Snapshot:
		return in.snapshot(ctx, b, m)
	case feed.Result:
		in.settle(ctx, b, m)
	}
	// Alive only keeps the silence away.
	return nil, nil
}

// settle applies r. One that fails waits in the book and is tried again every Keepalive, so a failing settlement
// doesn't stop ingestion (and with it the price bus and all betting); a newer result for the market replaces it.
func (in *Ingest) settle(ctx context.Context, b *book, r feed.Result) {
	w, failed := b.pending[r.MarketID]
	if failed && w.result.Version > r.Version {
		return
	}
	apply := in.Settle
	if apply == nil {
		apply = func(ctx context.Context, r feed.Result) error { return settlement.Apply(ctx, in.Pool, in.Provider, r) }
	}
	err := apply(ctx, r)
	if err == nil {
		delete(b.pending, r.MarketID)
		return
	}
	if ctx.Err() != nil {
		return // stopping; the next leader's snapshot repeats the result
	}
	if !failed {
		w.since = in.Now()
	}
	w.result = r
	b.pending[r.MarketID] = w
	level, waited := slog.LevelWarn, in.Now().Sub(w.since)
	if waited >= settleAlert {
		level = slog.LevelError
	}
	in.Log.Log(ctx, level, "sports settlement failed; retrying", "market", r.MarketID, "version", r.Version,
		"waiting", waited.String(), "error", err.Error())
}

func (in *Ingest) fixture(ctx context.Context, b *book, f feed.Fixture) error {
	if f.Status != feed.NotStarted && f.Status != feed.Live && f.Status != feed.Finished {
		in.Log.Warn("sports feed: fixture with an unknown status", "event", f.EventID, "status", f.Status)
		return nil
	}
	q := New(in.Pool)
	if err := q.AddSport(ctx, f.Sport); err != nil {
		return fmt.Errorf("ingest: sport: %w", err)
	}
	comp, err := q.UpsertCompetition(ctx, UpsertCompetitionParams{Provider: in.Provider, ProviderID: f.CompetitionID,
		Sport: f.Sport, Category: f.Category, Name: f.Competition})
	if err != nil {
		return fmt.Errorf("ingest: competition: %w", err)
	}
	p := UpsertEventParams{Provider: in.Provider, ProviderID: f.EventID, CompetitionID: comp, Home: f.Home, Away: f.Away,
		StartTime: f.Start, Status: f.Status}
	if f.Status != feed.NotStarted { // the schema's rule: a score from kick-off on, none before
		home, away := int32(0), int32(0)
		if len(f.Score) == 2 && f.Score[0] >= 0 && f.Score[1] >= 0 && f.Score[0] <= math.MaxInt32 && f.Score[1] <= math.MaxInt32 {
			home, away = int32(f.Score[0]), int32(f.Score[1]) //nolint:gosec // bounds checked above
		}
		p.ScoreHome, p.ScoreAway = &home, &away
	}
	id, err := q.UpsertEvent(ctx, p)
	if err != nil {
		return fmt.Errorf("ingest: event: %w", err)
	}
	b.events[f.EventID] = id
	return nil
}

// event is the feed's event pid in our ids; ok is false for an event the feed hasn't sent a fixture for.
func (in *Ingest) event(ctx context.Context, b *book, pid string) (id int64, ok bool, err error) {
	if known, ok := b.events[pid]; ok {
		return known, true, nil
	}
	id, err = New(in.Pool).EventByProviderID(ctx, EventByProviderIDParams{Provider: in.Provider, ProviderID: pid})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("ingest: event: %w", err)
	}
	b.events[pid] = id
	return id, true, nil
}

// market stores u and returns what changed for the bus: the market's status, then each price that moved, rounded
// down to hundredths. shortcut: an outcome u leaves out keeps its last price (feeds send every outcome of a market
// in each update); close it if an adapter's feed drops outcomes from open markets.
func (in *Ingest) market(ctx context.Context, b *book, u feed.MarketUpdate) ([]prices.PriceChange, error) {
	event, ok, err := in.event(ctx, b, u.EventID)
	if err != nil {
		return nil, err
	}
	if !ok {
		in.Log.Warn("sports feed: market of an unknown event", "market", u.MarketID, "event", u.EventID)
		return nil, nil
	}
	status := u.Status
	if status != feed.Open {
		status = feed.Suspended // anything but open takes no bets
	}
	q := New(in.Pool)
	m := b.markets[u.MarketID]
	var changes []prices.PriceChange
	if m == nil || m.status != status || m.typ != u.Type || m.specifiers != u.Specifiers {
		row, err := q.UpsertMarket(ctx, UpsertMarketParams{Provider: in.Provider, ProviderID: u.MarketID, EventID: event,
			Type: u.Type, Specifiers: u.Specifiers, Status: status})
		if err != nil {
			return nil, fmt.Errorf("ingest: market: %w", err)
		}
		if m == nil {
			m = &market{id: row.ID, event: row.EventID, outcomes: map[string]*outcome{}}
			b.add(u.MarketID, m)
		}
		if m.status != status { // stored first: an API instance loading the snapshot meanwhile sees it
			changes = append(changes, prices.PriceChange{Event: m.event, Market: m.id, Status: status})
		}
		m.typ, m.specifiers, m.status = u.Type, u.Specifiers, status
	}
	for _, p := range u.Prices {
		odds, err := money.RoundDownOdds(p.Decimal)
		if err != nil {
			in.Log.Warn("sports feed: price refused", "market", u.MarketID, "outcome", p.OutcomeID, "price", p.Decimal)
			continue
		}
		o := m.outcomes[p.OutcomeID]
		if o == nil || o.name != p.Name {
			id, err := q.UpsertOutcome(ctx, UpsertOutcomeParams{MarketID: m.id, ProviderID: p.OutcomeID, Name: p.Name})
			if err != nil {
				return nil, fmt.Errorf("ingest: outcome: %w", err)
			}
			if o == nil {
				o = &outcome{id: id}
				m.outcomes[p.OutcomeID] = o
			}
			o.name = p.Name
		}
		if o.odds != odds {
			o.odds, o.version = odds, b.version(in.Now())
			b.dirty[o.id] = o
			changes = append(changes, prices.PriceChange{Event: m.event, Market: m.id, Outcome: o.id, Odds: odds, Version: o.version})
		}
	}
	return changes, nil
}

// snapshot applies the feed's whole state after a (re)connect. It's authoritative: a market of an unfinished event
// that it doesn't list is suspended. Its results repeat the latest of each market; settlement ignores what it has
// applied (Task 11.6).
func (in *Ingest) snapshot(ctx context.Context, b *book, s feed.Snapshot) ([]prices.PriceChange, error) {
	for _, f := range s.Fixtures {
		if err := in.fixture(ctx, b, f); err != nil {
			return nil, err
		}
	}
	listed := map[string]bool{}
	var changes []prices.PriceChange
	for _, u := range s.Markets {
		listed[u.MarketID] = true
		c, err := in.market(ctx, b, u)
		if err != nil {
			return nil, err
		}
		changes = append(changes, c...)
	}
	for _, r := range s.Results {
		in.settle(ctx, b, r)
	}
	var gone []int64
	for pid, m := range b.markets {
		if !listed[pid] && m.status == feed.Open {
			gone = append(gone, m.id)
		}
	}
	if len(gone) == 0 {
		return changes, nil
	}
	c, err := in.suspend(ctx, b, SuspendParams{Ids: gone})
	return append(changes, c...), err
}

func (in *Ingest) suspend(ctx context.Context, b *book, p SuspendParams) ([]prices.PriceChange, error) {
	p.Provider = in.Provider
	rows, err := New(in.Pool).Suspend(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("ingest: suspend: %w", err)
	}
	return b.suspended(rows), nil
}

// flush stores the prices published since the last flush.
func (in *Ingest) flush(ctx context.Context, b *book) error {
	if len(b.dirty) == 0 {
		return nil
	}
	var p SavePricesParams
	for id, o := range b.dirty {
		p.OutcomeIds, p.Odds, p.Versions = append(p.OutcomeIds, id), append(p.Odds, int32(o.odds)), append(p.Versions, o.version)
	}
	if err := New(in.Pool).SavePrices(ctx, p); err != nil {
		return fmt.Errorf("ingest: prices: %w", err)
	}
	clear(b.dirty)
	return nil
}
