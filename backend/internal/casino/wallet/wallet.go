// Package wallet is the casino's seamless wallet (spec §5.13): the aggregator calls it to authenticate a launch,
// read the balance, debit a stake, credit a win and roll a debit back, and each of its transaction IDs is applied
// exactly once.
package wallet

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/casino"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/office"
)

// maxBody: a wallet call is a few hundred bytes.
const maxBody = 16 << 10

// Service serves the aggregator's wallet callbacks on the hooks host. Aggregator verifies and reads them; nil until
// O4 picks one (production), when there are no callbacks.
type Service struct {
	Pool       *pgxpool.Pool
	Aggregator casino.Aggregator
	Provider   string
	Dev        bool // serve the fake's dev game page (never in production)
	Now        func() time.Time
}

// Hooks registers the wallet callbacks on mux, the hooks host's own (no session); none without an aggregator.
func (s *Service) Hooks(mux *http.ServeMux) {
	if s.Aggregator != nil {
		mux.HandleFunc("POST /hooks/casino/{provider}/{op}", s.callback)
	}
}

// answer is what every successful call returns; authenticate also names the player and the currency.
type answer struct {
	Player          string         `json:"player,omitempty"`
	Currency        string         `json:"currency,omitempty"`
	BalanceMillimes money.Millimes `json:"balanceMillimes"`
}

// callback verifies a wallet call (signature and timestamp first, then its shape) and applies it.
func (s *Service) callback(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("provider") != s.Provider {
		httpx.WriteProblem(w, http.StatusNotFound, "NOT_FOUND", "Not found.", nil)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		httpx.WriteProblem(w, http.StatusRequestEntityTooLarge, "VALIDATION", "The request body is too large.", nil)
		return
	}
	c, err := s.Aggregator.ParseCallback(r, body)
	switch {
	case errors.Is(err, casino.ErrBadSignature):
		httpx.WriteProblem(w, http.StatusUnauthorized, "UNAUTHENTICATED", "The signature doesn't verify.", nil)
		return
	case err != nil || c.Op != r.PathValue("op"):
		httpx.WriteProblem(w, http.StatusBadRequest, "VALIDATION", "The call isn't one this wallet reads.", nil)
		return
	}
	a, err := s.apply(r.Context(), c)
	if p, ok := errors.AsType[httpx.Problem](err); ok {
		httpx.WriteProblem(w, p.Status, p.Code, p.Message, p.Details)
		return
	}
	if err != nil {
		internal(w, r, err)
		return
	}
	office.WriteJSON(w, a)
}

// errNoSession: the token names no game session (or no unused launch); apply answers it as errToken. A plain error,
// so errors.Is can match it (an httpx.Problem holding a map can't be compared).
var errNoSession = errors.New("wallet: the token names no game session")

var errToken = httpx.Problem{Status: http.StatusUnauthorized, Code: "UNAUTHENTICATED", Message: "The game session isn't valid.",
	Details: map[string]any{"reason": "TOKEN_INVALID"}}

// authenticate takes a launch token once, within its 5 minutes, for its own game, and names its player with the
// balance it plays on: cash and bonus, or the play money for a demo launch.
func (s *Service) authenticate(ctx context.Context, c casino.Callback) (answer, error) {
	hash := sha256.Sum256([]byte(c.Token))
	q := New(s.Pool)
	who, err := q.Authenticate(ctx, AuthenticateParams{Now: s.Now(), TokenHash: hash[:], Provider: s.Provider, GameID: c.GameID})
	if errors.Is(err, pgx.ErrNoRows) {
		return answer{}, errNoSession
	}
	if err != nil {
		return answer{}, err
	}
	var a answer
	if who.Demo {
		a, err = s.demoBalance(ctx, s.Pool, who.PlayerID)
	} else {
		a, _, err = balanceOf(ctx, q, who.PlayerID)
	}
	a.Player, a.Currency = who.PublicID, "TND"
	return a, err
}

func internal(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "casino wallet", "error", err.Error())
	httpx.WriteProblem(w, http.StatusInternalServerError, "INTERNAL", "Something went wrong. Please try again.", nil)
}
