package payments

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/audit"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/cashout"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/office"
)

// staleAfter is how long the provider may leave a payout unanswered (unsent) before it's the owner's (O15).
const staleAfter = 15 * time.Minute

var withdrawalMethods = map[string]bool{"card": true, "mobile": true, "bank": true}

var errNotOpen = httpx.Problem{Status: http.StatusConflict, Code: "PAYMENT_NOT_OPEN",
	Message: "This payout is closed, or the provider may still be sending it."}

type withdrawalBody struct {
	Method         string         `json:"method"`
	AmountMillimes money.Millimes `json:"amountMillimes"`
}

type withdrawal struct {
	Ref            string         `json:"ref"`
	Status         string         `json:"status"`
	Method         string         `json:"method"`
	AmountMillimes money.Millimes `json:"amountMillimes"`
	CreatedAt      time.Time      `json:"createdAt"`
}

// createWithdrawal takes money out through the provider (spec §5.14) under the checks every withdrawal shares
// (debt, cash, verification deadline; online is outside the counter's daily limit). The hold, the payment (unsent)
// and the answer commit first, then the provider is asked, so a payout never leaves without its hold. The player
// sees it pending until the provider's webhook, or the owner, settles or releases it.
func (s *Service) createWithdrawal(w http.ResponseWriter, r *http.Request) {
	if s.Gateway == nil {
		httpx.WriteProblem(w, errNoProvider.Status, errNoProvider.Code, errNoProvider.Message, nil)
		return
	}
	var in withdrawalBody
	if !office.ReadJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	var ref string
	office.InTx(w, r, s.Pool, func(tx pgx.Tx) (int, any, error) {
		ref = ""
		switch {
		case !withdrawalMethods[in.Method]:
			return 0, nil, office.Invalid("method", "common.validation.required")
		case in.AmountMillimes <= 0:
			return 0, nil, office.Invalid("amountMillimes", "common.validation.amount")
		}
		if err := cashout.CheckWithdrawable(ctx, tx, actor.AccountID, in.AmountMillimes, cashout.ChannelOnline); err != nil {
			return 0, nil, err
		}
		pw, err := ledger.PlayerWalletsOf(ctx, tx, actor.AccountID)
		if err != nil {
			return 0, nil, err
		}
		hold, err := ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindWithdrawal, Prefix: ledger.PrefixWD, InitiatorID: actor.AccountID,
			Meta: map[string]any{"channel": cashout.ChannelOnline, "method": in.Method},
			Legs: []ledger.Leg{{WalletID: pw.Cash, Amount: -in.AmountMillimes}, {WalletID: pw.Hold, Amount: in.AmountMillimes}}})
		if err != nil {
			return 0, nil, err
		}
		row, err := New(tx).InsertPayment(ctx, InsertPaymentParams{Ref: hold.Ref, PlayerID: actor.AccountID, Direction: "withdrawal",
			Method: in.Method, Provider: s.Provider, Amount: int64(in.AmountMillimes), Status: "unsent", HoldTxnID: &hold.ID})
		if err != nil {
			return 0, nil, err
		}
		ref = hold.Ref
		return http.StatusCreated, withdrawal{Ref: hold.Ref, Status: "pending", Method: in.Method, AmountMillimes: in.AmountMillimes,
			CreatedAt: row.CreatedAt}, nil
	})
	if ref != "" {
		s.send(context.WithoutCancel(ctx), ref) // the hold is committed: finish even if the player goes away
	}
}

// send asks the provider to pay out ref if it's still unsent (only a committed payment is found). Its answer moves
// the payment to pending, to the owner (ErrManual) or back to the player (a refusal); no answer leaves it unsent and
// held, for the provider's webhook or, after 15 minutes, the owner.
func (s *Service) send(ctx context.Context, ref string) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	p, err := New(s.Pool).LockPayment(ctx, LockPaymentParams{Ref: ref, Provider: &s.Provider}) // a read: no transaction
	if err != nil || p.Status != "unsent" {
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			slog.ErrorContext(ctx, "payments: payout", "ref", ref, "error", err.Error())
		}
		return
	}
	providerRef, payErr := s.Gateway.CreatePayout(ctx, PayoutRequest{Ref: p.Ref, Amount: money.Millimes(p.Amount), Method: p.Method})
	err = db.WithTx(ctx, s.Pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		q := New(tx)
		p, txErr := q.LockPayment(ctx, LockPaymentParams{Ref: ref, Provider: &s.Provider})
		if txErr != nil || p.Status != "unsent" {
			return txErr // the webhook or the owner got there first
		}
		switch {
		case payErr == nil:
			return q.SetStatus(ctx, SetStatusParams{Status: "pending", ProviderRef: optional(providerRef), ID: p.ID})
		case errors.Is(payErr, ErrManual):
			return q.SetStatus(ctx, SetStatusParams{Status: "manual", ID: p.ID})
		case errors.Is(payErr, ErrRefused), errors.Is(payErr, ErrAmount):
			slog.InfoContext(ctx, "payments: payout refused", "ref", ref, "error", payErr.Error())
			return s.closePayout(ctx, tx, p, false, nil, 0)
		}
		slog.WarnContext(ctx, "payments: provider", "op", "payout", "ref", ref, "error", payErr.Error())
		return nil
	})
	if err != nil {
		slog.ErrorContext(ctx, "payments: payout", "ref", ref, "error", err.Error())
	}
}

func openPayout(status string) bool {
	return status == "unsent" || status == "pending" || status == "manual"
}

// closePayout settles an open payout (paid: the hold goes to the gateway, which the provider draws on) or releases
// it (the hold goes back to cash), under a WD- reference of its own; by is the owner, 0 for the provider.
func (s *Service) closePayout(ctx context.Context, tx pgx.Tx, p LockPaymentRow, paid bool, providerRef *string, by int64) error {
	pw, err := ledger.PlayerWalletsOf(ctx, tx, p.PlayerID)
	if err != nil {
		return err
	}
	kind, status, to := ledger.KindWithdrawalRelease, "failed", pw.Cash
	if paid {
		kind, status = ledger.KindWithdrawalPaid, "succeeded"
		if to, err = New(tx).GatewayWallet(ctx); err != nil {
			return err
		}
	}
	amount := money.Millimes(p.Amount)
	txn, err := ledger.Post(ctx, tx, ledger.Posting{Kind: kind, Prefix: ledger.PrefixWD, InitiatorID: by,
		Meta: map[string]any{"payment": p.Ref, "provider": p.Provider},
		Legs: []ledger.Leg{{WalletID: pw.Hold, Amount: -amount}, {WalletID: to, Amount: amount}}})
	if err != nil {
		return err
	}
	return New(tx).SetStatus(ctx, SetStatusParams{Status: status, SettleTxnID: &txn.ID, ProviderRef: providerRef, ID: p.ID})
}

type queued struct {
	Ref            string         `json:"ref"`
	Direction      string         `json:"direction"`
	Method         string         `json:"method"`
	AmountMillimes money.Millimes `json:"amountMillimes"`
	Status         string         `json:"status"`
	Flag           *string        `json:"flag"`
	PlayerID       string         `json:"playerId"`
	PlayerName     string         `json:"playerName"`
	CreatedAt      time.Time      `json:"createdAt"`
}

// queue is the owner's payments queue (O15): manual payouts, payouts unanswered for 15 minutes, flagged payments.
func (s *Service) queue(w http.ResponseWriter, r *http.Request) {
	rows, err := New(s.Pool).Queue(r.Context(), s.Now().Add(-staleAfter))
	if err != nil {
		internal(w, r, err)
		return
	}
	items := make([]queued, 0, len(rows))
	for _, x := range rows {
		items = append(items, queued{Ref: x.Ref, Direction: x.Direction, Method: x.Method, AmountMillimes: money.Millimes(x.Amount),
			Status: x.Status, Flag: x.Flag, PlayerID: x.PublicID, PlayerName: x.DisplayName, CreatedAt: x.CreatedAt})
	}
	office.WriteJSON(w, map[string]any{"items": items})
}

// owners says whether an open payout is the owner's to close: left to us, or unanswered for 15 minutes.
func (s *Service) owners(p LockPaymentRow) bool {
	return p.Status == "manual" || p.Status == "unsent" && p.CreatedAt.Before(s.Now().Add(-staleAfter))
}

// byOwner is the owner settling (paid) or releasing a payout by hand, as the provider's webhook would: one left to
// us (manual) or unanswered for 15 minutes, not flagged. Audited.
func (s *Service) byOwner(paid bool) http.Handler {
	action := map[bool]string{true: "payment.paid", false: "payment.failed"}[paid]
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		actor, _ := auth.ActorFrom(ctx)
		office.InTx(w, r, s.Pool, func(tx pgx.Tx) (int, any, error) {
			p, err := New(tx).LockPayment(ctx, LockPaymentParams{Ref: r.PathValue("ref")})
			switch {
			case errors.Is(err, pgx.ErrNoRows) || (err == nil && p.Direction != "withdrawal"):
				return 0, nil, httpx.Problem{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Not found."}
			case err != nil:
				return 0, nil, err
			case p.Flag != nil || !s.owners(p):
				return 0, nil, errNotOpen
			}
			if err = s.closePayout(ctx, tx, p, paid, nil, actor.AccountID); err != nil {
				return 0, nil, err
			}
			if err = audit.Record(ctx, tx, audit.Entry{ActorID: actor.AccountID, Action: action, TargetID: &p.PlayerID, IP: httpx.ClientIP(r),
				Before: map[string]any{"status": p.Status}, After: map[string]any{"ref": p.Ref, "amountMillimes": p.Amount}}); err != nil {
				return 0, nil, err
			}
			status := map[bool]string{true: "succeeded", false: "failed"}[paid]
			return http.StatusOK, map[string]string{"ref": p.Ref, "status": status}, nil
		})
	})
}
