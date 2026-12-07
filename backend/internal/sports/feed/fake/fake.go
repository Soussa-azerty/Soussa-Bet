// Package fake is the odds feed used until O3 picks a real one (dev and tests): it replays a script of matches
// (Matches is the default one, the frontend's sample matches) and keeps the state the script has built, so every
// (re)connect's Snapshot is the truth. A step can drop the connection and miss messages, as a real feed does; tests
// also drop it at will (Disconnect). After the script it sends nothing (feed silence) until a drop or ctx ends.
package fake

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"time"

	"soussabet/backend/internal/sports/feed"
)

// Step is one moment of a script: Msgs are sent in order. Disconnect then drops the connection: Missed changes the
// matches while the feed is away (none of it is sent), and the feed reconnects with a Snapshot.
type Step struct {
	Msgs       []feed.Message
	Disconnect bool
	Missed     []feed.Message
}

// Feed plays Script once, Tick apart (0 in tests); one Run at a time. A later Run carries on where the last stopped.
type Feed struct {
	Script []Step
	Tick   time.Duration

	pos        int
	fixtures   map[string]feed.Fixture
	markets    map[string]feed.MarketUpdate
	results    map[string]feed.Result
	drop, done chan struct{}
	finished   bool
}

// New is a feed that will play script.
func New(script []Step) *Feed {
	return &Feed{Script: script, fixtures: map[string]feed.Fixture{}, markets: map[string]feed.MarketUpdate{},
		results: map[string]feed.Result{}, drop: make(chan struct{}, 1), done: make(chan struct{})}
}

// Disconnect drops the connection: the feed reconnects and sends a Snapshot (between steps, or at once when the
// script is over).
func (f *Feed) Disconnect() {
	select {
	case f.drop <- struct{}{}:
	default:
	}
}

// Done is closed once the whole script has been sent.
func (f *Feed) Done() <-chan struct{} { return f.done }

// Run connects, sends a Snapshot, then plays the rest of the script.
func (f *Feed) Run(ctx context.Context, out chan<- feed.Message) error {
	send := func(m feed.Message) error {
		select {
		case out <- m:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if err := send(f.snapshot()); err != nil {
		return err
	}
	for ; f.pos < len(f.Script); f.pos++ {
		select {
		case <-f.drop:
			if err := send(f.snapshot()); err != nil {
				return err
			}
		case <-time.After(f.Tick):
		case <-ctx.Done():
			return ctx.Err()
		}
		s := f.Script[f.pos]
		for _, m := range s.Msgs {
			f.apply(m)
			if err := send(m); err != nil {
				return err
			}
		}
		if s.Disconnect {
			for _, m := range s.Missed {
				f.apply(m)
			}
			if err := send(f.snapshot()); err != nil {
				return err
			}
		}
	}
	if !f.finished {
		f.finished = true
		close(f.done)
	}
	for {
		select {
		case <-f.drop:
			if err := send(f.snapshot()); err != nil {
				return err
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// apply is what m changes in the matches.
func (f *Feed) apply(m feed.Message) {
	switch m := m.(type) {
	case feed.Fixture:
		f.fixtures[m.EventID] = m
	case feed.MarketUpdate:
		f.markets[m.MarketID] = m
	case feed.BetStop:
		for id, mu := range f.markets {
			if mu.EventID == m.EventID {
				mu.Status = feed.Suspended
				f.markets[id] = mu
			}
		}
	case feed.Result:
		f.results[m.MarketID] = m
	}
}

// snapshot is the matches as they stand, in ID order.
func (f *Feed) snapshot() feed.Snapshot {
	return feed.Snapshot{
		Fixtures: sorted(f.fixtures, func(a, b feed.Fixture) int { return cmp.Compare(a.EventID, b.EventID) }),
		Markets:  sorted(f.markets, func(a, b feed.MarketUpdate) int { return cmp.Compare(a.MarketID, b.MarketID) }),
		Results:  sorted(f.results, func(a, b feed.Result) int { return cmp.Compare(a.MarketID, b.MarketID) }),
	}
}

// sorted is m's values in order, or nil when there are none (an empty snapshot is feed.Snapshot{}).
func sorted[V any](m map[string]V, order func(a, b V) int) []V {
	if len(m) == 0 {
		return nil
	}
	return slices.SortedFunc(maps.Values(m), order)
}
