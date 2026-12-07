package office

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/audit"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/ratelimit"
)

// totpLimited spends one attempt of the actor's authenticator budget (the sign-in's: 5 per 15 minutes), so the
// routes that ask for the code again can't be used to guess it. false: the answer is written.
func (s *Service) totpLimited(w http.ResponseWriter, r *http.Request, accountID int64) bool {
	ok, retry, err := ratelimit.Allow(r.Context(), s.Pool, "totp:a:"+strconv.FormatInt(accountID, 10), 5, 15*time.Minute)
	switch {
	case err != nil:
		internal(w, err)
	case !ok:
		w.Header().Set("Retry-After", strconv.Itoa(int(retry.Seconds())+1))
		httpx.WriteProblem(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many attempts. Try again later.", nil)
	}
	return err == nil && ok
}

var errTOTP = problem{http.StatusForbidden, "FORBIDDEN", "That authenticator code isn't right.", map[string]string{"reason": "TOTP_INVALID"}}

// myPassword is POST /api/office/me/password (owner): a new password, with the current one and an authenticator code.
func (s *Service) myPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Current  string `json:"current"`
		Next     string `json:"next"`
		TotpCode string `json:"totpCode"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	if !s.totpLimited(w, r, actor.AccountID) {
		return
	}
	s.plainTx(w, r, func(tx pgx.Tx) (int, any, error) {
		if err := s.Auth.VerifyTOTP(ctx, tx, actor.AccountID, in.TotpCode); err != nil {
			return 0, nil, errTOTP
		}
		switch err := s.Auth.ChangePassword(ctx, tx, actor.AccountID, in.Current, in.Next); {
		case errors.Is(err, auth.ErrWrongPassword):
			return 0, nil, invalid("current", "common.validation.currentPassword")
		case errors.Is(err, auth.ErrShortPassword):
			return 0, nil, invalid("next", "common.validation.passwordShort")
		case err != nil:
			return 0, nil, err
		}
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor.AccountID, Action: "password.change", TargetID: &actor.AccountID, IP: httpx.ClientIP(r)}); err != nil {
			return 0, nil, err
		}
		return http.StatusOK, map[string]any{"changed": true}, nil
	})
}
