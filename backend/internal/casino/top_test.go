//go:build integration

package casino_test

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"soussabet/backend/internal/casino"
	"soussabet/backend/internal/casino/casinotest"
)

// TestTopGames (casino extras, piece 4): the lobby's most-played row ranks enabled games other than live tables by
// their settled real-money rounds of the last 30 days, each with its biggest single win; open rounds, older ones and
// live tables don't count, and nothing played is an empty row.
func TestTopGames(t *testing.T) {
	w := casinotest.NewWorld(t)
	if r := w.Anon().Do(http.MethodGet, "/api/games/top", nil, ""); r.Status != http.StatusOK || len(casinotest.Slugs(r)) != 0 {
		t.Fatalf("nothing played: %d %s", r.Status, r.Raw)
	}
	fund(w, w.Yassine, 500_000)
	bulldog := sitAt(w, w.Yassine, "bulldog-bonanza")
	bulldog.round("b-1", 1_000, 0)
	bulldog.round("b-2", 1_000, 25_000)
	bulldog.round("b-3", 1_000, 3_000)
	crash := sitAt(w, w.Yassine, "crash-kennel")
	crash.round("c-1", 1_000, 9_000)
	crash.round("c-old", 1_000, 90_000)
	w.Exec(`UPDATE game_rounds SET created_at = created_at - interval '31 days' WHERE round_id = 'c-old'`)
	sitAt(w, w.Yassine, "blackjack-vip").round("l-1", 5_000, 10_000)
	open := sitAt(w, w.Yassine, "red-cap-riches")
	if r := w.Hook(casino.Callback{Op: casino.OpDebit, Token: open.token, TxnID: "o-1", RoundID: "o-1", GameID: open.gameID, Amount: 1_000}); r.Status != http.StatusOK {
		t.Fatalf("open round: %d %s", r.Status, r.Raw)
	}
	w.Clock.Add(time.Minute)
	r := w.Anon().Do(http.MethodGet, "/api/games/top", nil, "")
	if got := casinotest.Slugs(r); !slices.Equal(got, []string{"bulldog-bonanza", "crash-kennel"}) {
		t.Fatalf("top games %v, want bulldog-bonanza then crash-kennel: %s", got, r.Raw)
	}
	items := r.Body["items"].([]any)
	for i, want := range [][2]int64{{3, 25_000}, {1, 9_000}} {
		g := items[i].(map[string]any)
		if casinotest.Num(g["rounds"]) != want[0] || casinotest.Num(g["biggestWinMillimes"]) != want[1] || g["title"] == nil {
			t.Errorf("game %d: %v, want %d rounds and a biggest win of %d", i, g, want[0], want[1])
		}
	}
}
