// Package contract is the suite every feed.Feed must pass, the fake and each real adapter alike (spec §12): a
// snapshot comes first and after every reconnect, messages are well formed, result versions only go up (a correction
// carries a higher one), a snapshot carries every market's latest result, and Run stops when its context ends.
package contract

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"soussabet/backend/internal/money"
	"soussabet/backend/internal/sports/feed"
)

// Harness is one feed under test, playing a script that covers pre-match and live play, a bet stop, results and at
// least one result correction. Disconnect drops the feed's connection (a real adapter's harness cuts its link to the
// sandbox); the feed must reconnect by itself. Done is closed once the feed has sent its whole script (a real
// adapter's harness closes it after a quiet spell).
type Harness struct {
	Feed       feed.Feed
	Disconnect func()
	Done       <-chan struct{}
}

// wait bounds every read: a feed that sends nothing for this long has failed the case.
const wait = 10 * time.Second

// RunFeedContract runs the suite against feeds from newHarness, a fresh one per case.
func RunFeedContract(t *testing.T, newHarness func(t *testing.T) Harness) {
	t.Run("a snapshot comes first", func(t *testing.T) {
		r := start(t, newHarness(t))
		if m := r.next(t); !isSnapshot(m) {
			t.Fatalf("first message = %T, want a feed.Snapshot", m)
		}
	})
	t.Run("messages are well formed", func(t *testing.T) {
		checkWellFormed(t, start(t, newHarness(t)).script(t))
	})
	t.Run("result versions only go up, and a correction carries a higher one", func(t *testing.T) {
		checkVersions(t, start(t, newHarness(t)).script(t))
	})
	t.Run("a reconnect sends a snapshot with every market's latest result", func(t *testing.T) {
		r := start(t, newHarness(t))
		msgs := r.script(t)
		r.h.Disconnect()
		var snap feed.Snapshot
		for {
			m := r.next(t)
			if s, ok := m.(feed.Snapshot); ok {
				snap = s
				break
			}
			msgs = append(msgs, m) // sent before the reconnect
		}
		have := map[string]int64{}
		for _, res := range snap.Results {
			have[res.MarketID] = res.Version
		}
		for id, res := range latestResults(msgs) {
			if have[id] < res.Version {
				t.Errorf("market %s: the snapshot's result is version %d, want %d (its latest)", id, have[id], res.Version)
			}
		}
	})
	t.Run("Run stops when its context ends", func(t *testing.T) {
		r := start(t, newHarness(t))
		r.next(t)
		r.cancel()
		select {
		case <-r.stopped:
			if !errors.Is(r.err, context.Canceled) {
				t.Errorf("Run = %v, want context.Canceled", r.err)
			}
		case <-time.After(wait):
			t.Fatalf("Run didn't return within %v of its context ending", wait)
		}
		select {
		case _, open := <-r.out:
			if !open {
				t.Error("Run closed out; the caller owns it")
			}
		default:
		}
	})
}

type run struct {
	h       Harness
	out     chan feed.Message
	cancel  context.CancelFunc
	stopped chan struct{} // closed when Run returns; err is what it returned
	err     error
}

// start runs h's feed until the case ends.
func start(t *testing.T, h Harness) *run {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	r := &run{h: h, out: make(chan feed.Message), cancel: cancel, stopped: make(chan struct{})}
	go func() {
		r.err = h.Feed.Run(ctx, r.out)
		close(r.stopped)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-r.stopped:
		case <-time.After(wait):
			t.Errorf("Run didn't return within %v of its context ending", wait)
		}
	})
	return r
}

func (r *run) next(t *testing.T) feed.Message {
	t.Helper()
	select {
	case m := <-r.out:
		return m
	case <-r.stopped:
		t.Fatalf("Run returned %v before its context ended", r.err)
	case <-time.After(wait):
		t.Fatalf("no message within %v", wait)
	}
	return nil
}

// script reads every message until the harness says the script is done.
func (r *run) script(t *testing.T) []feed.Message {
	t.Helper()
	var msgs []feed.Message
	deadline := time.After(time.Minute)
	for {
		select {
		case m := <-r.out:
			msgs = append(msgs, m)
		case <-r.h.Done:
			return msgs
		case <-r.stopped:
			t.Fatalf("Run returned %v before its context ended", r.err)
		case <-deadline:
			t.Fatal("the script didn't end within a minute")
		}
	}
}

func isSnapshot(m feed.Message) bool {
	_, ok := m.(feed.Snapshot)
	return ok
}

// flatten spreads a snapshot into the messages it stands for, fixtures first, so every check reads one stream.
func flatten(msgs []feed.Message) []feed.Message {
	var flat []feed.Message
	for _, m := range msgs {
		s, ok := m.(feed.Snapshot)
		if !ok {
			flat = append(flat, m)
			continue
		}
		for _, f := range s.Fixtures {
			flat = append(flat, f)
		}
		for _, mu := range s.Markets {
			flat = append(flat, mu)
		}
		for _, res := range s.Results {
			flat = append(flat, res)
		}
	}
	return flat
}

func checkWellFormed(t *testing.T, msgs []feed.Message) {
	t.Helper()
	events := map[string]bool{}
	marketEvent := map[string]string{}
	outcomes := map[string][]string{} // market ID → its outcome IDs, sorted
	for _, m := range flatten(msgs) {
		switch m := m.(type) {
		case feed.Fixture:
			if m.EventID == "" || m.Sport == "" || m.CompetitionID == "" || m.Competition == "" || m.Home == "" || m.Away == "" || m.Start.IsZero() {
				t.Errorf("fixture %+v: needs an ID, sport, competition, both sides and a start time", m)
			}
			switch {
			case !slices.Contains([]string{feed.NotStarted, feed.Live, feed.Finished}, m.Status):
				t.Errorf("fixture %s: status %q", m.EventID, m.Status)
			case m.Status == feed.NotStarted && m.Score != nil:
				t.Errorf("fixture %s: a score %v before kick-off", m.EventID, m.Score)
			case m.Status != feed.NotStarted && (len(m.Score) != 2 || m.Score[0] < 0 || m.Score[1] < 0):
				t.Errorf("fixture %s (%s): score %v, want home and away", m.EventID, m.Status, m.Score)
			}
			events[m.EventID] = true
		case feed.MarketUpdate:
			if !events[m.EventID] {
				t.Errorf("market %s: event %q wasn't announced first", m.MarketID, m.EventID)
			}
			if prev, ok := marketEvent[m.MarketID]; ok && prev != m.EventID {
				t.Errorf("market %s moved from event %s to %s", m.MarketID, prev, m.EventID)
			}
			marketEvent[m.MarketID] = m.EventID
			if m.MarketID == "" || m.Type == "" || !slices.Contains([]string{feed.Open, feed.Suspended}, m.Status) || len(m.Prices) < 2 {
				t.Errorf("market %+v: needs an ID, a type, status open or suspended and two prices or more", m)
			}
			ids := make([]string, 0, len(m.Prices))
			for _, p := range m.Prices {
				if _, err := money.RoundDownOdds(p.Decimal); err != nil || p.OutcomeID == "" || p.Name == "" {
					t.Errorf("market %s: price %+v needs an outcome ID, a name and decimal odds from 1.01 to 1000", m.MarketID, p)
				}
				ids = append(ids, p.OutcomeID)
			}
			slices.Sort(ids)
			if len(slices.Compact(slices.Clone(ids))) != len(ids) {
				t.Errorf("market %s: an outcome is priced twice (%v)", m.MarketID, ids)
			}
			if prev, ok := outcomes[m.MarketID]; ok && !slices.Equal(prev, ids) {
				t.Errorf("market %s: outcomes changed from %v to %v", m.MarketID, prev, ids)
			}
			outcomes[m.MarketID] = ids
		case feed.BetStop:
			if !events[m.EventID] {
				t.Errorf("bet stop for event %q, never announced", m.EventID)
			}
		case feed.Result:
			if m.Version < 1 {
				t.Errorf("result for market %s: version %d, want 1 or more", m.MarketID, m.Version)
			}
			ids, ok := outcomes[m.MarketID]
			if !ok {
				t.Errorf("result for market %q, never announced", m.MarketID)
			}
			if got := slices.Sorted(maps.Keys(m.Outcomes)); !slices.Equal(got, ids) {
				t.Errorf("result for market %s settles %v, want every outcome %v", m.MarketID, got, ids)
			}
			for id, o := range m.Outcomes {
				if !slices.Contains([]feed.Outcome{feed.Won, feed.Lost, feed.Void}, o) {
					t.Errorf("result for market %s: outcome %s is %q, want won, lost or void", m.MarketID, id, o)
				}
			}
		case feed.Alive:
		default:
			t.Errorf("unknown message %T", m)
		}
	}
}

func checkVersions(t *testing.T, msgs []feed.Message) {
	t.Helper()
	last := map[string]feed.Result{}
	corrections := 0
	for _, m := range flatten(msgs) {
		r, ok := m.(feed.Result)
		if !ok {
			continue
		}
		if p, seen := last[r.MarketID]; seen {
			same := maps.Equal(r.Outcomes, p.Outcomes)
			switch {
			case r.Version < p.Version:
				t.Errorf("market %s: result version %d after %d", r.MarketID, r.Version, p.Version)
				continue
			case r.Version == p.Version && !same:
				t.Errorf("market %s: version %d sent again with other outcomes (%v, then %v)", r.MarketID, r.Version, p.Outcomes, r.Outcomes)
			case r.Version > p.Version && !same:
				corrections++
			}
		}
		last[r.MarketID] = r
	}
	if corrections == 0 {
		t.Error("no result correction (a result with a higher version and other outcomes); the harness's script must have one")
	}
}

// latestResults is each market's result with the highest version.
func latestResults(msgs []feed.Message) map[string]feed.Result {
	latest := map[string]feed.Result{}
	for _, m := range flatten(msgs) {
		if r, ok := m.(feed.Result); ok && r.Version > latest[r.MarketID].Version {
			latest[r.MarketID] = r
		}
	}
	return latest
}
