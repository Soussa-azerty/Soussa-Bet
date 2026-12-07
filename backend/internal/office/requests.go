package office

import (
	"errors"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/audit"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/money"
)

const timeFormat = time.RFC3339

// ask is POST /api/office/funds-requests (super admin, admin): ask the level above for funds, RQ-. Asking again
// while a request is open updates it. It moves no money, so it needs no Idempotency-Key.
func (s *Service) ask(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AmountMillimes money.Millimes `json:"amountMillimes"`
		Note           string         `json:"note"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	s.plainTx(w, r, func(tx pgx.Tx) (int, any, error) {
		if in.AmountMillimes <= 0 {
			return 0, nil, invalid("amountMillimes", "common.validation.amount")
		}
		if utf8.RuneCountInString(in.Note) > maxNote {
			return 0, nil, invalid("note", "common.validation.tooLong")
		}
		me, err := accounts.Get(ctx, tx, actor.AccountID)
		if err != nil {
			return 0, nil, err
		}
		ref, err := New(tx).AskFunds(ctx, AskFundsParams{FromID: me.ID, ToID: *me.ParentID, Amount: int64(in.AmountMillimes), Note: in.Note})
		if err != nil {
			return 0, nil, err
		}
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: me.ID, Action: "funds_request.ask", TargetID: me.ParentID, IP: httpx.ClientIP(r),
			After: map[string]any{"ref": ref, "amountMillimes": in.AmountMillimes, "note": in.Note}}); err != nil {
			return 0, nil, err
		}
		return http.StatusCreated, map[string]any{"ref": ref, "amountMillimes": in.AmountMillimes}, nil
	})
}

// openRequest locks the request {ref} addressed to the actor; one already answered is a 409 saying how.
func openRequest(r *http.Request, tx pgx.Tx, actorID int64) (LockRequestRow, error) {
	req, err := New(tx).LockRequest(r.Context(), LockRequestParams{Ref: r.PathValue("ref"), ToID: actorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return req, errNotFound
	} else if err != nil {
		return req, err
	}
	switch req.Status {
	case "filled":
		return req, problem{http.StatusConflict, "CONFLICT", "This request has already been answered.", map[string]string{"reason": "ALREADY_FILLED"}}
	case "declined":
		return req, problem{http.StatusConflict, "CONFLICT", "This request has already been answered.", map[string]string{"reason": "ALREADY_DECLINED"}}
	}
	return req, nil
}

// fill is POST /api/office/funds-requests/{ref}/fill: send the amount asked, once.
func (s *Service) fill(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	s.inTx(w, r, func(tx pgx.Tx) (int, any, error) {
		req, err := openRequest(r, tx, actor.AccountID)
		if err != nil {
			return 0, nil, err
		}
		ref := r.PathValue("ref")
		txn, err := move(ctx, tx, movement{actorID: actor.AccountID, ip: httpx.ClientIP(r), child: req.FromPublicID,
			amount: money.Millimes(req.Amount), action: "funds_request.fill", meta: map[string]any{"request": ref}})
		if err != nil {
			return 0, nil, err
		}
		if err := New(tx).DecideRequest(ctx, DecideRequestParams{ID: req.ID, Status: "filled", DecidedBy: &actor.AccountID, TxnID: &txn.ID}); err != nil {
			return 0, nil, err
		}
		return moved(ctx, tx, actor.AccountID, txn)
	})
}

// decline is POST /api/office/funds-requests/{ref}/decline: answer without sending anything.
func (s *Service) decline(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	s.plainTx(w, r, func(tx pgx.Tx) (int, any, error) {
		req, err := openRequest(r, tx, actor.AccountID)
		if err != nil {
			return 0, nil, err
		}
		if err := New(tx).DecideRequest(ctx, DecideRequestParams{ID: req.ID, Status: "declined", DecidedBy: &actor.AccountID}); err != nil {
			return 0, nil, err
		}
		ref := r.PathValue("ref")
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor.AccountID, Action: "funds_request.decline", TargetID: &req.FromID,
			IP: httpx.ClientIP(r), After: map[string]any{"ref": ref}}); err != nil {
			return 0, nil, err
		}
		return http.StatusOK, map[string]any{"ref": ref, "status": "declined"}, nil
	})
}
