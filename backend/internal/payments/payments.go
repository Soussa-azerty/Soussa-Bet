package payments

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/idem"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/office"
	"soussabet/backend/internal/promos"
	"soussabet/backend/internal/safer"
)

// Deliverer makes a provider's signed webhook for an event: the fake's, which the dev pay page sends.
type Deliverer interface {
	Delivery(ev Event, signedAt time.Time) *http.Request
}

// Service serves the payment routes. Gateway is the provider new payments go to, named Provider in its webhook path
// and in payments.provider; nil until O5 picks one (production), when payments answer 503 and there's no webhook.
// Dev, when set, serves the fake's hosted page (dev only).
type Service struct {
	Pool     *pgxpool.Pool
	Gateway  Gateway
	Provider string
	Dev      Deliverer
	Now      func() time.Time
}

var errNoProvider = httpx.Problem{Status: http.StatusServiceUnavailable, Code: "PROVIDER_UNAVAILABLE",
	Message: "Online payments aren't available right now. Please try again later."}

// depositMethods are the ways to pay in (spec §5.14); withdrawals take card, mobile and bank only.
var depositMethods = map[string]bool{"card": true, "mobile": true, "bank": true, "eWallet": true, "voucher": true}

// Routes registers the player and owner routes on mux, the shared API mux (auth.Service.Handler wraps it), and the
// fake's hosted page when Dev is set.
func (s *Service) Routes(mux *http.ServeMux) {
	player := auth.RequireRole(accounts.Player)
	mux.Handle("POST /api/deposits", player(idem.Require(http.HandlerFunc(s.createDeposit))))
	mux.Handle("GET /api/deposits/{ref}", player(http.HandlerFunc(s.getDeposit)))
	mux.Handle("POST /api/withdrawals", player(idem.Require(http.HandlerFunc(s.createWithdrawal))))
	owner := auth.RequireRole(accounts.Owner)
	mux.Handle("GET /api/office/payments", owner(http.HandlerFunc(s.queue)))
	mux.Handle("POST /api/office/withdrawals/{ref}/paid", owner(idem.Require(s.byOwner(true))))
	mux.Handle("POST /api/office/withdrawals/{ref}/failed", owner(idem.Require(s.byOwner(false))))
	if s.Dev != nil {
		mux.Handle("GET /api/dev/pay/{ref}", player(http.HandlerFunc(s.devPage)))
		mux.Handle("POST /api/dev/pay/{ref}", player(http.HandlerFunc(s.devPay)))
	}
}

// Hooks registers the provider's callbacks on mux, the hooks host's own (no session); none without a provider.
func (s *Service) Hooks(mux *http.ServeMux) {
	if s.Gateway != nil {
		mux.HandleFunc("POST /hooks/payments/{provider}", s.webhook)
	}
}

type depositBody struct {
	Method         string         `json:"method"`
	AmountMillimes money.Millimes `json:"amountMillimes"`
	BonusCode      string         `json:"bonusCode"`
}

type deposit struct {
	Ref            string         `json:"ref"`
	Status         string         `json:"status"`
	Method         string         `json:"method"`
	AmountMillimes money.Millimes `json:"amountMillimes"`
	RedirectURL    *string        `json:"redirectUrl"`
	CreatedAt      time.Time      `json:"createdAt"`
}

// createDeposit opens a deposit (spec §5.14): the provider's page takes the money and its verified webhook credits
// it; nothing here moves money. No deposit limit (Decided), only the provider's own range.
func (s *Service) createDeposit(w http.ResponseWriter, r *http.Request) {
	if s.Gateway == nil {
		httpx.WriteProblem(w, errNoProvider.Status, errNoProvider.Code, errNoProvider.Message, nil)
		return
	}
	var in depositBody
	if !office.ReadJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	office.InTx(w, r, s.Pool, func(tx pgx.Tx) (int, any, error) {
		switch {
		case !depositMethods[in.Method]:
			return 0, nil, office.Invalid("method", "common.validation.required")
		case in.AmountMillimes <= 0:
			return 0, nil, office.Invalid("amountMillimes", "common.validation.amount")
		}
		if err := safer.CheckAt(ctx, tx, actor.AccountID, safer.Deposit, in.AmountMillimes, s.Now()); err != nil {
			return 0, nil, err
		}
		// A bonus code is checked now, for Deposit to show, and applied when the deposit is credited (spec §5.11).
		var code *int64
		if strings.TrimSpace(in.BonusCode) != "" {
			id, ok, err := promos.CodeOffer(ctx, tx, actor.AccountID, in.BonusCode)
			if err != nil {
				return 0, nil, err
			}
			if !ok {
				return 0, nil, office.Invalid("bonusCode", "common.validation.bonusCode")
			}
			code = &id
		}
		q := New(tx)
		ref, err := q.NewDepositRef(ctx)
		if err != nil {
			return 0, nil, err
		}
		// shortcut: the provider is asked inside the transaction (a slow provider holds a connection); move the call
		// out with an 'opening' status if O5's provider is slow.
		page, providerRef, err := s.Gateway.CreateDeposit(ctx, DepositRequest{Ref: ref, Amount: in.AmountMillimes,
			Method: in.Method, ReturnURL: "/wallet/deposits/" + ref})
		if err = providerErr(ctx, "deposit", ref, err); err != nil {
			return 0, nil, err
		}
		row, err := q.InsertPayment(ctx, InsertPaymentParams{Ref: ref, PlayerID: actor.AccountID, Direction: "deposit",
			Method: in.Method, Provider: s.Provider, ProviderRef: &providerRef, Amount: int64(in.AmountMillimes),
			Status: "pending", RedirectUrl: &page, PromotionID: code})
		if err != nil {
			return 0, nil, err
		}
		return http.StatusCreated, deposit{Ref: ref, Status: "pending", Method: in.Method, AmountMillimes: in.AmountMillimes,
			RedirectURL: &page, CreatedAt: row.CreatedAt}, nil
	})
}

// providerErr turns the provider's refusal of an amount into a field error and anything else into 503.
func providerErr(ctx context.Context, what, ref string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrAmount):
		return office.Invalid("amountMillimes", "common.validation.amount")
	default:
		slog.WarnContext(ctx, "payments: provider", "op", what, "ref", ref, "error", err.Error())
		return errNoProvider
	}
}

// getDeposit is one of the player's deposits, which the return page polls until the webhook has come.
func (s *Service) getDeposit(w http.ResponseWriter, r *http.Request) {
	actor, _ := auth.ActorFrom(r.Context())
	p, err := New(s.Pool).PlayerPayment(r.Context(), PlayerPaymentParams{Ref: r.PathValue("ref"), PlayerID: actor.AccountID})
	switch {
	case errors.Is(err, pgx.ErrNoRows) || (err == nil && p.Direction != "deposit"):
		httpx.WriteProblem(w, http.StatusNotFound, "NOT_FOUND", "Not found.", nil)
	case err != nil:
		internal(w, r, err)
	default:
		office.WriteJSON(w, deposit{Ref: p.Ref, Status: p.Status, Method: p.Method, AmountMillimes: money.Millimes(p.Amount),
			RedirectURL: p.RedirectUrl, CreatedAt: p.CreatedAt})
	}
}

func internal(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "payments", "error", err.Error())
	httpx.WriteProblem(w, http.StatusInternalServerError, "INTERNAL", "Something went wrong. Please try again.", nil)
}
