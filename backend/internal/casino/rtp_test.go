//go:build integration

package casino_test

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/casino"
	"soussabet/backend/internal/casino/casinotest"
)

// counting is the world's aggregator, counting the RTP changes it's asked for.
type counting struct {
	casino.Aggregator
	mu    sync.Mutex
	calls map[string]int
}

func (c *counting) SetRTP(ctx context.Context, gameID string, rtpBP int) error {
	c.mu.Lock()
	c.calls[gameID]++
	c.mu.Unlock()
	return c.Aggregator.SetRTP(ctx, gameID, rtpBP)
}

func rtpBody(overrides map[string]int) map[string]any {
	return map[string]any{"floorBP": 9_000, "ceilingBP": 9_800, "targetBP": 9_600, "cooldownMinutes": 10, "overrides": overrides}
}

// game is the RTP answer's entry for slug.
func rtpGame(t *testing.T, body map[string]any, slug string) map[string]any {
	t.Helper()
	games, _ := body["games"].([]any)
	for _, g := range games {
		if m, _ := g.(map[string]any); m["slug"] == slug {
			return m
		}
	}
	t.Fatalf("no %s in the RTP answer's games", slug)
	return nil
}

// TestRTPChoicePushedToAggregator (plan Task 10.6): saving the owner's per-game choices asks the aggregator for each
// one not in force yet, once, and records what it applied; the page lists every game with its certified variants.
func TestRTPChoicePushedToAggregator(t *testing.T) {
	w := casinotest.NewWorld(t)
	agg := &counting{Aggregator: w.Agg, calls: map[string]int{}}
	w.Srv = w.Serve(&casino.Service{Pool: w.Pool, Aggregator: agg, Provider: "fake", Now: w.Clock.Now}, w.Wal)
	owner := w.As(w.Owner)
	r := owner.Do(http.MethodPut, "/api/office/rtp", rtpBody(map[string]int{"bulldog-bonanza": 9_200, "mega-bone": 9_400, "red-vault": 9_600}), "")
	if r.Status != http.StatusOK {
		t.Fatalf("PUT /api/office/rtp: %d %s", r.Status, r.Raw)
	}
	if agg.calls["fake-bulldog-bonanza"] != 1 || agg.calls["fake-mega-bone"] != 1 || len(agg.calls) != 2 {
		t.Errorf("RTP changes asked for: %v, want one each for bulldog-bonanza and mega-bone (red-vault's 96 %% is in force)", agg.calls)
	}
	if g := rtpGame(t, r.Body, "bulldog-bonanza"); casinotest.Num(g["rtpBP"]) != 9_200 || g["editable"] != true {
		t.Errorf("bulldog-bonanza after the save: %v, want 9200 in force, editable", g)
	}
	if n := w.Count(`SELECT count(*) FROM games WHERE (slug = 'bulldog-bonanza' AND rtp_bp = 9200) OR (slug = 'mega-bone' AND rtp_bp = 9400)`); n != 2 {
		t.Error("the applied RTPs aren't recorded on the games")
	}
	games, _ := w.Agg.Catalog(context.Background())
	for _, g := range games {
		if g.ID == "fake-mega-bone" && g.RTPBP != 9_400 {
			t.Errorf("the aggregator has mega-bone at %d, want 9400", g.RTPBP)
		}
	}
	if r := owner.Do(http.MethodPut, "/api/office/rtp", rtpBody(map[string]int{"bulldog-bonanza": 9_200, "mega-bone": 9_400}), ""); r.Status != http.StatusOK {
		t.Fatalf("the same save again: %d %s", r.Status, r.Raw)
	}
	if len(agg.calls) != 2 || agg.calls["fake-bulldog-bonanza"] != 1 {
		t.Errorf("saving again asked again: %v", agg.calls)
	}
	got := owner.Do(http.MethodGet, "/api/office/rtp", nil, "")
	g := rtpGame(t, got.Body, "red-cap-riches")
	if got.Status != http.StatusOK || g["title"] != "Red Cap Riches" || casinotest.Num(g["rtpBP"]) != 9_600 || len(g["variants"].([]any)) != 3 {
		t.Errorf("GET /api/office/rtp: %d, red-cap-riches %v", got.Status, g)
	}
	if casinotest.Num(got.Body["floorBP"]) != 9_000 {
		t.Errorf("the guardrails aren't in the answer: %s", got.Raw)
	}
}

// TestRTPUnsupportedShownReadOnly (plan Task 10.6): a game whose RTP the aggregator can't change shows read-only, and
// the owner can't change it from then on.
func TestRTPUnsupportedShownReadOnly(t *testing.T) {
	w := casinotest.NewWorld(t)
	owner := w.As(w.Owner)
	r := owner.Do(http.MethodPut, "/api/office/rtp", rtpBody(map[string]int{"bulldog-bonanza": 9_400}), "")
	if r.Status != http.StatusOK || rtpGame(t, r.Body, "bulldog-bonanza")["editable"] != true {
		t.Fatalf("a supported change: %d %s", r.Status, r.Raw)
	}
	w.Agg.NoRTP = true
	r = owner.Do(http.MethodPut, "/api/office/rtp", rtpBody(map[string]int{"bulldog-bonanza": 9_200}), "")
	g := rtpGame(t, r.Body, "bulldog-bonanza")
	if r.Status != http.StatusOK || g["editable"] != false || casinotest.Num(g["rtpBP"]) != 9_400 {
		t.Errorf("an unsupported change: %d, game %v; want saved, the game read-only at 9400", r.Status, g)
	}
	if g := rtpGame(t, owner.Do(http.MethodGet, "/api/office/rtp", nil, "").Body, "bulldog-bonanza"); g["editable"] != false {
		t.Errorf("GET after: %v, want read-only", g)
	}
	r = owner.Do(http.MethodPut, "/api/office/rtp", rtpBody(map[string]int{"bulldog-bonanza": 9_600}), "")
	if r.Status != http.StatusBadRequest || r.Code() != "VALIDATION" {
		t.Errorf("changing a read-only game: %d %s, want 400 VALIDATION", r.Status, r.Raw)
	}
	if r := owner.Do(http.MethodPut, "/api/office/rtp", rtpBody(map[string]int{"bulldog-bonanza": 9_200}), ""); r.Status != http.StatusOK {
		t.Errorf("saving again with the read-only game's choice unchanged: %d %s, want 200", r.Status, r.Raw)
	}
}

// TestRTPOnlyCertifiedVariants (plan Task 10.6): a choice that isn't one of the game's certified variants, or names no
// game, is refused, and nothing is saved or asked for.
// TestRTPTargetPushedToGamesWithoutAChoice (Session 22): the network target goes to every game without the owner's own
// choice, as its certified variant nearest the target; a game with a choice keeps it, a read-only one isn't asked.
func TestRTPTargetPushedToGamesWithoutAChoice(t *testing.T) {
	w := casinotest.NewWorld(t)
	agg := &counting{Aggregator: w.Agg, calls: map[string]int{}}
	w.Srv = w.Serve(&casino.Service{Pool: w.Pool, Aggregator: agg, Provider: "fake", Now: w.Clock.Now}, w.Wal)
	body := rtpBody(map[string]int{"bulldog-bonanza": 9_200})
	body["targetBP"] = 9_450 // of 92, 94 and 96 %, 94 is nearest
	r := w.As(w.Owner).Do(http.MethodPut, "/api/office/rtp", body, "")
	if r.Status != http.StatusOK {
		t.Fatalf("PUT /api/office/rtp: %d %s", r.Status, r.Raw)
	}
	for slug, bp := range map[string]int64{"bulldog-bonanza": 9_200, "red-cap-riches": 9_400, "crash-kennel": 9_400, "blackjack-vip": 9_730} {
		if g := rtpGame(t, r.Body, slug); casinotest.Num(g["rtpBP"]) != bp {
			t.Errorf("%s after the save: %v, want %d in force", slug, g, bp)
		}
	}
	if agg.calls["fake-bulldog-bonanza"] != 1 || agg.calls["fake-red-cap-riches"] != 1 || agg.calls["fake-blackjack-vip"] != 0 {
		t.Errorf("RTP changes asked for: %v, want the choice, the target for the others, none for live tables", agg.calls)
	}
}

// lockWatch is an aggregator that notes whether, when asked for an RTP, the owner's save isn't committed yet (another
// connection doesn't see the choice): it would still hold the settings locked.
type lockWatch struct {
	casino.Aggregator
	pool   *pgxpool.Pool
	locked atomic.Bool
}

func (l *lockWatch) SetRTP(ctx context.Context, gameID string, rtpBP int) error {
	tx, err := l.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var seen bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM settings WHERE key = 'rtp' AND value->'overrides'->>'bulldog-bonanza' = '9200')`).Scan(&seen); err != nil || !seen {
		l.locked.Store(true)
	}
	return l.Aggregator.SetRTP(ctx, gameID, rtpBP)
}

// TestRTPPushedAfterTheSaveCommits (Session 22): the aggregator is asked once the save has committed, so a slow one
// (5 s a game) never holds the settings locked against other saves.
func TestRTPPushedAfterTheSaveCommits(t *testing.T) {
	w := casinotest.NewWorld(t)
	agg := &lockWatch{Aggregator: w.Agg, pool: w.Super}
	w.Srv = w.Serve(&casino.Service{Pool: w.Pool, Aggregator: agg, Provider: "fake", Now: w.Clock.Now}, w.Wal)
	r := w.As(w.Owner).Do(http.MethodPut, "/api/office/rtp", rtpBody(map[string]int{"bulldog-bonanza": 9_200}), "")
	if r.Status != http.StatusOK || casinotest.Num(rtpGame(t, r.Body, "bulldog-bonanza")["rtpBP"]) != 9_200 {
		t.Fatalf("PUT /api/office/rtp: %d %s", r.Status, r.Raw)
	}
	if agg.locked.Load() {
		t.Error("the aggregator was asked while the save still held the settings locked")
	}
}

func TestRTPOnlyCertifiedVariants(t *testing.T) {
	w := casinotest.NewWorld(t)
	agg := &counting{Aggregator: w.Agg, calls: map[string]int{}}
	w.Srv = w.Serve(&casino.Service{Pool: w.Pool, Aggregator: agg, Provider: "fake", Now: w.Clock.Now}, w.Wal)
	owner := w.As(w.Owner)
	for _, bad := range []map[string]int{{"bulldog-bonanza": 9_500}, {"no-such-game": 9_600}, {"bulldog-bonanza": 9_200, "mega-bone": 9_300}} {
		r := owner.Do(http.MethodPut, "/api/office/rtp", rtpBody(bad), "")
		details, _ := r.Body["details"].(map[string]any)
		if fields, _ := details["fields"].(map[string]any); r.Status != http.StatusBadRequest || r.Code() != "VALIDATION" || fields["rtp.overrides"] == nil {
			t.Errorf("%v: %d %s, want 400 VALIDATION on rtp.overrides", bad, r.Status, r.Raw)
		}
	}
	if len(agg.calls) != 0 {
		t.Errorf("refused saves asked the aggregator: %v", agg.calls)
	}
	if n := w.Count(`SELECT count(*) FROM games WHERE rtp_bp <> 9600 AND kind <> 'live'`); n != 0 {
		t.Errorf("%d games changed by refused saves", n)
	}
	if r := w.As(w.Admin).Do(http.MethodGet, "/api/office/rtp", nil, ""); r.Status != http.StatusForbidden {
		t.Errorf("an admin reading the RTP page: %d, want 403", r.Status)
	}
}
