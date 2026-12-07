package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/audit"
	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/notify"
	"soussabet/backend/internal/ratelimit"
	"soussabet/backend/internal/settings"
)

// Password rules (spec §5.5, §10.4): 8 characters at least (the frontend's rule); 3 reset requests a day per mobile.
const (
	minPassword    = 8
	resetPerMobile = 3
	resetPerIP     = 300 // an hour; up to 300 players share one carrier (CGNAT) IP
	resetWindow    = 24 * time.Hour
)

// ErrShortPassword: a new password needs minPassword characters.
var ErrShortPassword = errors.New("auth: a password needs 8 characters at least")

// ErrWrongPassword: the current password given doesn't match.
var ErrWrongPassword = errors.New("auth: the current password isn't right")

// MakePassword is a starting password staff can read out at the counter, like the designs' "Bulldog-7392-Kef"
// (the frontend's makePassword). shortcut: about 19 bits; fine as a first password behind the sign-in rate limits.
func MakePassword() string {
	first := []string{"Bulldog", "Kennel", "Pack", "Sahel", "Medina", "Carthage", "Jasmine", "Harbour"}
	last := []string{"Kef", "Ari", "Rue", "Sfax", "Gab", "Nab", "Tun", "Soc"}
	pick := func(n int64) int64 {
		v, _ := rand.Int(rand.Reader, big.NewInt(n))
		return v.Int64()
	}
	return first[pick(8)] + "-" + big.NewInt(1000+pick(9000)).String() + "-" + last[pick(8)]
}

// requestReset is POST /api/auth/password-reset-requests: mobile only, the same 202 whether or not an account has
// that mobile. The owner's setting decides: auto texts a new password and signs every device out; queue (the
// default while O6 is open) leaves the request for the owner.
func (s *Service) requestReset(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Mobile         string `json:"mobile"`
		TurnstileToken string `json:"turnstileToken"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	if err := s.Turnstile.Verify(ctx, in.TurnstileToken, httpx.ClientIP(r).String()); err != nil {
		httpx.WriteProblem(w, http.StatusForbidden, "TURNSTILE_FAILED", "Please complete the check and try again.", nil)
		return
	}
	// Per IP first: a flood over many mobiles is refused before it writes a row or texts anyone. It's counted by IP,
	// not by mobile, so the 429 says nothing about which mobiles have accounts.
	if ok, retry, err := ratelimit.Allow(ctx, s.Pool, "reset:ip:"+httpx.ClientIP(r).String(), resetPerIP, time.Hour); err != nil {
		internal(w, err)
		return
	} else if !ok {
		tooMany(w, retry)
		return
	}
	mobile, mobileErr := crypto.NormalizeMobile(in.Mobile)
	bidx := s.Keys.MobileIndex(mobile)
	limited := false
	if mobileErr == nil {
		ok, _, err := ratelimit.Allow(ctx, s.Pool, "reset:m:"+hex.EncodeToString(bidx), resetPerMobile, resetWindow)
		if err != nil {
			internal(w, err)
			return
		}
		limited = !ok
	}
	var ref string
	var at time.Time
	err := db.WithTx(ctx, s.Pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		q := New(tx)
		set, err := settings.Get(ctx, tx)
		if err != nil {
			return err
		}
		auto := set.PasswordReset.Mode != nil && *set.PasswordReset.Mode == "auto"
		p := InsertResetRequestParams{Kind: "request", MobileBidx: bidx, Status: "no_account"}
		a, err := q.LoginAccount(ctx, bidx)
		switch {
		case limited:
			p.Status = "limited"
		case mobileErr != nil || errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return err
		case auto && a.Status == "active":
			p.AccountID, p.Status = &a.ID, "done"
			if err = s.newPassword(ctx, tx, a.ID, MakePassword(), false, true, Lang(r)); err != nil {
				return err
			}
		default:
			p.AccountID, p.Status = &a.ID, "queued"
		}
		if auto && p.Status != "done" {
			s.Keys.DummyVerify() // hashing a new password takes as long: the answer's timing gives nothing away
		}
		row, err := q.InsertResetRequest(ctx, p)
		ref, at = row.Ref, row.CreatedAt
		return err
	})
	if err != nil {
		internal(w, err)
		return
	}
	digits := ""
	for _, c := range in.Mobile {
		if c >= '0' && c <= '9' {
			digits += string(c)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]any{"reference": ref, "createdAt": at.UTC(), "maskedMobile": "+216 •• ••• " + lastN(digits, 3)})
}

// newPassword sets a password, signs every device of the account out and, with sms, texts it to the account.
func (s *Service) newPassword(ctx context.Context, tx pgx.Tx, accountID int64, password string, mustChange, sms bool, lang string) error {
	hash, err := s.Keys.HashPassword(password)
	if err != nil {
		return err
	}
	q := New(tx)
	if err = q.SetPassword(ctx, SetPasswordParams{AccountID: accountID, PasswordHash: hash, MustChange: mustChange}); err != nil {
		return err
	}
	reason := "SIGNED_OUT_ELSEWHERE"
	if err = q.RevokeAll(ctx, RevokeAllParams{AccountID: accountID, RevokeReason: &reason}); err != nil {
		return err
	}
	if !sms {
		return nil
	}
	mobile, err := s.mobileOf(ctx, tx, accountID)
	if err != nil {
		return err
	}
	if lang, err = notify.Language(ctx, tx, accountID, lang); err != nil {
		return err
	}
	return s.SMS.Enqueue(ctx, tx, notify.SMS{To: mobile, Template: "new_password", Lang: lang, Data: map[string]string{"password": password}})
}

// staffReset is POST /api/office/accounts/{id}/password (owner: anyone; super admins: their region): a generated or
// typed password, optionally to be changed at the next sign-in and texted; every device is signed out, the open
// requests for the account are closed, and the reset is a PW- row and an audit entry.
func (s *Service) staffReset(w http.ResponseWriter, r *http.Request) {
	actor, _ := ActorFrom(r.Context())
	var in struct {
		Generate    bool   `json:"generate"`
		NewPassword string `json:"newPassword"`
		MustChange  bool   `json:"mustChange"`
		SendSMS     bool   `json:"sendSms"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx, q := r.Context(), New(s.Pool)
	found, err := q.AccountByPublicID(ctx, r.PathValue("id"))
	target := found.ID
	if errors.Is(err, pgx.ErrNoRows) {
		notFound(w)
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	below, err := accounts.InSubtree(ctx, s.Pool, actor.AccountID, target)
	if err != nil {
		internal(w, err)
		return
	}
	if !below || target == actor.AccountID {
		notFound(w) // outside the actor's tree looks like nothing there
		return
	}
	password := in.NewPassword
	if in.Generate {
		password = MakePassword()
	}
	if len(password) < minPassword {
		validation(w, "newPassword", "common.validation.passwordShort")
		return
	}
	var ref string
	err = db.WithTx(ctx, s.Pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		if accounts.Role(found.Role) != accounts.Player {
			// A staff reset starts the second factor over too: someone who lost their phone enrols a new authenticator.
			if txErr := New(tx).ClearTOTP(ctx, target); txErr != nil {
				return txErr
			}
		}
		if txErr := s.newPassword(ctx, tx, target, password, in.MustChange, in.SendSMS, Lang(r)); txErr != nil {
			return txErr
		}
		q := New(tx)
		if txErr := q.CloseQueuedResets(ctx, CloseQueuedResetsParams{AccountID: &target, HandledBy: &actor.AccountID}); txErr != nil {
			return txErr
		}
		now := time.Now()
		row, txErr := q.InsertResetRequest(ctx, InsertResetRequestParams{Kind: "staff", AccountID: &target, Status: "done",
			HandledBy: &actor.AccountID, HandledAt: &now})
		if txErr != nil {
			return txErr
		}
		ref = row.Ref
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.AccountID, Action: "password.reset", TargetID: &target,
			IP: httpx.ClientIP(r), After: map[string]any{"reference": ref, "generated": in.Generate, "mustChange": in.MustChange, "sendSms": in.SendSMS}})
	})
	if errors.Is(err, notify.ErrSMSCap) {
		httpx.WriteProblem(w, http.StatusConflict, "LIMIT_REACHED", "This mobile has had too many messages today.", map[string]string{"limit": "SMS_CAP"})
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	out := map[string]string{"reference": ref}
	if in.Generate {
		out["password"] = password // shown once, to read out or hand over
	}
	writeJSON(w, out)
}

// changePassword is POST /api/auth/password: only for a sign-in a staff reset stopped at "choose your own
// password". Nobody changes a password otherwise here (players can't; the owner has its own screen, Task 5.8).
func (s *Service) changePassword(w http.ResponseWriter, r *http.Request) {
	st, _ := r.Context().Value(stateKey{}).(*state)
	switch {
	case st == nil || st.stage == "":
		signedIn(w, st)
		return
	case st.stage != "password":
		httpx.WriteProblem(w, http.StatusForbidden, "FORBIDDEN", "Passwords are changed by the staff of your counter.", nil)
		return
	}
	var in struct {
		NewPassword string `json:"newPassword"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.ForcedChange(r.Context(), st.actor, in.NewPassword); errors.Is(err, ErrShortPassword) {
		validation(w, "newPassword", "common.validation.passwordShort")
		return
	} else if err != nil {
		internal(w, err)
		return
	}
	writeJSON(w, st.body)
}

// ForcedChange sets the password the actor chose and finishes its sign-in.
func (s *Service) ForcedChange(ctx context.Context, actor Actor, newPassword string) error {
	if len(newPassword) < minPassword {
		return ErrShortPassword
	}
	hash, err := s.Keys.HashPassword(newPassword)
	if err != nil {
		return err
	}
	return db.WithTx(ctx, s.Pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		q := New(tx)
		if err := q.SetPassword(ctx, SetPasswordParams{AccountID: actor.AccountID, PasswordHash: hash, MustChange: false}); err != nil {
			return err
		}
		return q.FinishPasswordStep(ctx, actor.SessionID)
	})
}

// ChangePassword sets a new password for accountID once its current one checks out, in tx (the owner's own
// screen, which also asks for the authenticator code).
func (s *Service) ChangePassword(ctx context.Context, tx pgx.Tx, accountID int64, current, next string) error {
	if len(next) < minPassword {
		return ErrShortPassword
	}
	q := New(tx)
	stored, err := q.PasswordHash(ctx, accountID)
	if err != nil {
		return err
	}
	if ok, _, verr := s.Keys.VerifyPassword(current, stored); verr != nil {
		return verr
	} else if !ok {
		return ErrWrongPassword
	}
	hash, err := s.Keys.HashPassword(next)
	if err != nil {
		return err
	}
	return q.SetPassword(ctx, SetPasswordParams{AccountID: accountID, PasswordHash: hash, MustChange: false})
}

// resetQueue is GET /api/office/password-reset-requests (owner): requests waiting for a staff reset.
func (s *Service) resetQueue(w http.ResponseWriter, r *http.Request) {
	rows, err := New(s.Pool).QueuedResets(r.Context())
	if err != nil {
		internal(w, err)
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		items = append(items, map[string]any{"reference": row.Ref, "createdAt": row.CreatedAt.UTC(), "accountId": row.PublicID,
			"name": staffName(accounts.Role(row.Role), row.PublicID, row.DisplayName)})
	}
	writeJSON(w, map[string]any{"items": items})
}

func lastN(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

func notFound(w http.ResponseWriter) {
	httpx.WriteProblem(w, http.StatusNotFound, "NOT_FOUND", "Not found.", nil)
}

func validation(w http.ResponseWriter, field, key string) {
	httpx.WriteProblem(w, http.StatusBadRequest, "VALIDATION", "Check the highlighted fields.", map[string]any{"fields": map[string]string{field: key}})
}
