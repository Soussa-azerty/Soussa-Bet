package prices

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/money"
	"soussabet/backend/internal/realtime"
)

// Cache is an API instance's copy of the price book (spec §6.4): current_prices, then the bus. Get answers bet
// placement's price check; what changes is also published on the hub's event topics for the browsers.
// shortcut: it keeps every market it has seen until the API restarts; prune finished events' if memory asks for it.
type Cache struct {
	Pool *pgxpool.Pool
	Bus  Bus
	Hub  *realtime.Hub // nil: no browser updates
	// Reload is when the snapshot is loaded once more after each subscription: past ingestion's Flush (1 s), so a
	// price published before the subscription but stored after the first load isn't missed.
	Reload time.Duration
	// Silence: with nothing on the bus for this long (ingestion's keepalive is every 15 s), nothing takes bets.
	Silence time.Duration
	Now     func() time.Time
	Log     *slog.Logger

	mu       sync.RWMutex
	outcomes map[int64]price
	markets  map[int64]state
	heard    time.Time
}

type price struct {
	market  int64
	odds    money.OddsCenti
	version int64
}

type state struct {
	event int64
	open  bool
}

// Get is outcome's price as the bus last said, and whether it takes bets: its market open and the bus alive. An
// outcome the cache doesn't know is 0, 0, false.
func (c *Cache) Get(outcome int64) (odds money.OddsCenti, version int64, open bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	p, ok := c.outcomes[outcome]
	if !ok {
		return 0, 0, false
	}
	return p.odds, p.version, c.markets[p.market].open && c.Now().Sub(c.heard) < c.Silence
}

// Run follows the bus until ctx ends, subscribing again and reloading whenever the subscription is lost.
func (c *Cache) Run(ctx context.Context) error {
	for {
		err := c.follow(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		c.Log.Warn("price cache: following the bus again", "error", err.Error())
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

var errLost = errors.New("prices: the bus subscription ended")

func (c *Cache) follow(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx) // ends the subscription when follow returns
	defer cancel()
	changes, err := c.Bus.Subscribe(ctx) // before the load, so nothing published after it is missed
	if err != nil {
		return err
	}
	if err := c.load(ctx); err != nil {
		return err
	}
	reload := time.After(c.Reload)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case batch, ok := <-changes:
			if !ok {
				return errLost
			}
			c.apply(batch, true)
		case <-reload:
			if err := c.load(ctx); err != nil {
				return err
			}
		}
	}
}

// load applies the snapshot. A market's status in it is never older than what the bus has said (ingestion stores a
// status before publishing it); a price only replaces an older version.
func (c *Cache) load(ctx context.Context) error {
	rows, err := New(c.Pool).Snapshot(ctx)
	if err != nil {
		return err
	}
	var batch []PriceChange
	seen := map[int64]bool{}
	for _, r := range rows {
		if !seen[r.MarketID] {
			seen[r.MarketID] = true
			batch = append(batch, PriceChange{Event: r.EventID, Market: r.MarketID, Status: r.Status})
		}
		if r.OutcomeID != nil && r.Version != nil {
			batch = append(batch, PriceChange{Event: r.EventID, Market: r.MarketID, Outcome: *r.OutcomeID, Odds: money.OddsCenti(*r.OddsCenti), Version: *r.Version})
		}
	}
	c.apply(batch, false)
	return nil
}

// apply takes a batch from the bus or the snapshot, then publishes what changed to the browsers. Only the bus says
// ingestion is alive: the snapshot is the database's, so an instance (re)started while ingestion is dead stays closed.
func (c *Cache) apply(batch []PriceChange, fromBus bool) {
	var changed []PriceChange
	c.mu.Lock()
	if c.outcomes == nil {
		c.outcomes, c.markets = map[int64]price{}, map[int64]state{}
	}
	if fromBus {
		c.heard = c.Now()
	}
	for _, ch := range batch {
		if ch.Outcome == 0 {
			s := state{event: ch.Event, open: ch.Status == "open"}
			if old, ok := c.markets[ch.Market]; !ok || old != s {
				c.markets[ch.Market] = s
				changed = append(changed, ch)
			}
			continue
		}
		if old, ok := c.outcomes[ch.Outcome]; ok && old.version >= ch.Version {
			continue // stale: the cache has this version or a newer one
		}
		c.outcomes[ch.Outcome] = price{market: ch.Market, odds: ch.Odds, version: ch.Version}
		changed = append(changed, ch)
	}
	c.mu.Unlock()
	if c.Hub == nil {
		return
	}
	for _, ch := range changed {
		var e realtime.Event
		if ch.Outcome == 0 {
			e = realtime.Event{Name: "market", Data: marketEvent{Market: ch.Market, Status: ch.Status}}
		} else {
			e = realtime.Event{Name: "price", Data: priceEvent{Market: ch.Market, Outcome: ch.Outcome, Odds: ch.Odds, Version: ch.Version}}
		}
		_ = c.Hub.Publish(realtime.EventTopic(ch.Event), e) // the events are plain structs: encoding can't fail
	}
}

// priceEvent and marketEvent are the SSE events' data (openapi.yaml, GET /stream).
type priceEvent struct {
	Market  int64           `json:"marketId"`
	Outcome int64           `json:"outcomeId"`
	Odds    money.OddsCenti `json:"oddsCenti"`
	Version int64           `json:"version"`
}

type marketEvent struct {
	Market int64  `json:"marketId"`
	Status string `json:"status"`
}
