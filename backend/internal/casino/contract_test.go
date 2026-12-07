//go:build integration

package casino_test

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/casino"
	"soussabet/backend/internal/casino/casinotest"
)

// TestCasinoAnswersMatchContract (Task 10.8): every casino route answers as openapi.yaml says, refusals included.
func TestCasinoAnswersMatchContract(t *testing.T) {
	doc := authtest.Contract(t, "../../api/openapi.yaml")
	w := casinotest.NewWorld(t)
	c := func(method, path string, r authtest.Reply) { t.Helper(); authtest.Check(t, doc, method, path, r) }
	visitor, yassine, owner, admin := w.Anon(), w.As(w.Yassine), w.As(w.Owner), w.As(w.Admin)
	launch := func(b *authtest.Browser, slug, mode string) authtest.Reply {
		return b.Do(http.MethodPost, "/api/games/"+slug+"/launch", map[string]any{"mode": mode, "language": "fr"}, "")
	}

	c("GET", "/games", visitor.Do(http.MethodGet, "/api/games", nil, ""))
	c("GET", "/games", visitor.Do(http.MethodGet, "/api/games?limit=2", nil, ""))
	c("GET", "/games", visitor.Do(http.MethodGet, "/api/games?kind=live&category=blackjack", nil, ""))
	c("GET", "/games", visitor.Do(http.MethodGet, "/api/games?kind=bingo", nil, ""))
	c("GET", "/games/{slug}", visitor.Do(http.MethodGet, "/api/games/blackjack-vip", nil, ""))
	c("GET", "/games/{slug}", visitor.Do(http.MethodGet, "/api/games/no-such-game", nil, ""))

	c("POST", "/games/{slug}/launch", launch(yassine, "bulldog-bonanza", "demo"))
	c("POST", "/games/{slug}/launch", launch(visitor, "bulldog-bonanza", "demo"))
	c("GET", "/me/demo-balance", yassine.Do(http.MethodGet, "/api/me/demo-balance", nil, ""))
	c("GET", "/me/demo-balance", visitor.Do(http.MethodGet, "/api/me/demo-balance", nil, ""))
	c("GET", "/me/demo-balance", admin.Do(http.MethodGet, "/api/me/demo-balance", nil, ""))
	// Wins take the play money past the day's 100 TND: both answers still match the contract.
	w.Exec(`INSERT INTO demo_wallets (player_id, day, balance) VALUES ($1, $2, 150000)`, w.Yassine.ID, casino.Today(w.Clock.Now()))
	c("GET", "/me/demo-balance", yassine.Do(http.MethodGet, "/api/me/demo-balance", nil, ""))
	c("POST", "/games/{slug}/launch", launch(yassine, "bulldog-bonanza", "demo"))

	// The weekly jackpot (piece 3): the banner, the owner's weeks (a past one won) and saves, refusals included.
	saveWeek := func(total, pct int64) authtest.Reply {
		return owner.Do(http.MethodPost, "/api/office/jackpot", map[string]any{"totalMillimes": total, "minorPercent": pct}, uuid.NewString())
	}
	past := w.Clock.Now().Add(-9 * 24 * time.Hour)
	w.Exec(`INSERT INTO jackpot_drops (tier, amount, starts_at, ends_at, drop_at, set_by, won_by, game_id, won_at)
		SELECT 'minor', 1000, $1::timestamptz, $1::timestamptz + interval '7 days', $1, $2, $3, id, $1 FROM games WHERE slug = 'bulldog-bonanza'`, past, w.Owner.ID, w.Yassine.ID)
	c("GET", "/office/jackpot", owner.Do(http.MethodGet, "/api/office/jackpot", nil, ""))
	c("POST", "/office/jackpot", owner.Do(http.MethodPost, "/api/office/jackpot", map[string]any{"totalMillimes": 10_000_000, "minorPercent": 25, "stakeShareBP": 100}, uuid.NewString()))
	c("POST", "/office/jackpot", saveWeek(1_000, 50))
	c("POST", "/office/jackpot", saveWeek(1_000, 50))
	c("POST", "/office/jackpot", saveWeek(1_000, 0))
	c("GET", "/office/jackpot", owner.Do(http.MethodGet, "/api/office/jackpot", nil, ""))
	c("GET", "/office/jackpot", admin.Do(http.MethodGet, "/api/office/jackpot", nil, ""))
	// The running week's Major won (piece B), so the banner names a winner.
	w.Exec(`UPDATE jackpot_drops SET won_by = $1, game_id = (SELECT id FROM games WHERE slug = 'bulldog-bonanza'), won_at = $2, paid = amount
		WHERE tier = 'major' AND won_at IS NULL AND starts_at <= $2`, w.Yassine.ID, w.Clock.Now())
	c("GET", "/casino/jackpot", visitor.Do(http.MethodGet, "/api/casino/jackpot", nil, ""))

	// Piece 4: the most-played row (empty, then played), players' returns with their flags, a player's games.
	c("GET", "/games/top", visitor.Do(http.MethodGet, "/api/games/top", nil, ""))
	c("PUT", "/office/rtp/player-flags", owner.Do(http.MethodPut, "/api/office/rtp/player-flags", map[string]any{"playerMinBP": 8_000, "playerMaxBP": 15_000}, ""))
	c("PUT", "/office/rtp/player-flags", owner.Do(http.MethodPut, "/api/office/rtp/player-flags", map[string]any{"playerMinBP": 9_000, "playerMaxBP": 1}, ""))
	c("GET", "/office/rtp/players", owner.Do(http.MethodGet, "/api/office/rtp/players?days=14", nil, ""))
	c("GET", "/office/rtp/players", admin.Do(http.MethodGet, "/api/office/rtp/players", nil, ""))
	c("GET", "/office/rtp/players/{id}", owner.Do(http.MethodGet, "/api/office/rtp/players/PL-404", nil, ""))

	c("POST", "/games/{slug}/launch", launch(yassine, "bulldog-bonanza", "real"))
	c("POST", "/games/{slug}/launch", launch(visitor, "bulldog-bonanza", "real"))
	c("POST", "/games/{slug}/launch", launch(admin, "bulldog-bonanza", "real"))
	c("POST", "/games/{slug}/launch", launch(yassine, "bulldog-bonanza", "jackpot"))
	c("POST", "/games/{slug}/launch", launch(yassine, "no-such-game", "real"))
	w.Agg.Err = errors.New("down")
	c("POST", "/games/{slug}/launch", launch(yassine, "bulldog-bonanza", "real"))
	w.Agg.Err = nil
	w.Exec(`INSERT INTO safer_settings (player_id, break_until) VALUES ($1, $2)`, w.Nour.ID, w.Clock.Now().Add(24*time.Hour))
	c("POST", "/games/{slug}/launch", launch(w.As(w.Nour), "bulldog-bonanza", "real"))

	fund(w, w.Yassine, 60_000)
	crash := sitAt(w, w.Yassine, "crash-kennel")
	crash.round("r-1", 5_000, 9_250, func(cb *casino.Callback) { cb.CashedOutCenti, cb.CrashedCenti = 185, 240 })
	sitAt(w, w.Yassine, "bulldog-bonanza").round("r-2", 2_000, 0)
	c("GET", "/me/game-rounds", yassine.Do(http.MethodGet, "/api/me/game-rounds", nil, ""))
	c("GET", "/me/game-rounds", yassine.Do(http.MethodGet, "/api/me/game-rounds?limit=1", nil, ""))
	c("GET", "/me/game-rounds", yassine.Do(http.MethodGet, "/api/me/game-rounds?type=slots&type=jackpot", nil, ""))
	c("GET", "/me/game-rounds", yassine.Do(http.MethodGet, "/api/me/game-rounds?type=bingo", nil, ""))
	c("GET", "/games/top", visitor.Do(http.MethodGet, "/api/games/top", nil, ""))
	c("GET", "/office/rtp/players", owner.Do(http.MethodGet, "/api/office/rtp/players?days=30", nil, ""))
	c("GET", "/office/rtp/players/{id}", owner.Do(http.MethodGet, "/api/office/rtp/players/"+w.Yassine.PublicID+"?days=90", nil, ""))
	c("GET", "/office/rtp", owner.Do(http.MethodGet, "/api/office/rtp", nil, ""))
	c("GET", "/me/game-rounds", visitor.Do(http.MethodGet, "/api/me/game-rounds", nil, ""))
	c("GET", "/me/game-rounds", owner.Do(http.MethodGet, "/api/me/game-rounds", nil, ""))

	// A loss limit set below today's loss (2.750): a real launch is 409 LIMIT_REACHED; a demo launch still opens.
	sitAt(w, w.Yassine, "bulldog-bonanza").round("r-3", 5_000, 0)
	w.Exec(`INSERT INTO safer_settings (player_id, loss_limit_period, loss_limit) VALUES ($1, 'day', 1000)`, w.Yassine.ID)
	c("POST", "/games/{slug}/launch", launch(yassine, "bulldog-bonanza", "real"))
	c("POST", "/games/{slug}/launch", launch(yassine, "bulldog-bonanza", "demo"))

	c("GET", "/office/rtp", owner.Do(http.MethodGet, "/api/office/rtp", nil, ""))
	c("PUT", "/office/rtp", owner.Do(http.MethodPut, "/api/office/rtp", rtpBody(map[string]int{"bulldog-bonanza": 9_400}), ""))
	c("PUT", "/office/rtp", owner.Do(http.MethodPut, "/api/office/rtp", rtpBody(map[string]int{"bulldog-bonanza": 9_500}), ""))
}
