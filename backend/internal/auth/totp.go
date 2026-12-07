package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238 TOTP: authenticator apps use HMAC-SHA-1, which is still sound as an HMAC
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/ratelimit"
)

// Staff TOTP (spec §5.4, RFC 6238): 30-second steps, 6 digits, the step before and after accepted for clock
// drift, a used step never accepted again.
const (
	totpStep       = 30
	totpPerAccount = 5
	totpWindow     = 15 * time.Minute
)

var (
	ErrTOTPNotEnrolled = errors.New("auth: no authenticator enrolled")
	ErrTOTPInvalid     = errors.New("auth: wrong or already used authenticator code")
)

var base32NoPad = base32.StdEncoding.WithPadding(base32.NoPadding)

// totpCode is the code an authenticator shows for secret at t.
func totpCode(secret []byte, t time.Time) string { return hotp(secret, uint64(t.Unix())/totpStep) } //nolint:gosec // Unix time after 1970

func hotp(secret []byte, counter uint64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	h := hmac.New(sha1.New, secret)
	h.Write(msg[:])
	sum := h.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[off:off+4])&0x7fffffff)%1_000_000)
}

// matchStep finds the step (now, or one either side) whose code is code.
func matchStep(secret []byte, code string, now time.Time) (int64, bool) {
	step := now.Unix() / totpStep
	for _, s := range []int64{step - 1, step, step + 1} {
		if hmac.Equal([]byte(hotp(secret, uint64(s))), []byte(code)) { //nolint:gosec // s > 0
			return s, true
		}
	}
	return 0, false
}

func totpAAD(accountID int64) []byte {
	return []byte("totp.secret:" + strconv.FormatInt(accountID, 10))
}

// skip2FA: with ENV=dev (Codes.Dev) staff sign in and confirm money-moving actions without their authenticator.
// shortcut: no staff second factor in dev at all; remove (with otp.Codes.Dev) once staff have enrolled authenticators.
func (s *Service) skip2FA() bool { return s.Codes != nil && s.Codes.Dev }

// VerifyTOTP checks a staff member's authenticator code and uses up its step. Also the second factor of
// money-moving staff actions (add funds, the owner's password change).
func (s *Service) VerifyTOTP(ctx context.Context, q DBTX, accountID int64, code string) error {
	if s.skip2FA() {
		return nil
	}
	row, err := New(q).TOTP(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.ConfirmedAt == nil) {
		return ErrTOTPNotEnrolled
	}
	if err != nil {
		return err
	}
	secret, err := s.Keys.Open(row.SecretEnc, totpAAD(accountID), row.KeyID)
	if err != nil {
		return err
	}
	step, ok := matchStep(secret, code, time.Now())
	if !ok {
		return ErrTOTPInvalid
	}
	n, err := New(q).UseTOTPStep(ctx, UseTOTPStepParams{AccountID: accountID, LastStep: &step})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrTOTPInvalid // replayed
	}
	return nil
}

// totp is POST /api/auth/totp: the second step of a staff sign-in.
func (s *Service) totp(w http.ResponseWriter, r *http.Request) {
	st, ok := s.staffStep(w, r, false)
	if !ok {
		return
	}
	var in struct {
		Code string `json:"code"`
	}
	if !readJSON(w, r, &in) || !s.totpAllowed(w, r, st.actor.AccountID) {
		return
	}
	switch err := s.VerifyTOTP(r.Context(), s.Pool, st.actor.AccountID, in.Code); {
	case errors.Is(err, ErrTOTPNotEnrolled):
		totpRequired(w, false)
	case errors.Is(err, ErrTOTPInvalid):
		httpx.WriteProblem(w, http.StatusBadRequest, "CODE_INVALID", "That code isn't right.", nil)
	case err != nil:
		internal(w, err)
	default:
		s.promote(w, r, st)
	}
}

// enroll is POST /api/office/me/totp/enroll: a new authenticator secret, until one is confirmed.
func (s *Service) enroll(w http.ResponseWriter, r *http.Request) {
	st, ok := s.staffStep(w, r, true)
	if !ok {
		return
	}
	secret := make([]byte, 20)
	_, _ = rand.Read(secret)
	sealed, keyID, err := s.Keys.Seal(secret, totpAAD(st.actor.AccountID))
	if err != nil {
		internal(w, err)
		return
	}
	n, err := New(s.Pool).SetTOTPSecret(r.Context(), SetTOTPSecretParams{AccountID: st.actor.AccountID, SecretEnc: sealed, KeyID: keyID})
	if err != nil {
		internal(w, err)
		return
	}
	if n == 0 {
		httpx.WriteProblem(w, http.StatusForbidden, "FORBIDDEN", "An authenticator is already set up for this account.", nil)
		return
	}
	text := base32NoPad.EncodeToString(secret)
	label := url.PathEscape("SoussaBet365:" + st.body.AccountId)
	uri := "otpauth://totp/" + label + "?" + url.Values{"secret": {text}, "issuer": {"SoussaBet365"}, "algorithm": {"SHA1"},
		"digits": {"6"}, "period": {"30"}}.Encode()
	writeJSON(w, map[string]string{"secret": text, "otpauthUri": uri})
}

// confirmEnrollment is POST /api/office/me/totp/confirm: the first code from the new authenticator turns it on
// and, on a sign-in waiting for it, finishes the sign-in.
func (s *Service) confirmEnrollment(w http.ResponseWriter, r *http.Request) {
	st, ok := s.staffStep(w, r, true)
	if !ok {
		return
	}
	var in struct {
		Code string `json:"code"`
	}
	if !readJSON(w, r, &in) || !s.totpAllowed(w, r, st.actor.AccountID) {
		return
	}
	ctx, q := r.Context(), New(s.Pool)
	row, err := q.TOTP(ctx, st.actor.AccountID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.ConfirmedAt != nil) {
		httpx.WriteProblem(w, http.StatusForbidden, "FORBIDDEN", "There is no new authenticator to confirm.", nil)
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	secret, err := s.Keys.Open(row.SecretEnc, totpAAD(st.actor.AccountID), row.KeyID)
	if err != nil {
		internal(w, err)
		return
	}
	step, ok := matchStep(secret, in.Code, time.Now())
	if !ok && s.Codes.DevBypass(in.Code) {
		step, ok = time.Now().Unix()/totpStep, true
	}
	if !ok {
		httpx.WriteProblem(w, http.StatusBadRequest, "CODE_INVALID", "That code isn't right.", nil)
		return
	}
	if _, err := q.ConfirmTOTP(ctx, ConfirmTOTPParams{AccountID: st.actor.AccountID, LastStep: &step}); err != nil {
		internal(w, err)
		return
	}
	s.promote(w, r, st)
}

// staffStep is the session of a staff member, at the TOTP step or (with orSignedIn) fully signed in.
func (s *Service) staffStep(w http.ResponseWriter, r *http.Request, orSignedIn bool) (*state, bool) {
	st, _ := r.Context().Value(stateKey{}).(*state)
	switch {
	case st == nil || st.stage == "":
		signedIn(w, st)
		return nil, false
	case st.actor.Role == accounts.Player, st.stage == "password", st.stage == "active" && !orSignedIn:
		httpx.WriteProblem(w, http.StatusForbidden, "FORBIDDEN", "There is no authenticator step for this session.", nil)
		return nil, false
	}
	return st, true
}

func (s *Service) totpAllowed(w http.ResponseWriter, r *http.Request, accountID int64) bool {
	ok, retry, err := ratelimit.Allow(r.Context(), s.Pool, "totp:a:"+strconv.FormatInt(accountID, 10), totpPerAccount, totpWindow)
	switch {
	case err != nil:
		internal(w, err)
	case !ok:
		tooMany(w, retry)
	}
	return err == nil && ok
}

// promote moves a session past the TOTP step: to the forced password change, or signed in.
func (s *Service) promote(w http.ResponseWriter, r *http.Request, st *state) {
	ctx, q := r.Context(), New(s.Pool)
	if st.stage == "totp" {
		mustChange, err := q.MustChange(ctx, st.actor.AccountID)
		if err != nil {
			internal(w, err)
			return
		}
		next := "active"
		if mustChange {
			next = "password"
		}
		if err := q.PromoteSession(ctx, PromoteSessionParams{ID: st.actor.SessionID, Stage: next}); err != nil {
			internal(w, err)
			return
		}
		if next == "password" {
			signedIn(w, &state{stage: next})
			return
		}
	}
	writeJSON(w, st.body)
}

func totpRequired(w http.ResponseWriter, enrolled bool) {
	httpx.WriteProblem(w, http.StatusUnauthorized, "TOTP_REQUIRED", "Enter the code from your authenticator app.",
		map[string]bool{"enrolled": enrolled})
}
