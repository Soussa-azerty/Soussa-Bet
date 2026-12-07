package casino

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/office"
	"soussabet/backend/internal/safer"
	"soussabet/backend/internal/tunis"
)

const (
	launchTTL     = 5 * time.Minute // a launch token authenticates once, within this
	launchTimeout = 5 * time.Second // an aggregator slower than this is down for the player
	// DemoDaily is a player's play money for demo games per Tunis day (spec 2026-11-28 §2): no owner setting.
	DemoDaily money.Millimes = 100_000
)

var errNoAggregator = httpx.Problem{Status: http.StatusServiceUnavailable, Code: "PROVIDER_UNAVAILABLE",
	Message: "Games aren't available right now. Please try again later."}

var languages = []string{"en", "fr", "ar"}

type launchBody struct {
	Mode     string `json:"mode"`
	Language string `json:"language"`
}

// launch is POST /api/games/{slug}/launch {mode, language} → {url}: a single-use launch token the aggregator
// authenticates, for a player. Real money needs safer gambling to let the player play; demo plays on the player's
// play money (game_launches.demo, answered as demoBalanceMillimes), which moves no real money, so a break doesn't stop
// it. The aggregator always gets a real-mode launch: the wallet tells demo sessions apart. No Idempotency-Key:
// opening a game moves no money.
func (s *Service) launch(w http.ResponseWriter, r *http.Request) {
	var in launchBody
	if !office.ReadJSON(w, r, &in) {
		return
	}
	switch {
	case in.Mode != ModeReal && in.Mode != ModeDemo:
		invalid(w, "mode", "common.validation.range")
		return
	case !slices.Contains(languages, in.Language):
		invalid(w, "language", "common.validation.range")
		return
	}
	g, err := New(s.Pool).GameBySlug(r.Context(), r.PathValue("slug"))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		httpx.WriteProblem(w, http.StatusNotFound, "NOT_FOUND", "Not found.", nil)
		return
	case err != nil:
		internal(w, r, err)
		return
	}
	req := LaunchRequest{GameID: g.ProviderGameID, Mode: ModeReal, Language: in.Language, ReturnURL: "/games/" + g.Slug}
	auth.RequireRole(accounts.Player)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.launchFor(w, r, g, req, in.Mode == ModeDemo)
	})).ServeHTTP(w, r)
}

func (s *Service) launchFor(w http.ResponseWriter, r *http.Request, g GameRow, req LaunchRequest, demo bool) {
	if s.Aggregator == nil {
		writeProblem(w, errNoAggregator)
		return
	}
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	now := s.Now()
	if !demo {
		if err := safer.CheckAt(ctx, s.Pool, actor.AccountID, safer.CasinoDebit, 0, now); err != nil {
			if p, ok := errors.AsType[httpx.Problem](err); ok {
				writeProblem(w, p)
				return
			}
			internal(w, r, err)
			return
		}
	}
	token, hash := crypto.NewToken()
	if err := New(s.Pool).InsertLaunch(ctx, InsertLaunchParams{TokenHash: hash[:], PlayerID: actor.AccountID, GameID: g.ID,
		CreatedAt: now, ExpiresAt: now.Add(launchTTL), Demo: demo}); err != nil {
		internal(w, r, err)
		return
	}
	req.Token = token
	url, ok := s.open(w, r, req)
	if !ok {
		return
	}
	if !demo {
		office.WriteJSON(w, map[string]string{"url": url})
		return
	}
	balance, err := s.playMoney(ctx, actor.AccountID)
	if err != nil {
		internal(w, r, err)
		return
	}
	office.WriteJSON(w, map[string]any{"url": url, "demoBalanceMillimes": balance})
}

// demoBalance is GET /api/me/demo-balance → {balanceMillimes}: the player's play money today.
func (s *Service) demoBalance(w http.ResponseWriter, r *http.Request) {
	actor, _ := auth.ActorFrom(r.Context())
	balance, err := s.playMoney(r.Context(), actor.AccountID)
	if err != nil {
		internal(w, r, err)
		return
	}
	office.WriteJSON(w, map[string]int64{"balanceMillimes": balance})
}

func (s *Service) playMoney(ctx context.Context, player int64) (int64, error) {
	return New(s.Pool).DemoBalance(ctx, DemoBalanceParams{PlayerID: player, Day: Today(s.Now()), Daily: int64(DemoDaily)})
}

// Today is now's Tunis day, as the date columns take it.
func Today(now time.Time) time.Time {
	d := tunis.DayOf(now)
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC)
}

// open asks the aggregator for the game's URL; a failed, slow or missing aggregator is PROVIDER_UNAVAILABLE (written
// here, and ok is false).
func (s *Service) open(w http.ResponseWriter, r *http.Request, req LaunchRequest) (url string, ok bool) {
	if s.Aggregator == nil {
		writeProblem(w, errNoAggregator)
		return "", false
	}
	ctx, cancel := context.WithTimeout(r.Context(), launchTimeout)
	defer cancel()
	url, err := s.Aggregator.Launch(ctx, req)
	if err != nil {
		slog.WarnContext(r.Context(), "casino: launch", "game", req.GameID, "mode", req.Mode, "error", err.Error())
		writeProblem(w, errNoAggregator)
		return "", false
	}
	return url, true
}

func writeProblem(w http.ResponseWriter, p httpx.Problem) {
	httpx.WriteProblem(w, p.Status, p.Code, p.Message, p.Details)
}
