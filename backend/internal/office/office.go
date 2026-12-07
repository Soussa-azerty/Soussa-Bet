// Package office is the back office (spec §4, §8.3): the owner's reserve, money sent down and taken back the tree,
// funds requests, accounts, ledgers, reports and settings. Every handler acts for the signed-in actor; accounts
// outside the actor's subtree answer 404; money routes need an Idempotency-Key and every change is audited.
package office

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/idem"
)

// Auth is what the office needs from auth.Service: the staff second factor that money-moving owner actions ask for
// again, and a new account's mobile and password.
type Auth interface {
	VerifyTOTP(ctx context.Context, q auth.DBTX, accountID int64, code string) error
	SetLogin(ctx context.Context, tx pgx.Tx, accountID int64, mobile, password string, mustChange bool) error
	ChangePassword(ctx context.Context, tx pgx.Tx, accountID int64, current, next string) error
}

// Service serves the office routes.
type Service struct {
	Pool  *pgxpool.Pool
	Auth  Auth
	Keys  *crypto.Keyring // seals a player's date of birth and email
	Games RTPGames        // the RTP page's games (casino.RTP); nil: the page is network-wide only
}

// Routes registers the office routes on mux, the shared API mux (auth.Service.Handler wraps it).
func (s *Service) Routes(mux *http.ServeMux) {
	owner := auth.RequireRole(accounts.Owner)
	senders := auth.RequireRole(accounts.Owner, accounts.SuperAdmin) // send, take back, answer requests (spec §4)
	askers := auth.RequireRole(accounts.SuperAdmin, accounts.Admin)  // ask the level above
	money := func(h http.HandlerFunc) http.Handler { return idem.Require(h) }

	mux.Handle("POST /api/office/reserve/additions", owner(money(s.addFunds)))
	mux.Handle("GET /api/office/send-context", senders(http.HandlerFunc(s.sendContext)))
	mux.Handle("GET /api/office/recipients", senders(http.HandlerFunc(s.recipients)))
	mux.Handle("POST /api/office/transfers", senders(money(s.send)))
	mux.Handle("POST /api/office/transfers/take-back", senders(money(s.takeBack)))
	mux.Handle("POST /api/office/funds-requests", askers(http.HandlerFunc(s.ask)))
	mux.Handle("POST /api/office/funds-requests/{ref}/fill", senders(money(s.fill)))
	mux.Handle("POST /api/office/funds-requests/{ref}/decline", senders(http.HandlerFunc(s.decline)))
	// Each level creates the level directly below it; opening funds or a first top-up can come with it.
	mux.Handle("POST /api/office/super-admins", owner(money(s.createSuperAdmin)))
	mux.Handle("POST /api/office/admins", auth.RequireRole(accounts.SuperAdmin)(money(s.createAdmin)))
	mux.Handle("POST /api/office/players", auth.RequireRole(accounts.Admin)(money(s.createPlayer)))
	mux.Handle("GET /api/office/network", senders(http.HandlerFunc(s.network)))
	mux.Handle("GET /api/office/accounts", senders(http.HandlerFunc(s.listAccounts)))
	mux.Handle("GET /api/office/accounts/{id}", senders(http.HandlerFunc(s.account)))
	mux.Handle("POST /api/office/accounts/{id}/sign-out", senders(http.HandlerFunc(s.signOut)))
	mux.Handle("POST /api/office/accounts/{id}/pause", senders(s.setStatus("paused", "account.pause")))
	mux.Handle("POST /api/office/accounts/{id}/resume", senders(s.setStatus("active", "account.resume")))
	staff := auth.RequireRole(accounts.Owner, accounts.SuperAdmin, accounts.Admin) // ledger: network, region, counter
	mux.Handle("GET /api/office/ledger", staff(http.HandlerFunc(s.ledger)))
	mux.Handle("GET /api/office/ledger.csv", staff(http.HandlerFunc(s.ledgerCSV)))
	mux.Handle("GET /api/office/settings", owner(http.HandlerFunc(s.getSettings)))
	mux.Handle("PUT /api/office/settings", owner(http.HandlerFunc(s.putSettings)))
	mux.Handle("GET /api/office/rtp", owner(http.HandlerFunc(s.getRTP)))
	mux.Handle("PUT /api/office/rtp", owner(http.HandlerFunc(s.putRTP)))
	mux.Handle("PUT /api/office/rtp/player-flags", owner(http.HandlerFunc(s.putPlayerFlags)))
	mux.Handle("POST /api/office/me/password", owner(http.HandlerFunc(s.myPassword)))
}

// problem is a refusal a handler returns from inside a transaction: the transaction rolls back, nothing is
// stored against the Idempotency-Key, and this answer goes out.
type problem struct {
	status  int
	code    string
	message string
	details any
}

func (p problem) Error() string { return p.code }

var errNotFound = problem{http.StatusNotFound, "NOT_FOUND", "Not found.", nil}

// txFunc does a handler's work in tx and returns its answer.
type txFunc func(tx pgx.Tx) (status int, body any, err error)

func run(fn txFunc, tx pgx.Tx) (int, []byte, error) {
	status, body, err := fn(tx)
	if err != nil {
		return 0, nil, err
	}
	out, err := json.Marshal(body)
	return status, out, err
}

// inTx runs fn in one transaction behind the request's Idempotency-Key: the money change and the stored answer
// commit together, and a repeat with the same key gets the same answer.
func (s *Service) inTx(w http.ResponseWriter, r *http.Request, fn txFunc) {
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	req, _ := idem.FromContext(ctx)
	var status int
	var out []byte
	err := db.WithTx(ctx, s.Pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		var txErr error
		status, out, txErr = idem.Do(ctx, tx, actor.AccountID, req.Key, req.Hash, func() (int, []byte, error) { return run(fn, tx) })
		return txErr
	})
	reply(w, status, out, err)
}

// plainTx runs fn in one transaction, for changes that move no money (no Idempotency-Key).
func (s *Service) plainTx(w http.ResponseWriter, r *http.Request, fn txFunc) {
	var status int
	var out []byte
	err := db.WithTx(r.Context(), s.Pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		var txErr error
		status, out, txErr = run(fn, tx)
		return txErr
	})
	reply(w, status, out, err)
}

func reply(w http.ResponseWriter, status int, out []byte, err error) {
	var p problem
	var hp httpx.Problem // refusals from the packages office and counter share (cashout)
	switch {
	case errors.As(err, &p):
		httpx.WriteProblem(w, p.status, p.code, p.message, p.details)
	case errors.As(err, &hp):
		httpx.WriteProblem(w, hp.Status, hp.Code, hp.Message, hp.Details)
	case err != nil && idem.WriteError(w, err):
	case err != nil:
		internal(w, err)
	default:
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		_, _ = w.Write(out)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	out, err := json.Marshal(v)
	reply(w, http.StatusOK, out, err)
}

// readJSON decodes strictly: an unknown field (an ID number, say) is refused, not ignored.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(r.Body); err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "VALIDATION", "The request body couldn't be read.", nil)
		return false
	}
	dec := json.NewDecoder(&buf)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "VALIDATION", "The request isn't valid.", nil)
		return false
	}
	return true
}

func invalid(field, key string) problem {
	return problem{http.StatusBadRequest, "VALIDATION", "Check the highlighted fields.", map[string]any{"fields": map[string]string{field: key}}}
}

// InTx, PlainTx, ReadJSON, WriteJSON and Invalid serve the counter's routes (package counter) the way office
// serves its own: same transactions, Idempotency-Key handling, strict bodies and error answers.
func InTx(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, fn func(pgx.Tx) (int, any, error)) {
	(&Service{Pool: pool}).inTx(w, r, fn)
}

func PlainTx(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, fn func(pgx.Tx) (int, any, error)) {
	(&Service{Pool: pool}).plainTx(w, r, fn)
}

func ReadJSON(w http.ResponseWriter, r *http.Request, v any) bool { return readJSON(w, r, v) }

func WriteJSON(w http.ResponseWriter, v any) { writeJSON(w, v) }

func Invalid(field, key string) error { return invalid(field, key) }

// Reply answers as InTx does: a refusal's problem, or status and body (a stored answer, say).
func Reply(w http.ResponseWriter, status int, out []byte, err error) { reply(w, status, out, err) }

func internal(w http.ResponseWriter, err error) {
	slog.Error("office", "error", err.Error())
	httpx.WriteProblem(w, http.StatusInternalServerError, "INTERNAL", "Something went wrong. Please try again.", nil)
}
