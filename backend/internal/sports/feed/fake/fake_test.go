package fake_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"soussabet/backend/internal/sports/feed"
	"soussabet/backend/internal/sports/feed/fake"
)

var kickOff = time.Date(2026, 11, 24, 19, 0, 0, 0, time.UTC)

// play runs f until its script is done and returns every message it sent.
func play(t *testing.T, f *fake.Feed) []feed.Message {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	out, errc := make(chan feed.Message), make(chan error, 1)
	go func() { errc <- f.Run(ctx, out) }()
	t.Cleanup(func() {
		cancel()
		if err := <-errc; !errors.Is(err, context.Canceled) {
			t.Errorf("Run = %v, want context.Canceled", err)
		}
	})
	var msgs []feed.Message
	for {
		select {
		case m := <-out:
			msgs = append(msgs, m)
		case <-f.Done():
			return msgs
		case <-time.After(5 * time.Second):
			t.Fatalf("the script didn't end; got %d messages", len(msgs))
		}
	}
}

func TestMissedMessagesShowInTheReconnectSnapshot(t *testing.T) {
	fixture := feed.Fixture{EventID: "e1", Sport: "football", Category: "Tunisia", CompetitionID: "tn-1", Competition: "Ligue 1",
		Home: "Espérance de Tunis", Away: "Club Africain", Start: kickOff, Status: feed.NotStarted}
	before := feed.MarketUpdate{EventID: "e1", MarketID: "m1", Type: "1x2", Status: feed.Open,
		Prices: []feed.Price{{OutcomeID: "h", Name: "1", Decimal: "1.45"}, {OutcomeID: "a", Name: "2", Decimal: "7.25"}}}
	moved := before
	moved.Prices = []feed.Price{{OutcomeID: "h", Name: "1", Decimal: "1.38"}, {OutcomeID: "a", Name: "2", Decimal: "8.5"}}
	result := feed.Result{MarketID: "m1", Outcomes: map[string]feed.Outcome{"h": feed.Won, "a": feed.Lost}, Version: 1}
	f := fake.New([]fake.Step{
		{Msgs: []feed.Message{fixture, before}},
		{Disconnect: true, Missed: []feed.Message{moved, feed.BetStop{EventID: "e1"}, result}},
	})
	suspended := moved
	suspended.Status = feed.Suspended
	want := []feed.Message{
		feed.Snapshot{},
		fixture, before,
		feed.Snapshot{Fixtures: []feed.Fixture{fixture}, Markets: []feed.MarketUpdate{suspended}, Results: []feed.Result{result}},
	}
	if got := play(t, f); !reflect.DeepEqual(got, want) {
		t.Errorf("sent\n%+v\nwant\n%+v", got, want)
	}
}

func TestDisconnectAfterTheScriptSendsASnapshot(t *testing.T) {
	fixture := feed.Fixture{EventID: "e1", Sport: "tennis", CompetitionID: "atp-sh", Competition: "ATP Shanghai",
		Home: "J. Sinner", Away: "C. Alcaraz", Start: kickOff, Status: feed.Live, Score: []int{0, 0}}
	f := fake.New([]fake.Step{{Msgs: []feed.Message{fixture}}})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := make(chan feed.Message)
	go func() { _ = f.Run(ctx, out) }()
	<-out // the first snapshot
	<-out // the fixture
	<-f.Done()
	f.Disconnect()
	select {
	case m := <-out:
		if want := (feed.Snapshot{Fixtures: []feed.Fixture{fixture}}); !reflect.DeepEqual(m, want) {
			t.Errorf("after a disconnect: %+v, want %+v", m, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no snapshot after the disconnect")
	}
}

// TestMatchesCoverTheScript: the default script has what the plan asks of the fake (Task 11.1): pre-match only,
// kick-off, goals behind a bet stop, a suspension, results, a correction after them, a disconnect that misses
// messages, and a market with two outcomes as well as three.
func TestMatchesCoverTheScript(t *testing.T) {
	steps := fake.Matches(kickOff)
	status := map[string][]string{}
	var betStop, missed, twoWay, threeWay, suspended bool
	results := map[string][]int64{}
	see := func(m feed.Message) {
		switch m := m.(type) {
		case feed.Fixture:
			status[m.EventID] = append(status[m.EventID], m.Status)
		case feed.BetStop:
			betStop = true
		case feed.MarketUpdate:
			twoWay = twoWay || len(m.Prices) == 2
			threeWay = threeWay || len(m.Prices) == 3
			suspended = suspended || m.Status == feed.Suspended
		case feed.Result:
			results[m.MarketID] = append(results[m.MarketID], m.Version)
		}
	}
	for _, s := range steps {
		for _, m := range s.Msgs {
			see(m)
		}
		for _, m := range s.Missed {
			see(m)
		}
		missed = missed || (s.Disconnect && len(s.Missed) > 0)
	}
	var preMatchOnly, kickedOff, finished, corrected bool
	for _, st := range status {
		last := st[len(st)-1]
		preMatchOnly = preMatchOnly || last == feed.NotStarted
		finished = finished || last == feed.Finished
		for _, s := range st {
			kickedOff = kickedOff || s == feed.Live
		}
	}
	for _, v := range results {
		corrected = corrected || len(v) > 1
	}
	for what, ok := range map[string]bool{
		"an event that stays pre-match": preMatchOnly, "a kick-off": kickedOff, "a finished event": finished,
		"a bet stop": betStop, "a suspended market": suspended, "a disconnect that misses messages": missed,
		"a two-way market": twoWay, "a three-way market": threeWay, "a result correction": corrected,
	} {
		if !ok {
			t.Errorf("the default script has no %s", what)
		}
	}
}
