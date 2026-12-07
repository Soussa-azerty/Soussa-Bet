// Package player is the player's own side of the account (spec §5.8, §5.10, §8.3): online sign-up under a counter
// of their choice, then their profile, verification, history and account pages. Every signed-in route acts for the
// signed-in player only.
package player

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/notify"
	"soussabet/backend/internal/otp"
	"soussabet/backend/internal/storage"
)

// Service serves the player routes.
type Service struct {
	Pool      *pgxpool.Pool
	Auth      *auth.Service // a new player's login, and the session sign-up opens
	Keys      *crypto.Keyring
	Codes     *otp.Codes
	SMS       notify.Outbox
	Turnstile auth.Turnstile
	Store     storage.Store    // proofs of address; nil in production until the R2 adapter lands (uploads answer 503)
	Now       func() time.Time // time.Now in production
}

// Routes registers the player routes on mux, the shared API mux (auth.Service.Handler wraps it).
func (s *Service) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/counters", s.counters)
	mux.HandleFunc("POST /api/signup/mobile-challenges", s.challenge)
	mux.HandleFunc("POST /api/signup/mobile-challenges/{id}/verify", s.verify)
	mux.HandleFunc("POST /api/signup", s.signup)
	player := auth.RequireRole(accounts.Player)
	mux.Handle("GET /api/me", player(http.HandlerFunc(s.getMe)))
	mux.Handle("PATCH /api/me", player(http.HandlerFunc(s.patchMe)))
	mux.Handle("GET /api/me/verification", player(http.HandlerFunc(s.getVerification)))
	mux.Handle("POST /api/me/verification/proof-of-address/upload-url", player(http.HandlerFunc(s.uploadURL)))
	mux.Handle("POST /api/me/verification/proof-of-address", player(http.HandlerFunc(s.submit)))
	mux.Handle("GET /api/wallet", player(http.HandlerFunc(s.getWallet)))
	mux.Handle("GET /api/wallet/movements", player(http.HandlerFunc(s.movements)))
	mux.Handle("GET /api/wallet/statement.csv", player(http.HandlerFunc(s.statement)))
	mux.Handle("GET /api/me/sessions", player(http.HandlerFunc(s.sessions)))
	mux.Handle("GET /api/me/notifications", player(http.HandlerFunc(s.notifications)))
	mux.Handle("PUT /api/me/notification-preferences", player(http.HandlerFunc(s.setPreferences)))
	mux.Handle("GET /api/me/favourites", player(http.HandlerFunc(s.favourites)))
	mux.Handle("PUT /api/me/favourites/{slug}", player(s.favourite(true)))
	mux.Handle("DELETE /api/me/favourites/{slug}", player(s.favourite(false)))
	reviewer := auth.RequireRole(accounts.Owner) // O7: the reviewer role is open; the owner by default
	mux.Handle("GET /api/office/verifications", reviewer(http.HandlerFunc(s.queue)))
	mux.Handle("POST /api/office/verifications/{id}/approve", reviewer(s.decide(true)))
	mux.Handle("POST /api/office/verifications/{id}/reject", reviewer(s.decide(false)))
}

func invalid(field, key string) httpx.Problem {
	return httpx.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Check the highlighted fields.",
		Details: map[string]any{"fields": map[string]string{field: key}}}
}

// fail answers err: a refusal as itself, anything else as a 500 that names nothing inside.
func fail(w http.ResponseWriter, err error) {
	var p httpx.Problem
	if errors.As(err, &p) {
		httpx.WriteProblem(w, p.Status, p.Code, p.Message, p.Details)
		return
	}
	slog.Error("player", "error", err.Error())
	httpx.WriteProblem(w, http.StatusInternalServerError, "INTERNAL", "Something went wrong. Please try again.", nil)
}
