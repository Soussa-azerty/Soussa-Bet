//go:build integration

package wallet_test

import (
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"soussabet/backend/internal/casino/casinotest"
)

// TestAggregatorOutageRoundsSettleOnRecovery is the aggregator drill (plan Task 13.4 Step 5,
// docs/runbooks/provider-outage.md): rounds in flight when the aggregator goes down settle when its callbacks come
// back, however late and however often it retries them. Meanwhile launches answer 503; on recovery a win is paid
// once (even to a player who began a break meanwhile: the stake was taken before it), a round the aggregator
// cancels gives its stake back once, and launches work again.
func TestAggregatorOutageRoundsSettleOnRecovery(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 100_000)
	s := sit(w, w.Yassine, "crash-kennel")
	wantBalance(t, "round 1's stake", s.debit("d-1", "r-1", 10_000), 90_000)
	wantBalance(t, "round 2's stake", s.debit("d-2", "r-2", 5_000), 85_000)

	w.Agg.Err = errors.New("aggregator down")
	launch := map[string]any{"mode": "real", "language": "en"}
	if r := w.As(w.Yassine).Do(http.MethodPost, "/api/games/crash-kennel/launch", launch, ""); r.Status != http.StatusServiceUnavailable ||
		r.Code() != "PROVIDER_UNAVAILABLE" {
		t.Errorf("a launch while it's down: %d %s, want 503 PROVIDER_UNAVAILABLE", r.Status, r.Raw)
	}
	w.Clock.Add(6 * time.Hour)
	w.Exec(`INSERT INTO safer_settings (player_id, break_until) VALUES ($1, $2)`, w.Yassine.ID, w.Clock.Now().Add(24*time.Hour))

	w.Agg.Err = nil
	var wg sync.WaitGroup
	for range 3 { // the aggregator's retries of round 1's win, all at once
		wg.Add(1)
		go func() {
			defer wg.Done()
			if r := s.credit("c-1", "r-1", 25_000); r.Status != http.StatusOK {
				t.Errorf("round 1's win on recovery: %d %s, want 200", r.Status, r.Raw)
			}
		}()
	}
	wg.Wait()
	wantBalance(t, "round 1's win once more", s.credit("c-1", "r-1", 25_000), 110_000)
	wantBalance(t, "round 2 cancelled", s.rollback("rb-2", "d-2"), 115_000)
	wantBalance(t, "round 2 cancelled again", s.rollback("rb-2", "d-2"), 115_000)
	want(t, "a new stake on the break", s.debit("d-3", "r-3", 1_000), http.StatusForbidden, "ON_BREAK")
	if b := balance(w, w.Yassine.ID, "cash"); b != 115_000 {
		t.Errorf("cash %d, want 115000 (the win paid once, the cancelled stake back once)", b)
	}
	if n := w.Count(`SELECT count(*) FROM game_rounds WHERE (round_id = 'r-1' AND status = 'settled' AND win = 25000)
		OR (round_id = 'r-2' AND status = 'cancelled')`); n != 2 {
		t.Errorf("%d of the 2 rounds settled as they should", n)
	}
	if n := w.Count(`SELECT count(*) FROM ledger_txns WHERE kind = 'win'`); n != 2 {
		t.Errorf("%d wins and give-backs posted, want 2", n)
	}

	w.Exec(`UPDATE safer_settings SET break_until = NULL WHERE player_id = $1`, w.Yassine.ID)
	w.Launch(w.As(w.Yassine), "crash-kennel") // fails the test unless the launch works again
}
