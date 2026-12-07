package counter

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/audit"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/cashout"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/office"
)

// payable checks that a counter cash-out of amount to the player could be paid now: the player may withdraw it and
// today's drawer holds it.
func (s *Service) payable(ctx context.Context, tx pgx.Tx, counterID, playerID int64, amount money.Millimes) error {
	if err := cashout.CheckWithdrawable(ctx, tx, playerID, amount, cashout.ChannelCounter); err != nil {
		return err
	}
	d, err := cashout.DrawerOn(ctx, tx, counterID, time.Now())
	if err != nil {
		return err
	}
	if d.InDrawer() < amount {
		return cashout.ErrDrawerShort
	}
	return nil
}

// cashOut is POST /api/office/counter/cash-outs {playerId, amountMillimes}: the counter pays its player out in one
// step (no SMS code since 2026-11-28): their cash goes to the counter's float as WD- (channel counter), and today's
// drawer counts the cash paid (spec §5.6).
func (s *Service) cashOut(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PlayerID       string         `json:"playerId"`
		AmountMillimes money.Millimes `json:"amountMillimes"`
	}
	if !office.ReadJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	office.InTx(w, r, s.Pool, func(tx pgx.Tx) (int, any, error) {
		if in.AmountMillimes <= 0 {
			return 0, nil, office.Invalid("amountMillimes", "common.validation.amount")
		}
		p, err := findOwnPlayer(ctx, tx, actor.AccountID, in.PlayerID)
		if err != nil {
			return 0, nil, err
		}
		if err = s.payable(ctx, tx, actor.AccountID, p.ID, in.AmountMillimes); err != nil {
			return 0, nil, err
		}
		pw, err := ledger.PlayerWalletsOf(ctx, tx, p.ID)
		if err != nil {
			return 0, nil, err
		}
		float, err := New(tx).Float(ctx, actor.AccountID)
		if err != nil {
			return 0, nil, err
		}
		txn, err := ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindWithdrawal, Prefix: ledger.PrefixWD, InitiatorID: actor.AccountID,
			Meta: map[string]any{"channel": cashout.ChannelCounter},
			Legs: []ledger.Leg{{WalletID: pw.Cash, Amount: -in.AmountMillimes}, {WalletID: float.ID, Amount: in.AmountMillimes}}})
		if err != nil {
			return 0, nil, err
		}
		if err = cashout.AddPaid(ctx, tx, actor.AccountID, txn.CreatedAt, in.AmountMillimes); err != nil {
			return 0, nil, err
		}
		if err = audit.Record(ctx, tx, audit.Entry{ActorID: actor.AccountID, Action: "counter.cash_out", TargetID: &p.ID, IP: httpx.ClientIP(r),
			After: map[string]any{"ref": txn.Ref, "amountMillimes": in.AmountMillimes}}); err != nil {
			return 0, nil, err
		}
		return s.paidOut(ctx, tx, actor.AccountID, txn, in.AmountMillimes, pw.Cash)
	})
}

// paidOut is a payout's answer: the reference, the player's cash and the counter's float after it, and the drawer.
func (s *Service) paidOut(ctx context.Context, tx pgx.Tx, counterID int64, txn ledger.Txn, amount money.Millimes, cashWallet int64) (int, any, error) {
	q := New(tx)
	cash, err := q.WalletBalance(ctx, cashWallet)
	if err != nil {
		return 0, nil, err
	}
	float, err := q.Float(ctx, counterID)
	if err != nil {
		return 0, nil, err
	}
	d, err := cashout.DrawerOn(ctx, tx, counterID, txn.CreatedAt)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, map[string]any{"ref": txn.Ref, "amountMillimes": amount, "playerCashMillimes": cash,
		"floatMillimes": float.Balance, "drawer": viewDrawer(d)}, nil
}
