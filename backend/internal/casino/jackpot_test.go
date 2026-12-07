//go:build integration

package casino_test

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/casino/casinotest"
)

func save(owner *authtest.Browser, total, pct int64, key string) authtest.Reply {
	return owner.Do(http.MethodPost, "/api/office/jackpot", map[string]any{"totalMillimes": total, "minorPercent": pct}, key)
}

// week is a week's tiers' amounts, "minor:2500000 major:7500000", with their winners.
func week(v any) string {
	w, ok := v.(map[string]any)
	if !ok {
		return "<none>"
	}
	var out []string
	for _, d := range w["drops"].([]any) {
		m := d.(map[string]any)
		s := m["tier"].(string) + ":" + strconv.FormatInt(casinotest.Num(m["amountMillimes"]), 10)
		if m["wonBy"] != nil {
			s += " won by " + m["wonBy"].(string) + " on " + m["game"].(string)
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

// TestOwnerSavesJackpotWeeks: the first save starts now, the next one at its end, and no third; the minor share is
// the percentage floored, the major the rest; each tier's drop moment is drawn inside its week and answered nowhere.
func TestOwnerSavesJackpotWeeks(t *testing.T) {
	w := casinotest.NewWorld(t)
	owner := w.As(w.Owner)
	key := uuid.NewString()
	first := save(owner, 10_000_001, 25, key)
	if first.Status != http.StatusCreated || week(first.Body) != "minor:2500000 major:7500001" {
		t.Fatalf("first week: %d %s", first.Status, first.Raw)
	}
	if again := save(owner, 10_000_001, 25, key); again.Status != http.StatusCreated || again.Raw != first.Raw || w.Count(`SELECT count(*) FROM jackpot_drops`) != 2 {
		t.Errorf("a repeated key: %d %s", again.Status, again.Raw)
	}
	second := save(owner, 1_000, 50, uuid.NewString())
	if second.Status != http.StatusCreated || second.Body["startsAt"] != first.Body["endsAt"] {
		t.Errorf("the next week: %d %s, want it to start at %v", second.Status, second.Raw, first.Body["endsAt"])
	}
	if r := save(owner, 1_000, 50, uuid.NewString()); r.Status != http.StatusConflict || r.Code() != "CONFLICT" {
		t.Errorf("a third week: %d %s", r.Status, r.Raw)
	}
	if n := w.Count(`SELECT count(*) FROM jackpot_drops WHERE drop_at >= starts_at AND drop_at < ends_at AND ends_at = starts_at + interval '7 days'`); n != 4 {
		t.Errorf("%d drops inside their 7-day weeks, want 4", n)
	}
	got := owner.Do(http.MethodGet, "/api/office/jackpot", nil, "")
	if week(got.Body["current"]) != "minor:2500000 major:7500001" || week(got.Body["next"]) != "minor:500 major:500" {
		t.Errorf("owner's view: %s", got.Raw)
	}
	for _, raw := range []string{first.Raw, second.Raw, got.Raw} {
		if strings.Contains(strings.ToLower(raw), "drop_at") || strings.Contains(raw, "dropAt") {
			t.Errorf("an answer names the drop moment: %s", raw)
		}
	}
	if n := w.Count(`SELECT count(*) FROM audit_log WHERE action = 'jackpot.set' AND after::text NOT LIKE '%drop%'`); n != 2 {
		t.Errorf("%d audit entries without drop moments, want 2", n)
	}
}

// TestJackpotValidation: a share from 1 to 99 percent that leaves both tiers something.
func TestJackpotValidation(t *testing.T) {
	w := casinotest.NewWorld(t)
	owner := w.As(w.Owner)
	for name, in := range map[string][2]int64{"no share": {1000, 0}, "all minor": {1000, 100}, "no money": {0, 25}, "minor rounds to nothing": {3, 25}} {
		if r := save(owner, in[0], in[1], uuid.NewString()); r.Status != http.StatusBadRequest || r.Code() != "VALIDATION" {
			t.Errorf("%s: %d %s", name, r.Status, r.Raw)
		}
	}
}

// TestJackpotRoles: anyone reads the banner; only the owner sees and saves the weeks (a counter is refused; the player
// site has no office routes at all).
func TestJackpotRoles(t *testing.T) {
	w := casinotest.NewWorld(t)
	if r := w.Anon().Do(http.MethodGet, "/api/casino/jackpot", nil, ""); r.Status != http.StatusOK {
		t.Errorf("anonymous banner: %d %s", r.Status, r.Raw)
	}
	for b, status := range map[*authtest.Browser]int{w.As(w.Admin): http.StatusForbidden, w.As(w.Yassine): http.StatusNotFound} {
		if r := b.Do(http.MethodGet, "/api/office/jackpot", nil, ""); r.Status != status {
			t.Errorf("read: %d %s, want %d", r.Status, r.Raw, status)
		}
		if r := save(b, 1000, 25, uuid.NewString()); r.Status != status {
			t.Errorf("save: %d %s, want %d", r.Status, r.Raw, status)
		}
	}
	if w.Count(`SELECT count(*) FROM jackpot_drops`) != 0 {
		t.Error("a refused save stored a week")
	}
}

// TestJackpotBanner: the banner adds the unwon tiers of weeks that have started (the running one and leftovers);
// won tiers and the next week aren't in it. The owner's past weeks name each winner and game.
func TestJackpotBanner(t *testing.T) {
	w := casinotest.NewWorld(t)
	game := w.Count(`SELECT id FROM games WHERE slug = 'bulldog-bonanza'`)
	add := func(tier string, amount int64, start time.Time, won bool) {
		var by, played, at any
		if won {
			by, played, at = w.Yassine.ID, game, w.Clock.Now()
		}
		w.Exec(`INSERT INTO jackpot_drops (tier, amount, starts_at, ends_at, drop_at, set_by, won_by, game_id, won_at) VALUES ($1, $2, $3, $4, $3, $5, $6, $7, $8)`,
			tier, amount, start, start.Add(7*24*time.Hour), w.Owner.ID, by, played, at)
	}
	now := w.Clock.Now()
	add("minor", 100, now.Add(-9*24*time.Hour), true)
	add("major", 2_000, now.Add(-9*24*time.Hour), false) // left over
	add("minor", 30_000, now.Add(-2*24*time.Hour), false)
	add("major", 400_000, now.Add(-2*24*time.Hour), false)
	add("minor", 5_000_000, now.Add(5*24*time.Hour), false) // next week
	r := w.Anon().Do(http.MethodGet, "/api/casino/jackpot", nil, "")
	if casinotest.Num(r.Body["minorMillimes"]) != 30_000 || casinotest.Num(r.Body["majorMillimes"]) != 402_000 {
		t.Errorf("banner: %s", r.Raw)
	}
	got := w.As(w.Owner).Do(http.MethodGet, "/api/office/jackpot", nil, "")
	past, _ := got.Body["past"].([]any)
	want := "minor:100 won by " + w.Yassine.PublicID + " on Bulldog Bonanza major:2000"
	if len(past) != 1 || week(past[0]) != want {
		t.Errorf("past weeks: %s", got.Raw)
	}
}

// stakeAt adds a real-money round of Nour's with the stake given, started at at.
func stakeAt(w *casinotest.World, id string, stake int64, at time.Time) {
	w.T.Helper()
	w.Exec(`INSERT INTO game_rounds (provider, round_id, player_id, game_id, stake, win, status, created_at, updated_at)
		VALUES ('fake', $1, $2, (SELECT id FROM games WHERE slug = 'bulldog-bonanza'), $3, 0, 'settled', $4, $4)`, id, w.Nour.ID, stake, at)
}

// TestJackpotBannerGrows (player site refresh, piece B): the banner's tiers grow with their share of the week's stakes;
// it names the week's winners as "First L." with what they were paid, never their full name or ID; it's computed at
// most once every 10 seconds.
func TestJackpotBannerGrows(t *testing.T) {
	w := casinotest.NewWorld(t)
	now := w.Clock.Now()
	start := now.Add(-2 * 24 * time.Hour)
	w.Exec(`INSERT INTO jackpot_drops (tier, amount, starts_at, ends_at, drop_at, set_by, stake_share_ppm) VALUES ('minor', 30000, $1, $2, $1, $3, 2500)`,
		start, start.Add(7*24*time.Hour), w.Owner.ID)
	w.Exec(`INSERT INTO jackpot_drops (tier, amount, starts_at, ends_at, drop_at, set_by, stake_share_ppm, won_by, game_id, won_at, paid)
		VALUES ('major', 400000, $1, $2, $1, $3, 7500, $4, (SELECT id FROM games WHERE slug = 'bulldog-bonanza'), $5, 410000)`,
		start, start.Add(7*24*time.Hour), w.Owner.ID, w.Yassine.ID, now.Add(-time.Hour))
	stakeAt(w, "n-1", 400_000, now.Add(-time.Hour))
	banner := func() authtest.Reply { return w.Anon().Do(http.MethodGet, "/api/casino/jackpot", nil, "") }
	r := banner()
	wins, _ := r.Body["wins"].([]any)
	if casinotest.Num(r.Body["minorMillimes"]) != 31_000 || casinotest.Num(r.Body["majorMillimes"]) != 0 || len(wins) != 1 {
		t.Fatalf("banner: %s", r.Raw)
	}
	win := wins[0].(map[string]any)
	if win["tier"] != "major" || win["name"] != "Yassine M." || casinotest.Num(win["paidMillimes"]) != 410_000 || win["wonAt"] == nil {
		t.Errorf("the week's win: %s", r.Raw)
	}
	if strings.Contains(r.Raw, "Mansouri") || strings.Contains(r.Raw, w.Yassine.PublicID) {
		t.Errorf("the banner names the winner in full: %s", r.Raw)
	}
	stakeAt(w, "n-2", 400_000, now)
	if again := banner(); again.Raw != r.Raw {
		t.Errorf("recomputed inside 10 s: %s", again.Raw)
	}
	w.Clock.Add(11 * time.Second)
	if later := banner(); casinotest.Num(later.Body["minorMillimes"]) != 32_000 {
		t.Errorf("after 10 s: %s", later.Raw)
	}
}

// TestOwnerSavesStakeShare (piece B): the owner gives the week a share of every stake in basis points (0–10 %), split
// between the tiers by the minor percent; the owner's view shows each tier's amount now. A save without a share
// grows by nothing.
func TestOwnerSavesStakeShare(t *testing.T) {
	w := casinotest.NewWorld(t)
	owner := w.As(w.Owner)
	saveShare := func(bp any) authtest.Reply {
		return owner.Do(http.MethodPost, "/api/office/jackpot", map[string]any{"totalMillimes": 10_000_000, "minorPercent": 25, "stakeShareBP": bp}, uuid.NewString())
	}
	first := saveShare(100)
	if first.Status != http.StatusCreated || casinotest.Num(first.Body["stakeShareBP"]) != 100 {
		t.Fatalf("save: %d %s", first.Status, first.Raw)
	}
	for _, bp := range []any{1001, -1} {
		if r := saveShare(bp); r.Status != http.StatusBadRequest || r.Code() != "VALIDATION" {
			t.Errorf("share %v: %d %s", bp, r.Status, r.Raw)
		}
	}
	if r := save(owner, 1_000, 50, uuid.NewString()); r.Status != http.StatusCreated {
		t.Fatalf("a save without a share: %d %s", r.Status, r.Raw)
	}
	var shares string
	if err := w.Pool.QueryRow(t.Context(), `SELECT string_agg(tier || ':' || stake_share_ppm, ' ' ORDER BY starts_at, tier) FROM jackpot_drops`).Scan(&shares); err != nil {
		t.Fatal(err)
	}
	if shares != "major:7500 minor:2500 major:0 minor:0" {
		t.Errorf("shares %s", shares)
	}
	stakeAt(w, "n-1", 1_000_000, w.Clock.Now())
	w.Clock.Add(time.Second)
	got := owner.Do(http.MethodGet, "/api/office/jackpot", nil, "")
	cur, _ := got.Body["current"].(map[string]any)
	if cur == nil || casinotest.Num(cur["stakeShareBP"]) != 100 {
		t.Fatalf("owner's view: %s", got.Raw)
	}
	now := map[string]int64{}
	for _, d := range cur["drops"].([]any) {
		m := d.(map[string]any)
		now[m["tier"].(string)] = casinotest.Num(m["currentMillimes"])
	}
	if now["minor"] != 2_502_500 || now["major"] != 7_507_500 {
		t.Errorf("amounts now %v: %s", now, got.Raw)
	}
}
