//go:build integration

package casino_test

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"soussabet/backend/internal/casino"
	"soussabet/backend/internal/casino/casinotest"
)

// catalogOnly is an aggregator whose catalog the test sets (the fake's is fixed).
type catalogOnly struct {
	casino.Aggregator
	games []casino.Game
}

func (c catalogOnly) Catalog(context.Context) ([]casino.Game, error) { return c.games, nil }

func game(id, title string, rtp int) casino.Game {
	return casino.Game{ID: id, Slug: id, Title: title, Provider: "[Provider]", Kind: casino.KindSlots,
		RTPVariants: []int{9_200, 9_600}, RTPBP: rtp}
}

// TestCatalogSyncUpserts (plan Task 10.3): a sync adds new games, updates changed ones and disables (never deletes)
// the ones the aggregator stopped listing, which come back enabled; an empty catalog disables nothing.
func TestCatalogSyncUpserts(t *testing.T) {
	w := casinotest.NewWorld(t)
	ctx := context.Background()
	sync := func(games ...casino.Game) error {
		return casino.Sync(ctx, w.Pool, catalogOnly{games: games}, "other", w.Clock.Now())
	}
	if err := sync(game("a", "Alpha", 9_600), game("b", "Beta", 9_600), game("c", "Gamma", 9_600)); err != nil {
		t.Fatal(err)
	}
	if n := w.Count(`SELECT count(*) FROM games WHERE provider = 'other' AND enabled`); n != 3 {
		t.Fatalf("after the first sync %d games, want 3", n)
	}
	if err := sync(game("a", "Alpha Deluxe", 9_200), game("c", "Gamma", 9_600), game("d", "Delta", 9_600)); err != nil {
		t.Fatal(err)
	}
	if n := w.Count(`SELECT count(*) FROM games WHERE provider = 'other' AND title = 'Alpha Deluxe' AND rtp_bp = 9200`); n != 1 {
		t.Error("a changed game wasn't updated")
	}
	if n := w.Count(`SELECT count(*) FROM games WHERE provider = 'other' AND slug = 'b' AND NOT enabled`); n != 1 {
		t.Error("a game no longer listed isn't kept disabled")
	}
	if n := w.Count(`SELECT count(*) FROM games WHERE provider = 'other' AND slug = 'd' AND enabled`); n != 1 {
		t.Error("a new game wasn't added")
	}
	if n := w.Count(`SELECT count(*) FROM games WHERE provider = 'fake' AND enabled`); n != 23 {
		t.Errorf("another aggregator's sync touched the fake's games: %d enabled, want 23", n)
	}
	if err := sync(game("a", "Alpha Deluxe", 9_200), game("b", "Beta", 9_600)); err != nil {
		t.Fatal(err)
	}
	if n := w.Count(`SELECT count(*) FROM games WHERE provider = 'other' AND slug = 'b' AND enabled`); n != 1 {
		t.Error("a game listed again isn't enabled again")
	}
	if err := sync(); err == nil {
		t.Error("an empty catalog was accepted")
	}
	if n := w.Count(`SELECT count(*) FROM games WHERE provider = 'other' AND enabled`); n != 2 {
		t.Errorf("an empty catalog changed the games: %d enabled, want 2", n)
	}
}

// TestCatalogSyncSkipsKindsNotOffered (end-of-M10 review): a game of a kind the lobby doesn't offer (virtuals, dropped
// in M10, or anything new) isn't stored, so the lobby only answers kinds it knows; 0011's CHECK refuses a virtual row,
// so a sync that tried to store one fails here.
func TestCatalogSyncSkipsKindsNotOffered(t *testing.T) {
	w := casinotest.NewWorld(t)
	ctx := context.Background()
	virtual := game("v", "Virtual Horses", 9_600)
	virtual.Kind = "virtual"
	if err := casino.Sync(ctx, w.Pool, catalogOnly{games: []casino.Game{game("a", "Alpha", 9_600), virtual}}, "other", w.Clock.Now()); err != nil {
		t.Fatal(err)
	}
	if n := w.Count(`SELECT count(*) FROM games WHERE provider = 'other' AND kind = 'virtual'`); n != 0 {
		t.Errorf("%d games of a kind not offered were stored", n)
	}
	if n := w.Count(`SELECT count(*) FROM games WHERE provider = 'other' AND slug = 'a' AND enabled`); n != 1 {
		t.Error("the offered game wasn't stored")
	}
}

// TestLobbyFilters (plan Task 10.3): the casino page's kind (Home's ?category=crash), category, provider and search
// filters and Home's featured row, for anyone signed in or not; disabled games are never listed; pages follow the
// cursor.
func TestLobbyFilters(t *testing.T) {
	w := casinotest.NewWorld(t)
	w.Exec(`UPDATE games SET enabled = false WHERE slug = 'sevens-kennel'`)
	visitor := w.Anon()
	list := func(q url.Values) []string {
		t.Helper()
		r := visitor.Do(http.MethodGet, "/api/games?"+q.Encode(), nil, "")
		if r.Status != http.StatusOK {
			t.Fatalf("GET /api/games?%s: %d %s", q.Encode(), r.Status, r.Raw)
		}
		return casinotest.Slugs(r)
	}
	all := list(nil)
	if len(all) != 22 || slices.Contains(all, "sevens-kennel") {
		t.Errorf("every game: %d (%v), want the 22 enabled ones", len(all), all)
	}
	for _, c := range []struct {
		q    url.Values
		want []string
	}{
		{url.Values{"kind": {"crash"}}, []string{"crash-kennel", "rocket-pup", "plinko-drop"}},
		{url.Values{"kind": {"live"}, "category": {"roulette"}}, []string{"red-roulette-live", "bulldog-roulette", "lightning-roulette"}},
		{url.Values{"q": {"BONE"}}, []string{"mega-bone", "bone-collector", "wheel-of-bones", "bone-drop"}},
		{url.Values{"featured": {"true"}}, []string{"bulldog-bonanza", "red-cap-riches", "crash-kennel", "rocket-pup", "plinko-drop"}},
		{url.Values{"provider": {"Another studio"}}, []string{}},
		{url.Values{"kind": {"jackpot"}, "provider": {"[Provider]"}}, []string{"mega-bone", "red-vault"}},
	} {
		if got := list(c.q); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.q.Encode(), got, c.want)
		}
	}
	var paged []string
	cursor := ""
	for range 10 {
		r := w.As(w.Yassine).Do(http.MethodGet, "/api/games?limit=10&cursor="+url.QueryEscape(cursor), nil, "")
		paged = append(paged, casinotest.Slugs(r)...)
		next, _ := r.Body["nextCursor"].(string)
		if next == "" {
			break
		}
		cursor = next
	}
	if !slices.Equal(paged, all) {
		t.Errorf("paged by 10: %v, want %v", paged, all)
	}
	for _, bad := range []string{"kind=bingo", "kind=virtual", "limit=0", "limit=101", "cursor=garbage", "featured=maybe"} {
		if r := visitor.Do(http.MethodGet, "/api/games?"+bad, nil, ""); r.Status != http.StatusBadRequest || r.Code() != "VALIDATION" {
			t.Errorf("%s: %d %s, want 400 VALIDATION", bad, r.Status, r.Code())
		}
	}
}

// TestLiveTablesHaveLimits (plan Task 10.3): live tables carry their stake limits in the lobby and on the game page;
// a game page shows its RTP; unknown and disabled games aren't found.
func TestLiveTablesHaveLimits(t *testing.T) {
	w := casinotest.NewWorld(t)
	visitor := w.Anon()
	r := visitor.Do(http.MethodGet, "/api/games?kind=live", nil, "")
	items, _ := r.Body["items"].([]any)
	if len(items) != 9 {
		t.Fatalf("live tables: %d, want 9", len(items))
	}
	for _, it := range items {
		g, _ := it.(map[string]any)
		if lo, hi := casinotest.Num(g["minMillimes"]), casinotest.Num(g["maxMillimes"]); lo <= 0 || hi <= lo {
			t.Errorf("%v: limits %d–%d", g["slug"], lo, hi)
		}
	}
	r = visitor.Do(http.MethodGet, "/api/games?kind=slots", nil, "")
	items, _ = r.Body["items"].([]any)
	for _, it := range items {
		if g, _ := it.(map[string]any); g["minMillimes"] != nil || g["maxMillimes"] != nil {
			t.Errorf("slot %v has table limits", g["slug"])
		}
	}
	r = visitor.Do(http.MethodGet, "/api/games/blackjack-vip", nil, "")
	if r.Status != http.StatusOK || casinotest.Num(r.Body["minMillimes"]) != 50_000 || casinotest.Num(r.Body["maxMillimes"]) != 10_000_000 ||
		casinotest.Num(r.Body["rtpBP"]) != 9_730 || r.Body["kind"] != "live" || r.Body["category"] != "blackjack" || r.Body["title"] != "Blackjack VIP" {
		t.Errorf("GET /api/games/blackjack-vip: %d %s", r.Status, r.Raw)
	}
	w.Exec(`UPDATE games SET enabled = false WHERE slug = 'pack-poker'`)
	for _, slug := range []string{"no-such-game", "pack-poker"} {
		if r := visitor.Do(http.MethodGet, "/api/games/"+slug, nil, ""); r.Status != http.StatusNotFound || r.Code() != "NOT_FOUND" {
			t.Errorf("GET /api/games/%s: %d %s, want 404 NOT_FOUND", slug, r.Status, r.Code())
		}
	}
}
