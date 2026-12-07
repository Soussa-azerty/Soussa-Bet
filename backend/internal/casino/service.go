package casino

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/idem"
)

// Service serves the casino routes. Aggregator is the one games launch on, named Provider in its callback paths and
// in games.provider; nil until O4 picks one (production), when launches answer 503 and there are no callbacks.
type Service struct {
	Pool       *pgxpool.Pool
	Aggregator Aggregator
	Provider   string
	Now        func() time.Time

	banner bannerCache // GET /api/casino/jackpot's last answer
}

// Routes registers the lobby, game, launch, play-money balance and game-history routes on mux, the shared API mux (auth.Service.Handler wraps it).
func (s *Service) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/games", s.lobby)
	mux.HandleFunc("GET /api/games/top", s.topGames) // the most-played row (piece 4): a literal beats {slug}
	mux.HandleFunc("GET /api/games/{slug}", s.game)
	mux.HandleFunc("POST /api/games/{slug}/launch", s.launch)
	mux.Handle("GET /api/me/demo-balance", auth.RequireRole(accounts.Player)(http.HandlerFunc(s.demoBalance)))
	mux.Handle("GET /api/me/game-rounds", auth.RequireRole(accounts.Player)(http.HandlerFunc(s.rounds)))
	// The weekly jackpot (casino extras, piece 3): the lobby's banner for anyone, the weeks for the owner.
	owner := auth.RequireRole(accounts.Owner)
	mux.HandleFunc("GET /api/casino/jackpot", s.jackpotPool)
	mux.Handle("GET /api/office/jackpot", owner(http.HandlerFunc(s.jackpotWeeks)))
	mux.Handle("POST /api/office/jackpot", owner(idem.Require(http.HandlerFunc(s.setJackpot))))
	// Each player's real return, with the owner's flags (piece 4).
	mux.Handle("GET /api/office/rtp/players", owner(http.HandlerFunc(s.playerReturns)))
	mux.Handle("GET /api/office/rtp/players/{id}", owner(http.HandlerFunc(s.playerGameReturns)))
}
