package counter

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/cashout"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/office"
	"soussabet/backend/internal/otp"
)

// cooldown turns "ask again later" into 429 RATE_LIMITED with Retry-After in whole seconds.
func cooldown(w http.ResponseWriter, err error) error {
	var wait otp.CooldownError
	if !errors.As(err, &wait) {
		return err
	}
	w.Header().Set("Retry-After", strconv.Itoa(int((wait.RetryAfter+time.Second-1)/time.Second)))
	return httpx.Problem{Status: http.StatusTooManyRequests, Code: "RATE_LIMITED", Message: "A code was just sent. Wait a moment before asking again."}
}

// codeView is a code as the player sees it; plain (the digits) only in the answers that made it.
func codeView(c cashout.Code, plain string) map[string]any {
	v := map[string]any{"ref": c.Ref, "amountMillimes": c.Amount, "createdAt": c.CreatedAt.UTC().Format(timeFormat),
		"expiresAt": c.ExpiresAt.UTC().Format(timeFormat), "counter": map[string]string{"id": c.CounterID, "name": c.CounterName}}
	if plain != "" {
		v["code"] = plain
	}
	return v
}

// requestCode is POST /api/cash-out-codes (player): a code for amount, held from cash, texted and shown once.
func (s *Service) requestCode(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AmountMillimes money.Millimes `json:"amountMillimes"`
	}
	if !office.ReadJSON(w, r, &in) {
		return
	}
	actor, _ := auth.ActorFrom(r.Context())
	office.InTx(w, r, s.Pool, func(tx pgx.Tx) (int, any, error) {
		c, plain, err := s.Cashout.Request(r.Context(), tx, actor.AccountID, in.AmountMillimes, auth.Lang(r))
		if err != nil {
			return 0, nil, err
		}
		return http.StatusCreated, codeView(c, plain), nil
	})
}

// currentCode is GET /api/cash-out-codes/current (player): the waiting code without its digits, or 404.
func (s *Service) currentCode(w http.ResponseWriter, r *http.Request) {
	actor, _ := auth.ActorFrom(r.Context())
	c, err := s.Cashout.Current(r.Context(), s.Pool, actor.AccountID)
	var p httpx.Problem
	switch {
	case errors.As(err, &p):
		httpx.WriteProblem(w, p.Status, p.Code, p.Message, p.Details)
	case err != nil:
		internal(w, err)
	default:
		office.WriteJSON(w, codeView(c, ""))
	}
}

// resendCode is POST /api/cash-out-codes/{ref}/resend (player): a new code for the same hold, once a minute.
func (s *Service) resendCode(w http.ResponseWriter, r *http.Request) {
	actor, _ := auth.ActorFrom(r.Context())
	office.PlainTx(w, r, s.Pool, func(tx pgx.Tx) (int, any, error) {
		c, plain, err := s.Cashout.Resend(r.Context(), tx, actor.AccountID, r.PathValue("ref"), auth.Lang(r))
		if err != nil {
			return 0, nil, cooldown(w, err)
		}
		return http.StatusOK, codeView(c, plain), nil
	})
}

// cancelCode is DELETE /api/cash-out-codes/{ref} (player): the hold goes back to cash.
func (s *Service) cancelCode(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	office.InTx(w, r, s.Pool, func(tx pgx.Tx) (int, any, error) {
		txn, c, err := s.Cashout.Cancel(ctx, tx, actor.AccountID, r.PathValue("ref"))
		if err != nil {
			return 0, nil, err
		}
		pw, err := ledger.PlayerWalletsOf(ctx, tx, actor.AccountID)
		if err != nil {
			return 0, nil, err
		}
		cash, err := New(tx).WalletBalance(ctx, pw.Cash)
		if err != nil {
			return 0, nil, err
		}
		return http.StatusOK, map[string]any{"ref": txn.Ref, "codeRef": c.Ref, "amountMillimes": c.Amount, "cashMillimes": cash}, nil
	})
}

// checkCode is POST /api/office/counter/codes/check {code}: the waiting code typed at this counter, so staff see
// the amount, the player and the reference before paying (spec §5.7).
func (s *Service) checkCode(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	if !office.ReadJSON(w, r, &in) {
		return
	}
	actor, _ := auth.ActorFrom(r.Context())
	c, err := s.Cashout.Check(r.Context(), s.Pool, actor.AccountID, actor.SessionID, httpx.ClientIP(r), in.Code)
	var p httpx.Problem
	switch {
	case errors.As(err, &p):
		httpx.WriteProblem(w, p.Status, p.Code, p.Message, p.Details)
	case err != nil:
		internal(w, err)
	default:
		office.WriteJSON(w, map[string]any{"ref": c.Ref, "playerId": c.PlayerID, "playerName": c.PlayerName, "amountMillimes": c.Amount,
			"createdAt": c.CreatedAt.UTC().Format(timeFormat), "expiresAt": c.ExpiresAt.UTC().Format(timeFormat)})
	}
}

// payCode is POST /api/office/counter/codes/{ref}/pay {code}: the hold goes to the counter's float and the drawer
// counts the cash paid. The code is typed again: a reference alone pays nothing.
func (s *Service) payCode(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	if !office.ReadJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	office.InTx(w, r, s.Pool, func(tx pgx.Tx) (int, any, error) {
		txn, c, err := s.Cashout.Pay(ctx, tx, s.Side, actor.AccountID, actor.SessionID, httpx.ClientIP(r), r.PathValue("ref"), in.Code)
		if err != nil {
			return 0, nil, err
		}
		p, err := findOwnPlayer(ctx, tx, actor.AccountID, c.PlayerID)
		if err != nil {
			return 0, nil, err
		}
		pw, err := ledger.PlayerWalletsOf(ctx, tx, p.ID)
		if err != nil {
			return 0, nil, err
		}
		status, body, err := s.paidOut(ctx, tx, actor.AccountID, txn, c.Amount, pw.Cash)
		if m, ok := body.(map[string]any); ok {
			m["codeRef"] = c.Ref
		}
		return status, body, err
	})
}
