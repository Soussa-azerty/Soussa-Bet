package office

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/audit"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
)

// addFunds is POST /api/office/reserve/additions (owner): new TND into the reserve, confirmed with the
// authenticator code again (spec §4). The money comes from the mint wallet; the reference is TX-.
func (s *Service) addFunds(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AmountMillimes money.Millimes `json:"amountMillimes"`
		TotpCode       string         `json:"totpCode"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	if !s.totpLimited(w, r, actor.AccountID) {
		return
	}
	s.inTx(w, r, func(tx pgx.Tx) (int, any, error) {
		if in.AmountMillimes <= 0 {
			return 0, nil, invalid("amountMillimes", "common.validation.amount")
		}
		if err := s.Auth.VerifyTOTP(ctx, tx, actor.AccountID, in.TotpCode); err != nil {
			return 0, nil, errTOTP
		}
		q := New(tx)
		mint, err := q.WalletID(ctx, WalletIDParams{Kind: "mint"})
		if err != nil {
			return 0, nil, err
		}
		reserve, err := q.WalletID(ctx, WalletIDParams{AccountID: &actor.AccountID, Kind: "reserve"})
		if err != nil {
			return 0, nil, err
		}
		txn, err := ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindReserveAddition, Prefix: ledger.PrefixTX, InitiatorID: actor.AccountID,
			Legs: []ledger.Leg{{WalletID: mint, Amount: -in.AmountMillimes}, {WalletID: reserve, Amount: in.AmountMillimes}}})
		if err != nil {
			return 0, nil, err
		}
		after, err := q.Balance(ctx, reserve)
		if err != nil {
			return 0, nil, err
		}
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor.AccountID, Action: "reserve.add", TargetID: &actor.AccountID,
			IP: httpx.ClientIP(r), After: map[string]any{"ref": txn.Ref, "amountMillimes": in.AmountMillimes}}); err != nil {
			return 0, nil, err
		}
		return http.StatusCreated, map[string]any{"ref": txn.Ref, "reserveMillimes": after}, nil
	})
}
