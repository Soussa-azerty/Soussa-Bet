// Package counter is the shop counter (spec §5.6, §5.7, §8.3): an admin's dashboard and players, top-ups, cash-outs
// confirmed by an SMS code, and cash-out codes. Every route acts for the signed-in admin on its own players only;
// anyone else's answers 404. Money routes need an Idempotency-Key; the money rules are package cashout's.
package counter

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/cashout"
	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/idem"
)

// Service serves the counter routes.
type Service struct {
	Pool    *pgxpool.Pool
	Keys    *crypto.Keyring // opens players' mobiles, to show them masked
	Cashout *cashout.Codes
	// Side commits what must outlive a request's transaction (code attempts, the brute-force count) while that
	// transaction holds a Pool connection: a separate pool, so a request never waits on Pool for a second one.
	Side *pgxpool.Pool
	Now  func() time.Time // the cashback a cash-out would cancel is counted at this instant
}

// Routes registers the counter routes on mux, the shared API mux (auth.Service.Handler wraps it).
func (s *Service) Routes(mux *http.ServeMux) {
	admin := auth.RequireRole(accounts.Admin)
	mux.Handle("GET /api/office/counter", admin(http.HandlerFunc(s.dashboard)))
	mux.Handle("GET /api/office/counter/players", admin(http.HandlerFunc(s.players)))
	mux.Handle("GET /api/office/counter/players/{id}", admin(http.HandlerFunc(s.player)))
	mux.Handle("GET /api/office/players", admin(http.HandlerFunc(s.playerList))) // POST (create) is office's
	mux.Handle("POST /api/office/counter/top-ups", admin(idem.Require(http.HandlerFunc(s.topUp))))
	mux.Handle("POST /api/office/counter/cash-outs", admin(idem.Require(http.HandlerFunc(s.cashOut))))
	mux.Handle("POST /api/office/counter/codes/check", admin(http.HandlerFunc(s.checkCode)))
	mux.Handle("POST /api/office/counter/codes/{ref}/pay", admin(idem.Require(http.HandlerFunc(s.payCode))))
	player := auth.RequireRole(accounts.Player)
	mux.Handle("POST /api/cash-out-codes", player(idem.Require(http.HandlerFunc(s.requestCode))))
	mux.Handle("GET /api/cash-out-codes/current", player(http.HandlerFunc(s.currentCode)))
	mux.Handle("POST /api/cash-out-codes/{ref}/resend", player(http.HandlerFunc(s.resendCode))) // moves no money
	mux.Handle("DELETE /api/cash-out-codes/{ref}", player(idem.Require(http.HandlerFunc(s.cancelCode))))
}

var errNotFound = httpx.Problem{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Not found."}

const timeFormat = time.RFC3339

func internal(w http.ResponseWriter, err error) {
	slog.Error("counter", "error", err.Error())
	httpx.WriteProblem(w, http.StatusInternalServerError, "INTERNAL", "Something went wrong. Please try again.", nil)
}
