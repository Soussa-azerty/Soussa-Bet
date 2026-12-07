package ingest

import (
	"time"

	"soussabet/backend/internal/money"
	"soussabet/backend/internal/sports/feed"
	"soussabet/backend/internal/sports/prices"
)

// book is the feed's state as this ingestion last stored and published it, by the feed's ids. shortcut: markets of
// events that finish stay in it until the leader restarts; prune them if a day's markets outgrow the worker's memory.
type book struct {
	events  map[string]int64   // the feed's event id → events.id
	markets map[string]*market // the feed's market id → the market
	byID    map[int64]*market
	dirty   map[int64]*outcome // prices published but not yet in current_prices
	last    int64              // the last price version given
	pending map[string]waiting // the feed's market id → its latest result, not settled yet (a failure)
}

// waiting is a result settlement failed to apply, and since when it has been waiting.
type waiting struct {
	result feed.Result
	since  time.Time
}

type market struct {
	id, event               int64
	typ, specifiers, status string
	outcomes                map[string]*outcome // the feed's outcome id (unique within its market) → the outcome
}

type outcome struct {
	id      int64
	name    string
	odds    money.OddsCenti // 0: none published by this ingestion yet
	version int64
}

func newBook(last int64) *book {
	return &book{events: map[string]int64{}, markets: map[string]*market{}, byID: map[int64]*market{},
		dirty: map[int64]*outcome{}, last: last, pending: map[string]waiting{}}
}

func (b *book) add(pid string, m *market) {
	b.markets[pid], b.byID[m.id] = m, m
}

// version is the next price version: the clock in microseconds, or one more than the last if the clock hasn't
// moved on. A new leader starts above the stored maximum, and its clock is past every version the old leader
// published but hadn't stored (the lock passes over seconds later, not microseconds), so versions only go up across
// a failover too.
func (b *book) version(now time.Time) int64 {
	b.last = max(b.last+1, now.UnixMicro())
	return b.last
}

// suspended records rows' markets as suspended and returns their changes for the bus.
func (b *book) suspended(rows []SuspendRow) []prices.PriceChange {
	var out []prices.PriceChange
	for _, r := range rows {
		if m := b.byID[r.ID]; m != nil {
			m.status = feed.Suspended
		}
		out = append(out, prices.PriceChange{Event: r.EventID, Market: r.ID, Status: feed.Suspended})
	}
	return out
}
