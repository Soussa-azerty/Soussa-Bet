//go:build integration

package casino_test

import (
	"net/http"
	"testing"

	"soussabet/backend/internal/casino/casinotest"
)

// TestPlayerReturns (casino extras, piece 4): each player's real return over the period with the owner's flags. A
// player is flagged outside min/max only past 50 TND staked; flagged players come first, then by staked. The RTP
// page's main save keeps the flags, and the drill-down splits a player's return by game.
func TestPlayerReturns(t *testing.T) {
	w := casinotest.NewWorld(t)
	owner := w.As(w.Owner)
	fund(w, w.Yassine, 500_000)
	fund(w, w.Nour, 500_000)
	y := sitAt(w, w.Yassine, "bulldog-bonanza")
	y.round("y-1", 30_000, 100_000)
	y.round("y-2", 30_000, 20_000)
	sitAt(w, w.Yassine, "crash-kennel").round("y-3", 40_000, 0)
	w.Exec(`UPDATE game_rounds SET created_at = created_at - interval '40 days' WHERE round_id = 'y-3'`)
	sitAt(w, w.Nour, "crash-kennel").round("n-1", 100_000, 95_000)

	if r := owner.Do(http.MethodPut, "/api/office/rtp/player-flags", map[string]any{"playerMinBP": 8_000, "playerMaxBP": 15_000}, ""); r.Status != http.StatusOK || casinotest.Num(r.Body["playerMaxBP"]) != 15_000 {
		t.Fatalf("set the flags: %d %s", r.Status, r.Raw)
	}
	r := owner.Do(http.MethodGet, "/api/office/rtp/players?days=30", nil, "")
	players, _ := r.Body["players"].([]any)
	if r.Status != http.StatusOK || len(players) != 2 {
		t.Fatalf("players: %d %s", r.Status, r.Raw)
	}
	want := []map[string]any{
		{"id": w.Yassine.PublicID, "counter": w.Admin.PublicID, "rounds": int64(2), "stakedMillimes": int64(60_000), "wonMillimes": int64(120_000), "rtpBP": int64(20_000), "flagged": true},
		{"id": w.Nour.PublicID, "counter": w.Admin.PublicID, "rounds": int64(1), "stakedMillimes": int64(100_000), "wonMillimes": int64(95_000), "rtpBP": int64(9_500), "flagged": false},
	}
	for i, p := range players {
		got := p.(map[string]any)
		for k, v := range want[i] {
			if n, isNum := v.(int64); isNum && casinotest.Num(got[k]) != n || !isNum && got[k] != v {
				t.Errorf("player %d %s = %v, want %v (%v)", i, k, got[k], v, got)
			}
		}
	}

	games := owner.Do(http.MethodGet, "/api/office/rtp/players/"+w.Yassine.PublicID+"?days=90", nil, "")
	rows, _ := games.Body["games"].([]any)
	if len(rows) != 2 || rows[0].(map[string]any)["slug"] != "bulldog-bonanza" || casinotest.Num(rows[1].(map[string]any)["rtpBP"]) != 0 {
		t.Errorf("Yassine's games over 90 days: %s", games.Raw)
	}

	// The main RTP save doesn't own the flags: they stay.
	if s := owner.Do(http.MethodPut, "/api/office/rtp", map[string]any{"floorBP": 9200, "ceilingBP": 9800, "targetBP": 9600, "cooldownMinutes": 10}, ""); s.Status != http.StatusOK || casinotest.Num(s.Body["playerMinBP"]) != 8_000 {
		t.Errorf("after the RTP save: %d %s", s.Status, s.Raw)
	}
}

// TestPlayerReturnsRefusals: a period of 7, 30 or 90 days; flags 0 ≤ min < max ≤ 1 000 000; a player the owner names;
// the owner only.
func TestPlayerReturnsRefusals(t *testing.T) {
	w := casinotest.NewWorld(t)
	owner := w.As(w.Owner)
	for path, status := range map[string]int{
		"/api/office/rtp/players?days=14":             http.StatusBadRequest,
		"/api/office/rtp/players/PL-999999?days=7":    http.StatusNotFound,
		"/api/office/rtp/players/" + w.Admin.PublicID: http.StatusNotFound,
	} {
		if r := owner.Do(http.MethodGet, path, nil, ""); r.Status != status {
			t.Errorf("%s: %d %s, want %d", path, r.Status, r.Raw, status)
		}
	}
	for _, flags := range []map[string]any{{"playerMinBP": 9_000, "playerMaxBP": 9_000}, {"playerMinBP": -1}, {"playerMaxBP": 1_000_001}} {
		if r := owner.Do(http.MethodPut, "/api/office/rtp/player-flags", flags, ""); r.Status != http.StatusBadRequest || r.Code() != "VALIDATION" {
			t.Errorf("flags %v: %d %s", flags, r.Status, r.Raw)
		}
	}
	if r := w.As(w.Admin).Do(http.MethodGet, "/api/office/rtp/players", nil, ""); r.Status != http.StatusForbidden {
		t.Errorf("a counter: %d %s", r.Status, r.Raw)
	}
}
