package counter

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/audit"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/cashout"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/office"
	"soussabet/backend/internal/safer"
)

// findOwnPlayer is one of the counter's own players by public ID; anyone else's is errNotFound.
func findOwnPlayer(ctx context.Context, q DBTX, counterID int64, publicID string) (OwnPlayerRow, error) {
	p, err := New(q).OwnPlayer(ctx, OwnPlayerParams{PublicID: publicID, CounterID: counterID})
	if errors.Is(err, pgx.ErrNoRows) {
		return p, errNotFound
	}
	return p, err
}

// short names the wallet a refused posting ran short on: the counter's float, or the player's (spec §8.2
// INSUFFICIENT_FUNDS details.wallet).
func short(err error, float FloatRow, player string) error {
	var s ledger.InsufficientFundsError
	if !errors.As(err, &s) {
		return err
	}
	who := player
	if s.WalletID == float.ID {
		who = float.PublicID
	}
	return httpx.Problem{Status: http.StatusConflict, Code: "INSUFFICIENT_FUNDS", Message: "There isn't enough money on this balance.",
		Details: map[string]string{"wallet": who}}
}

// topUp is POST /api/office/counter/top-ups: cash taken at the desk. The counter's float moves to the player (owed
// debt is repaid first, spec §5.12) as TP-, and today's drawer counts the cash.
// A player on a break or self-excluded can't be topped up (spec §5.10: enforced at deposit).
func (s *Service) topUp(w http.ResponseWriter, r *http.Request) {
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
		if err = safer.Check(ctx, tx, p.ID, safer.Deposit, in.AmountMillimes); err != nil {
			return 0, nil, err
		}
		q := New(tx)
		float, err := q.Float(ctx, actor.AccountID)
		if err != nil {
			return 0, nil, err
		}
		pw, err := ledger.PlayerWalletsOf(ctx, tx, p.ID)
		if err != nil {
			return 0, nil, err
		}
		legs, err := ledger.CreditPlayerLegs(ctx, tx, pw, in.AmountMillimes)
		if err != nil {
			return 0, nil, err
		}
		txn, err := ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindTopUp, Prefix: ledger.PrefixTP, InitiatorID: actor.AccountID,
			Legs: append(legs, ledger.Leg{WalletID: float.ID, Amount: -in.AmountMillimes})})
		if err != nil {
			return 0, nil, short(err, float, p.PublicID)
		}
		if err = cashout.AddTaken(ctx, tx, actor.AccountID, txn.CreatedAt, in.AmountMillimes); err != nil {
			return 0, nil, err
		}
		if err = audit.Record(ctx, tx, audit.Entry{ActorID: actor.AccountID, Action: "counter.top_up", TargetID: &p.ID, IP: httpx.ClientIP(r),
			After: map[string]any{"ref": txn.Ref, "amountMillimes": in.AmountMillimes}}); err != nil {
			return 0, nil, err
		}
		cash, err := q.WalletBalance(ctx, pw.Cash)
		if err != nil {
			return 0, nil, err
		}
		left, err := q.WalletBalance(ctx, float.ID)
		if err != nil {
			return 0, nil, err
		}
		return http.StatusCreated, map[string]any{"ref": txn.Ref, "playerCashMillimes": cash, "floatMillimes": left}, nil
	})
}
