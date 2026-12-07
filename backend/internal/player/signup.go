package player

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/audit"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/notify"
	"soussabet/backend/internal/office"
	"soussabet/backend/internal/otp"
	"soussabet/backend/internal/ratelimit"
	"soussabet/backend/internal/settings"
	"soussabet/backend/internal/tunis"
)

const (
	codeTTL      = 5 * time.Minute
	tokenTTL     = 30 * time.Minute // from the proven mobile to the finished form
	otpPerMobile = 5                // codes an hour (spec §10.4)
	otpPerIP     = 300              // up to 300 players share one carrier (CGNAT) IP; Turnstile and the daily SMS cap per IP stay
	minPassword  = 8
	maxName      = 80
	maxAddress   = 160
)

var (
	errMobileTaken = httpx.Problem{Status: http.StatusConflict, Code: "CONFLICT", Message: "This mobile number already has an account.",
		Details: map[string]string{"reason": "MOBILE_TAKEN"}}
	errSMSCap = httpx.Problem{Status: http.StatusConflict, Code: "LIMIT_REACHED", Message: "This mobile has had too many messages today.",
		Details: map[string]string{"limit": "SMS_CAP"}}
	tokenAAD = []byte("signup.verification")
)

// AddressAAD binds a player's sealed address to the account (account_profiles.address_enc).
func AddressAAD(accountID int64) []byte {
	return []byte("account_profiles.address:" + strconv.FormatInt(accountID, 10))
}

// binding ties a sign-up code to the mobile it was texted to: only that mobile's code proves it.
func binding(e164 string) []byte { return []byte("signup:" + e164) }

// counters is GET /api/counters?governorate=: the open counters a sign-up can choose.
func (s *Service) counters(w http.ResponseWriter, r *http.Request) {
	gov := strings.TrimSpace(r.URL.Query().Get("governorate"))
	if gov == "" {
		fail(w, invalid("governorate", "common.validation.required"))
		return
	}
	rows, err := New(s.Pool).Counters(r.Context(), &gov)
	if err != nil {
		fail(w, err)
		return
	}
	out := make([]map[string]string, 0, len(rows))
	for _, c := range rows {
		out = append(out, map[string]string{"id": c.PublicID, "name": c.DisplayName, "address": c.Address, "openingHours": c.OpeningHours})
	}
	office.WriteJSON(w, map[string]any{"counters": out})
}

// challenge is POST /api/signup/mobile-challenges: text a code to the mobile. It answers the same whether or not the
// mobile has an account; only the code's holder learns that (verify).
func (s *Service) challenge(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Mobile         string `json:"mobile"`
		TurnstileToken string `json:"turnstileToken"`
	}
	if !office.ReadJSON(w, r, &in) {
		return
	}
	ctx, ip := r.Context(), httpx.ClientIP(r).String()
	if err := s.Turnstile.Verify(ctx, in.TurnstileToken, ip); err != nil {
		httpx.WriteProblem(w, http.StatusForbidden, "TURNSTILE_FAILED", "Please complete the check and try again.", nil)
		return
	}
	// Per IP first, so a flood over many mobiles is refused before anything is texted.
	if !s.allow(w, r, "otp:ip:"+ip, otpPerIP) {
		return
	}
	// The owner's daily SMS cap per IP (spec §5.15, against SMS pumping); unset (a placeholder) caps nothing.
	// shortcut: the day is the UTC day of ratelimit's windows, an hour off the Tunis day; fine for a fraud cap.
	set, err := settings.Get(ctx, s.Pool)
	if err != nil {
		fail(w, err)
		return
	}
	if limit := set.SMS.PerIPPerDay; limit != nil {
		ok, _, capErr := ratelimit.Allow(ctx, s.Pool, "sms:ip:"+ip, *limit, 24*time.Hour)
		if capErr == nil && !ok {
			capErr = errSMSCap
		}
		if capErr != nil {
			fail(w, capErr)
			return
		}
	}
	e164, err := crypto.NormalizeMobile(in.Mobile)
	if err != nil {
		fail(w, invalid("mobile", "common.validation.mobile"))
		return
	}
	if !s.allow(w, r, "otp:m:"+hex.EncodeToString(s.Keys.MobileIndex(e164)), otpPerMobile) {
		return
	}
	office.PlainTx(w, r, s.Pool, func(tx pgx.Tx) (int, any, error) {
		id, code, err := s.Codes.Create(ctx, tx, otp.SignupMobile, 0, binding(e164), codeTTL)
		if err != nil {
			return 0, nil, err
		}
		err = s.SMS.Enqueue(ctx, tx, notify.SMS{To: e164, Template: "otp", Lang: auth.Lang(r),
			Data: map[string]string{"code": code, "minutes": strconv.Itoa(int(codeTTL.Minutes()))}})
		if errors.Is(err, notify.ErrSMSCap) {
			return 0, nil, errSMSCap
		}
		return http.StatusCreated, map[string]string{"challengeId": id}, err
	})
}

// allow counts one code sent for key this hour (committed at once, whatever follows); over limit it answers 429.
func (s *Service) allow(w http.ResponseWriter, r *http.Request, key string, limit int) bool {
	ok, retry, err := ratelimit.Allow(r.Context(), s.Pool, key, limit, time.Hour)
	if err != nil {
		fail(w, err)
		return false
	}
	if !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retry.Seconds()))))
		httpx.WriteProblem(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many attempts. Try again later.", nil)
	}
	return ok
}

// verify is POST /api/signup/mobile-challenges/{id}/verify {mobile, code}: the code proves the mobile, and the
// answer is a token the sign-up form carries for 30 minutes. A mobile that already has an account is told so here,
// to the phone's holder only.
func (s *Service) verify(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Mobile string `json:"mobile"`
		Code   string `json:"code"`
	}
	if !office.ReadJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	e164, _ := crypto.NormalizeMobile(in.Mobile) // a bad mobile matches no code: it counts as a wrong one
	if err := s.Codes.Verify(ctx, s.Pool, r.PathValue("id"), in.Code, binding(e164)); err != nil {
		auth.WriteCodeError(w, err)
		return
	}
	taken, err := New(s.Pool).MobileTaken(ctx, s.Keys.MobileIndex(e164))
	if err != nil {
		fail(w, err)
		return
	}
	if taken {
		fail(w, errMobileTaken)
		return
	}
	sealed, keyID, err := s.Keys.Seal([]byte(e164+"|"+strconv.FormatInt(s.Now().Add(tokenTTL).Unix(), 10)), tokenAAD)
	if err != nil {
		fail(w, err)
		return
	}
	office.WriteJSON(w, map[string]string{"verificationToken": keyID + "." + base64.RawURLEncoding.EncodeToString(sealed)})
}

// proven is the mobile a verification token proves, while it's valid.
func (s *Service) proven(token string) (string, bool) {
	i := strings.LastIndexByte(token, '.')
	if i < 0 {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(token[i+1:])
	if err != nil {
		return "", false
	}
	plain, err := s.Keys.Open(raw, tokenAAD, token[:i])
	if err != nil {
		return "", false
	}
	mobile, until, _ := strings.Cut(string(plain), "|")
	sec, err := strconv.ParseInt(until, 10, 64)
	return mobile, err == nil && s.Now().Before(time.Unix(sec, 0))
}

type signupForm struct {
	VerificationToken string `json:"verificationToken"`
	Email             string `json:"email"`
	Password          string `json:"password"`
	FirstName         string `json:"firstName"`
	LastName          string `json:"lastName"`
	DOB               string `json:"dob"`
	Governorate       string `json:"governorate"`
	Address           string `json:"address"`
	CounterID         string `json:"counterId"`
	Offer             string `json:"offer"`
	Marketing         bool   `json:"marketing"`
	TermsAccepted     bool   `json:"termsAccepted"`
}

// check validates the form (one field at a time, like the office forms) and returns the proven mobile and the
// date of birth.
func (f *signupForm) check(s *Service) (mobile string, dob time.Time, err error) {
	mobile, ok := s.proven(f.VerificationToken)
	if !ok {
		return "", dob, invalid("verificationToken", "common.validation.mobileUnverified")
	}
	f.FirstName, f.LastName = strings.TrimSpace(f.FirstName), strings.TrimSpace(f.LastName)
	f.Governorate, f.Address, f.Email = strings.TrimSpace(f.Governorate), strings.TrimSpace(f.Address), strings.TrimSpace(f.Email)
	for _, t := range []struct {
		name, value string
		max         int
	}{{"firstName", f.FirstName, maxName}, {"lastName", f.LastName, maxName}, {"governorate", f.Governorate, maxName}, {"address", f.Address, maxAddress}} {
		switch {
		case t.value == "":
			return "", dob, invalid(t.name, "common.validation.required")
		case utf8.RuneCountInString(t.value) > t.max:
			return "", dob, invalid(t.name, "common.validation.tooLong")
		}
	}
	if dob, err = office.ParseDOB(f.DOB, tunis.DayOf(s.Now())); err != nil {
		return "", dob, invalid("dob", err.Error())
	}
	if err = office.CheckEmail(f.Email); err != nil {
		return "", dob, invalid("email", err.Error())
	}
	if utf8.RuneCountInString(f.Password) < minPassword {
		return "", dob, invalid("password", "common.validation.passwordShort")
	}
	if f.Offer != "sports" && f.Offer != "casino" && f.Offer != "none" {
		return "", dob, invalid("offer", "common.validation.required")
	}
	if !f.TermsAccepted {
		return "", dob, invalid("termsAccepted", "common.validation.required")
	}
	return mobile, dob, nil
}

// signup is POST /api/signup: the account under the chosen counter, its sealed details and choices, then a
// session on this browser (answered like a sign-in). Mobile and personal details count as verified; proof of
// address is left (spec §5.8).
func (s *Service) signup(w http.ResponseWriter, r *http.Request) {
	var f signupForm
	if !office.ReadJSON(w, r, &f) {
		return
	}
	ctx, now := r.Context(), s.Now()
	var playerID int64
	err := db.WithTx(ctx, s.Pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		mobile, dob, err := f.check(s)
		if err != nil {
			return err
		}
		q := New(tx)
		counterID, err := q.SignupCounter(ctx, SignupCounterParams{PublicID: f.CounterID, Governorate: &f.Governorate})
		if errors.Is(err, pgx.ErrNoRows) {
			return invalid("counterId", "common.validation.required")
		}
		if err != nil {
			return err
		}
		taken, err := q.MobileTaken(ctx, s.Keys.MobileIndex(mobile))
		if err != nil {
			return err
		}
		if taken {
			return errMobileTaken
		}
		acct, err := accounts.Create(ctx, tx, accounts.CreateInput{ParentID: counterID, Role: accounts.Player, DisplayName: f.FirstName + " " + f.LastName})
		if err != nil {
			return err
		}
		if err = s.Auth.SetLogin(ctx, tx, acct.ID, mobile, f.Password, false); err != nil {
			if pgErr := (*pgconn.PgError)(nil); errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return errMobileTaken // signed up a moment ago, by another request with the same token
			}
			return err
		}
		if err = office.SealDetails(ctx, tx, s.Keys, acct.ID, dob, f.Email); err != nil {
			return err
		}
		address, keyID, err := s.Keys.Seal([]byte(f.Address), AddressAAD(acct.ID))
		if err != nil {
			return err
		}
		if err = q.InsertProfile(ctx, InsertProfileParams{AccountID: acct.ID, Governorate: &f.Governorate, AddressEnc: address, KeyID: &keyID}); err != nil {
			return err
		}
		if err = q.SignedUp(ctx, SignedUpParams{AccountID: acct.ID, Language: auth.Lang(r), Marketing: f.Marketing,
			WelcomeOffer: f.Offer, TermsAcceptedAt: &now}); err != nil {
			return err
		}
		playerID = acct.ID
		return audit.Record(ctx, tx, audit.Entry{ActorID: acct.ID, Action: "player.signup", TargetID: &acct.ID, IP: httpx.ClientIP(r),
			After: map[string]any{"id": acct.PublicID, "counter": f.CounterID, "offer": f.Offer, "marketing": f.Marketing}})
	})
	if err != nil {
		fail(w, err)
		return
	}
	s.Auth.OpenSession(w, r, playerID)
}
