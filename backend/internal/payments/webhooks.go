package payments

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"soussabet/backend/internal/db"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/promos"
)

const (
	maxBody        = 64 << 10
	maxUnverified  = 4096 // what's kept of a delivery that didn't verify (payment_events_unverified_size)
	outcomeApplied = "applied"
	outcomeIgnored = "ignored"
	outcomeFlagged = "flagged"
)

var errUnknownPayment = errors.New("payments: no such payment")

// webhook takes the provider's event (spec §5.14): only a verified one changes anything. Each payment's events take
// turns on its locked row, so an event delivered twice, or two at once, moves money once.
func (s *Service) webhook(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("provider") != s.Provider {
		httpx.WriteProblem(w, http.StatusNotFound, "NOT_FOUND", "Not found.", nil)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		httpx.WriteProblem(w, http.StatusRequestEntityTooLarge, "VALIDATION", "The request body is too large.", nil)
		return
	}
	ctx := r.Context()
	ev, err := s.Gateway.ParseWebhook(r, body)
	if err != nil {
		s.reject(ctx, body, err)
		if errors.Is(err, ErrBadSignature) {
			httpx.WriteProblem(w, http.StatusUnauthorized, "UNAUTHENTICATED", "The signature doesn't verify.", nil)
		} else {
			httpx.WriteProblem(w, http.StatusBadRequest, "VALIDATION", "The event isn't valid.", nil)
		}
		return
	}
	outcome, flag, err := s.apply(ctx, ev, body)
	switch {
	case errors.Is(err, errUnknownPayment):
		// Nothing kept: the provider retries, and the payment may only now be committing.
		httpx.WriteProblem(w, http.StatusNotFound, "NOT_FOUND", "Not found.", nil)
		return
	case err != nil:
		internal(w, r, err)
		return
	}
	if flag != "" {
		flagged(ctx, flag)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"outcome": outcome})
}

// reject keeps a delivery that didn't verify, cut to 4 KiB and with no event ID: it can't stand for a real event.
func (s *Service) reject(ctx context.Context, body []byte, why error) {
	slog.WarnContext(ctx, "payments: webhook rejected", "provider", s.Provider, "error", why.Error())
	err := New(s.Pool).InsertEvent(ctx, InsertEventParams{Provider: s.Provider, Verified: false,
		Payload: body[:min(len(body), maxUnverified)], Outcome: "rejected"})
	if err != nil {
		slog.ErrorContext(ctx, "payments: keeping a rejected webhook", "error", err.Error())
	}
}

// apply runs a verified event against its payment, locked; "duplicate" when the event was already taken.
func (s *Service) apply(ctx context.Context, ev Event, body []byte) (outcome, flag string, err error) {
	err = db.WithTx(ctx, s.Pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		outcome, flag = "", "" // a retried transaction starts over
		q := New(tx)
		p, txErr := q.LockPayment(ctx, LockPaymentParams{Ref: ev.Ref, Provider: &s.Provider})
		if errors.Is(txErr, pgx.ErrNoRows) {
			return errUnknownPayment
		} else if txErr != nil {
			return txErr
		}
		seen, txErr := q.EventSeen(ctx, EventSeenParams{Provider: s.Provider, EventID: &ev.ID})
		if txErr != nil || seen {
			outcome = "duplicate"
			return txErr
		}
		if outcome, flag, txErr = s.transition(ctx, tx, p, ev); txErr != nil {
			return txErr
		}
		return q.InsertEvent(ctx, InsertEventParams{Provider: s.Provider, EventID: &ev.ID, Verified: true, Payload: body,
			PaymentID: &p.ID, Outcome: outcome})
	})
	return outcome, flag, err
}

// transition is what ev does to p. A flagged payment waits for the owner; an event that contradicts the payment
// (amount, provider reference) flags it. A deposit credits on its first success, even after a reported failure
// (the player paid on the same page); a failure after the success changes nothing. A payout still open is settled
// or released; a payout's outcome reported the other way after it closed moves nothing and is flagged (paid twice,
// or the player owed).
func (s *Service) transition(ctx context.Context, tx pgx.Tx, p LockPaymentRow, ev Event) (outcome, flag string, err error) {
	q := New(tx)
	isDeposit := ev.Kind == DepositSucceeded || ev.Kind == DepositFailed
	switch {
	case p.Flag != nil:
		return outcomeIgnored, "", nil
	case isDeposit != (p.Direction == "deposit"):
		slog.WarnContext(ctx, "payments: event for the other direction", "ref", p.Ref, "kind", ev.Kind)
		return outcomeIgnored, "", nil
	case ev.Amount != money.Millimes(p.Amount):
		flag = "amount_mismatch"
	case ev.ProviderRef != "" && p.ProviderRef != nil && ev.ProviderRef != *p.ProviderRef:
		flag = "provider_ref_mismatch"
	}
	if flag != "" {
		return outcomeFlagged, flag, q.Flag(ctx, FlagParams{ID: p.ID, Flag: &flag})
	}
	providerRef := optional(ev.ProviderRef)
	switch {
	case ev.Kind == DepositSucceeded && (p.Status == "pending" || p.Status == "failed"):
		txn, err := s.credit(ctx, tx, p)
		if err != nil {
			return "", "", err
		}
		return outcomeApplied, "", q.SetStatus(ctx, SetStatusParams{Status: "succeeded", SettleTxnID: &txn, ProviderRef: providerRef, ID: p.ID})
	case ev.Kind == DepositFailed && p.Status == "pending":
		return outcomeApplied, "", q.SetStatus(ctx, SetStatusParams{Status: "failed", ProviderRef: providerRef, ID: p.ID})
	case (ev.Kind == PayoutSucceeded || ev.Kind == PayoutFailed) && openPayout(p.Status):
		return outcomeApplied, "", s.closePayout(ctx, tx, p, ev.Kind == PayoutSucceeded, providerRef, 0)
	case ev.Kind == PayoutSucceeded && p.Status == "failed", ev.Kind == PayoutFailed && p.Status == "succeeded":
		flag = "conflicting_outcome"
		return outcomeFlagged, flag, q.Flag(ctx, FlagParams{ID: p.ID, Flag: &flag})
	}
	return outcomeIgnored, "", nil
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// credit books the deposit under its own DP- reference: the player's debt is repaid first, the rest is cash, drawn
// on the gateway wallet (what the provider owes until it settles). Its bonus, if any (the welcome offer on the first
// deposit, or its code), is granted with it, unless the player is on a break or self-excluded.
func (s *Service) credit(ctx context.Context, tx pgx.Tx, p LockPaymentRow) (int64, error) {
	amount := money.Millimes(p.Amount)
	q := New(tx)
	if err := q.LockPlayer(ctx, p.PlayerID); err != nil {
		return 0, err
	}
	pw, err := ledger.PlayerWalletsOf(ctx, tx, p.PlayerID)
	if err != nil {
		return 0, err
	}
	legs, err := ledger.CreditPlayerLegs(ctx, tx, pw, amount)
	if err != nil {
		return 0, err
	}
	gateway, err := q.GatewayWallet(ctx)
	if err != nil {
		return 0, err
	}
	txn, err := ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindDeposit, Prefix: ledger.PrefixDP, Ref: p.Ref,
		InitiatorID: p.PlayerID, Meta: map[string]any{"method": p.Method, "provider": s.Provider},
		Legs: append(legs, ledger.Leg{WalletID: gateway, Amount: -amount})})
	if err != nil {
		return 0, err
	}
	return txn.ID, promos.Deposited(ctx, tx, p.PlayerID, p.PromotionID, amount)
}

// flagged counts a payment flagged for the owner (alert PaymentFlagged pages on any).
func flagged(ctx context.Context, reason string) {
	if c, err := otel.Meter("soussabet/backend/internal/payments").Int64Counter("payments.flagged",
		metric.WithUnit("{payment}"), metric.WithDescription("Payments flagged for the owner (each one pages)")); err == nil {
		c.Add(ctx, 1, metric.WithAttributes(attribute.String("reason", reason)))
	}
}
