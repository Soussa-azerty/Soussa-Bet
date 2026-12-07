//go:build integration

package casino_test

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/casino"
	"soussabet/backend/internal/casino/casinotest"
	"soussabet/backend/internal/crypto"
)

func launchBody(mode string) map[string]any { return map[string]any{"mode": mode, "language": "ar"} }

// TestRealLaunchChecksSafer (plan Task 10.4): a player on a break or self-excluded can't open a game for real money,
// and no launch token is made for them.
func TestRealLaunchChecksSafer(t *testing.T) {
	w := casinotest.NewWorld(t)
	until := w.Clock.Now().Add(7 * 24 * time.Hour)
	w.Exec(`INSERT INTO safer_settings (player_id, break_until) VALUES ($1, $2)`, w.Yassine.ID, until)
	w.Exec(`INSERT INTO safer_settings (player_id, excluded_until) VALUES ($1, $2)`, w.Nour.ID, until)
	for _, c := range []struct {
		b    *authtest.Browser
		code string
	}{{w.As(w.Yassine), "ON_BREAK"}, {w.As(w.Nour), "SELF_EXCLUDED"}} {
		player, code := c, c.code
		r := player.b.Do(http.MethodPost, "/api/games/bulldog-bonanza/launch", launchBody("real"), "")
		if r.Status != http.StatusForbidden || r.Code() != code {
			t.Errorf("a real launch: %d %s, want 403 %s", r.Status, r.Raw, code)
		}
	}
	if n := w.Count(`SELECT count(*) FROM game_launches`); n != 0 {
		t.Errorf("%d launch tokens made for players who can't play", n)
	}
	if r := w.As(w.Yassine).Do(http.MethodPost, "/api/games/bulldog-bonanza/launch", launchBody("demo"), ""); r.Status != http.StatusOK ||
		casinotest.Num(r.Body["demoBalanceMillimes"]) != 100_000 {
		t.Errorf("a demo launch on a break: %d %s, want 200 with the play money (no real money moves)", r.Status, r.Raw)
	}
}

// TestDemoLaunchOnPlayMoney (0015): a signed-in player opens a game in demo with a launch token marked demo, which
// the aggregator gets as a normal real-mode launch, and today's play money; visitors and staff can't open it in
// either mode; bad modes and languages, and unknown or disabled games, are refused.
func TestDemoLaunchOnPlayMoney(t *testing.T) {
	w := casinotest.NewWorld(t)
	visitor := w.Anon()
	r := w.As(w.Yassine).Do(http.MethodPost, "/api/games/crash-kennel/launch", launchBody("demo"), "")
	u, _ := r.Body["url"].(string)
	parsed, err := url.Parse(u)
	if r.Status != http.StatusOK || err != nil || parsed.Query().Get("mode") != "real" || parsed.Query().Get("token") == "" ||
		parsed.Query().Get("lang") != "ar" || parsed.Query().Get("return") != "/games/crash-kennel" || casinotest.Num(r.Body["demoBalanceMillimes"]) != 100_000 {
		t.Errorf("a player's demo launch: %d %s", r.Status, r.Raw)
	}
	if n := w.Count(`SELECT count(*) FROM game_launches WHERE player_id = $1 AND demo`, w.Yassine.ID); n != 1 {
		t.Errorf("a demo launch made %d demo launch tokens, want 1", n)
	}
	for _, mode := range []string{"demo", "real"} {
		if r := visitor.Do(http.MethodPost, "/api/games/crash-kennel/launch", launchBody(mode), ""); r.Status != http.StatusUnauthorized || r.Code() != "UNAUTHENTICATED" {
			t.Errorf("a visitor's %s launch: %d %s, want 401 UNAUTHENTICATED", mode, r.Status, r.Raw)
		}
		if r := w.As(w.Owner).Do(http.MethodPost, "/api/games/crash-kennel/launch", launchBody(mode), ""); r.Status != http.StatusForbidden {
			t.Errorf("the owner's %s launch: %d %s, want 403", mode, r.Status, r.Raw)
		}
	}
	for _, bad := range []map[string]any{{"mode": "free"}, {"mode": "demo", "language": "de"}, {}} {
		if r := visitor.Do(http.MethodPost, "/api/games/crash-kennel/launch", bad, ""); r.Status != http.StatusBadRequest || r.Code() != "VALIDATION" {
			t.Errorf("%v: %d %s, want 400 VALIDATION", bad, r.Status, r.Raw)
		}
	}
	w.Exec(`UPDATE games SET enabled = false WHERE slug = 'rocket-pup'`)
	for _, slug := range []string{"no-such-game", "rocket-pup"} {
		if r := visitor.Do(http.MethodPost, "/api/games/"+slug+"/launch", launchBody("demo"), ""); r.Status != http.StatusNotFound {
			t.Errorf("launch %s: %d, want 404", slug, r.Status)
		}
	}
}

// TestDemoBalanceRoute (0015): GET /api/me/demo-balance is the player's play money today: the full 100 TND until the
// day's row moves, that row's balance after, the full amount again the next Tunis day; one player's doesn't move
// another's; players only.
func TestDemoBalanceRoute(t *testing.T) {
	w := casinotest.NewWorld(t)
	yassine := w.As(w.Yassine)
	balance := func(b *authtest.Browser) authtest.Reply { return b.Do(http.MethodGet, "/api/me/demo-balance", nil, "") }
	if r := balance(yassine); r.Status != http.StatusOK || casinotest.Num(r.Body["balanceMillimes"]) != 100_000 {
		t.Errorf("a new day's play money: %d %s, want 100000", r.Status, r.Raw)
	}
	w.Exec(`INSERT INTO demo_wallets (player_id, day, balance) VALUES ($1, $2, 42000)`, w.Yassine.ID, casino.Today(w.Clock.Now()))
	if r := balance(yassine); r.Status != http.StatusOK || casinotest.Num(r.Body["balanceMillimes"]) != 42_000 {
		t.Errorf("after play: %d %s, want 42000", r.Status, r.Raw)
	}
	if r := yassine.Do(http.MethodPost, "/api/games/bulldog-bonanza/launch", launchBody("demo"), ""); casinotest.Num(r.Body["demoBalanceMillimes"]) != 42_000 {
		t.Errorf("a demo launch after play: %d %s, want 42000", r.Status, r.Raw)
	}
	if r := balance(w.As(w.Nour)); casinotest.Num(r.Body["balanceMillimes"]) != 100_000 {
		t.Errorf("another player: %d %s, want 100000", r.Status, r.Raw)
	}
	w.Clock.Add(24 * time.Hour)
	if r := balance(yassine); casinotest.Num(r.Body["balanceMillimes"]) != 100_000 {
		t.Errorf("the next day: %d %s, want 100000", r.Status, r.Raw)
	}
	if r := balance(w.Anon()); r.Status != http.StatusUnauthorized || r.Code() != "UNAUTHENTICATED" {
		t.Errorf("a visitor: %d %s, want 401", r.Status, r.Raw)
	}
	if r := balance(w.As(w.Owner)); r.Status != http.StatusForbidden {
		t.Errorf("the owner: %d %s, want 403", r.Status, r.Raw)
	}
}

// TestLaunchTokenSingleUseShortLived (plan Task 10.4): a real launch's token is stored only as its hash, lasts 5
// minutes, authenticates once, and only for its own game; it names its own player.
func TestLaunchTokenSingleUseShortLived(t *testing.T) {
	w := casinotest.NewWorld(t)
	yassine := w.As(w.Yassine)
	token := w.Launch(yassine, "bulldog-bonanza")
	hash := crypto.HashToken(token)
	if n := w.Count(`SELECT count(*) FROM game_launches WHERE token_hash = $1 AND player_id = $2
		AND expires_at - created_at = interval '5 minutes' AND NOT demo`, hash[:], w.Yassine.ID); n != 1 {
		t.Fatalf("the launch isn't stored by its hash, real money, with 5 minutes to live (%d rows)", n)
	}
	if r := yassine.Do(http.MethodPost, "/api/games/bulldog-bonanza/launch", launchBody("real"), ""); r.Status != http.StatusOK {
		t.Fatalf("a real launch: %d %s", r.Status, r.Raw)
	} else if _, has := r.Body["demoBalanceMillimes"]; has {
		t.Errorf("a real launch answers play money: %s", r.Raw)
	}
	auth := func(token, game string) casinotest.HookReply {
		return w.Hook(casino.Callback{Op: casino.OpAuthenticate, Token: token, GameID: game})
	}
	r := auth(token, "fake-bulldog-bonanza")
	if r.Status != http.StatusOK || r.Body["player"] != w.Yassine.PublicID || r.Body["currency"] != "TND" || casinotest.Num(r.Body["balanceMillimes"]) != 0 {
		t.Fatalf("authenticate: %d %s", r.Status, r.Raw)
	}
	if r := auth(token, "fake-bulldog-bonanza"); r.Status != http.StatusUnauthorized || r.Code() != "UNAUTHENTICATED" {
		t.Errorf("the same token again: %d %s, want 401", r.Status, r.Raw)
	}
	other := w.Launch(yassine, "bulldog-bonanza")
	if r := auth(other, "fake-red-cap-riches"); r.Status != http.StatusUnauthorized {
		t.Errorf("a token for another game: %d %s, want 401", r.Status, r.Raw)
	}
	late := w.Launch(w.As(w.Nour), "mega-bone")
	w.Clock.Add(5*time.Minute + time.Second)
	if r := auth(late, "fake-mega-bone"); r.Status != http.StatusUnauthorized || r.Code() != "UNAUTHENTICATED" {
		t.Errorf("a token 5 minutes old: %d %s, want 401", r.Status, r.Raw)
	}
	if r := auth("never-issued", "fake-mega-bone"); r.Status != http.StatusUnauthorized {
		t.Errorf("an unknown token: %d %s, want 401", r.Status, r.Raw)
	}
	fresh := w.Launch(w.As(w.Nour), "mega-bone")
	if r := auth(fresh, "fake-mega-bone"); r.Status != http.StatusOK || r.Body["player"] != w.Nour.PublicID {
		t.Errorf("Nour's own token: %d %s", r.Status, r.Raw)
	}
}

// TestAggregatorDown503 (plan Task 10.4): an aggregator that fails, answers too slowly, or isn't there (production
// until O4) makes launches answer 503 PROVIDER_UNAVAILABLE.
func TestAggregatorDown503(t *testing.T) {
	w := casinotest.NewWorld(t)
	yassine := w.As(w.Yassine)
	try := func(what string) {
		t.Helper()
		for _, mode := range []string{"real", "demo"} {
			r := yassine.Do(http.MethodPost, "/api/games/bulldog-bonanza/launch", launchBody(mode), "")
			if r.Status != http.StatusServiceUnavailable || r.Code() != "PROVIDER_UNAVAILABLE" || strings.Contains(r.Raw, "down") {
				t.Errorf("%s, %s: %d %s, want 503 PROVIDER_UNAVAILABLE without internals", what, mode, r.Status, r.Raw)
			}
		}
	}
	w.Agg.Err = errors.New("aggregator down")
	try("aggregator down")
	w.Agg.Err, w.Agg.Delay = nil, time.Minute
	start := time.Now()
	try("aggregator too slow")
	if took := time.Since(start); took > 15*time.Second {
		t.Errorf("a slow aggregator held the player for %v", took)
	}
	w.Agg.Delay = 0
	w.Srv = w.Serve(&casino.Service{Pool: w.Pool, Now: w.Clock.Now}, w.Wal)
	yassine = w.As(w.Yassine)
	try("no aggregator")
}
