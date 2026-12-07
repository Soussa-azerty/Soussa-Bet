package auth

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/apigen"
	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/notify"
	"soussabet/backend/internal/otp"
	"soussabet/backend/internal/ratelimit"
	"soussabet/backend/internal/settings"
)

// Sign-in rate limits (spec §10.4, Recommended defaults).
const (
	loginPerMobile = 5
	loginPerIP     = 300 // up to 300 players share one carrier (CGNAT) IP; the per-mobile limit stops guessing
	loginWindow    = 15 * time.Minute
	takeoverTTL    = 5 * time.Minute
)

// SetLogin gives an account its mobile (sealed, with a blind index) and password (Argon2id), in tx.
func (s *Service) SetLogin(ctx context.Context, tx pgx.Tx, accountID int64, mobile, password string, mustChange bool) error {
	e164, err := crypto.NormalizeMobile(mobile)
	if err != nil {
		return err
	}
	sealed, keyID, err := s.Keys.Seal([]byte(e164), MobileAAD(accountID))
	if err != nil {
		return err
	}
	hash, err := s.Keys.HashPassword(password)
	if err != nil {
		return err
	}
	q := New(tx)
	if err := q.SetContact(ctx, SetContactParams{AccountID: accountID, MobileEnc: sealed, MobileBidx: s.Keys.MobileIndex(e164), KeyID: keyID}); err != nil {
		return fmt.Errorf("auth: contact: %w", err)
	}
	if err := q.SetCredentials(ctx, SetCredentialsParams{AccountID: accountID, PasswordHash: hash, MustChange: mustChange}); err != nil {
		return fmt.Errorf("auth: credentials: %w", err)
	}
	return nil
}

// MobileAAD binds a sealed mobile to its account (contacts.mobile_enc).
func MobileAAD(accountID int64) []byte {
	return []byte("contacts.mobile:" + strconv.FormatInt(accountID, 10))
}

// mobileOf opens an account's mobile (+216XXXXXXXX), to text it.
func (s *Service) mobileOf(ctx context.Context, q DBTX, accountID int64) (string, error) {
	c, err := New(q).Mobile(ctx, accountID)
	if err != nil {
		return "", err
	}
	m, err := s.Keys.Open(c.MobileEnc, MobileAAD(accountID), c.KeyID)
	return string(m), err
}

func (s *Service) login(w http.ResponseWriter, r *http.Request) {
	var in apigen.LoginRequest
	if !readJSON(w, r, &in) {
		return
	}
	ctx, ip := r.Context(), httpx.ClientIP(r)
	token := ""
	if in.TurnstileToken != nil {
		token = *in.TurnstileToken
	}
	if err := s.Turnstile.Verify(ctx, token, ip.String()); err != nil {
		httpx.WriteProblem(w, http.StatusForbidden, "TURNSTILE_FAILED", "Please complete the check and try again.", nil)
		return
	}
	mobile, mobileErr := crypto.NormalizeMobile(in.Mobile)
	bidx := s.Keys.MobileIndex(mobile)
	limits := []struct {
		key   string
		limit int
	}{{"login:ip:" + ip.String(), loginPerIP}}
	if mobileErr == nil {
		limits = append(limits, struct {
			key   string
			limit int
		}{"login:m:" + hex.EncodeToString(bidx), loginPerMobile})
	}
	for _, l := range limits {
		ok, retry, err := ratelimit.Allow(ctx, s.Pool, l.key, l.limit, loginWindow)
		if err != nil {
			internal(w, err)
			return
		}
		if !ok {
			tooMany(w, retry)
			return
		}
	}

	q := New(s.Pool)
	a, err := q.LoginAccount(ctx, bidx)
	if mobileErr != nil || errors.Is(err, pgx.ErrNoRows) {
		s.Keys.DummyVerify() // as slow as a real check: the answer can't tell unknown mobiles apart
		s.event(ctx, nil, r, "invalid_credentials")
		invalidCredentials(w)
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	ok, rehash, err := s.Keys.VerifyPassword(in.Password, a.PasswordHash)
	if err != nil || !ok {
		s.event(ctx, &a.ID, r, "invalid_credentials")
		invalidCredentials(w)
		return
	}
	if a.Status != "active" {
		s.event(ctx, &a.ID, r, "refused_status")
		invalidCredentials(w) // a paused or closed account looks like a wrong password
		return
	}
	if accounts.Role(a.Role) != accounts.Player && s.PlayerHost != "" && hostname(r.Host) == s.PlayerHost {
		// Staff sign in on the office host only, behind Cloudflare Access (user decision 2026-11-03).
		s.event(ctx, &a.ID, r, "refused_host")
		invalidCredentials(w)
		return
	}
	if rehash {
		if phc, herr := s.Keys.HashPassword(in.Password); herr == nil {
			_ = q.Rehash(ctx, RehashParams{AccountID: a.ID, PasswordHash: phc})
		}
	}
	s.open(w, r, a.ID, accounts.Role(a.Role), a.MustChange, in.Remember, false)
}

// OpenSession signs a player in on this browser right after online sign-up (package player), with the same rules
// and answer as a sign-in: the Session body, the cookies, and the one-device rule.
func (s *Service) OpenSession(w http.ResponseWriter, r *http.Request, accountID int64) {
	s.open(w, r, accountID, accounts.Player, false, false, false)
}

// open starts a session for the account on this browser, after the password (or a takeover code) checked out.
// With one device per account and a live session elsewhere it answers 409 DEVICE_IN_USE instead, with an SMS code
// to take over when the owner chose "sign the first device out". takeover signs every other device out.
func (s *Service) open(w http.ResponseWriter, r *http.Request, accountID int64, role accounts.Role, mustChange, remember, takeover bool) {
	ctx, ip, now := r.Context(), httpx.ClientIP(r), time.Now()
	deviceToken, newDevice := cookie(r, deviceCookie), false
	if deviceToken == "" {
		deviceToken, _ = crypto.NewToken()
		newDevice = true
	}
	kind, label := deviceOf(r.UserAgent())
	var conflict map[string]any
	var stage, sessionToken string
	var enrolled bool
	var body apigen.Session
	err := db.WithTx(ctx, s.Pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		q := New(tx)
		if err := q.LockAccount(ctx, accountID); err != nil {
			return err
		}
		set, err := settings.Get(ctx, tx)
		if err != nil {
			return err
		}
		hash := crypto.HashToken(deviceToken)
		deviceID, err := q.Device(ctx, DeviceParams{AccountID: accountID, TokenHash: hash[:]})
		if errors.Is(err, pgx.ErrNoRows) {
			deviceID, err = q.InsertDevice(ctx, InsertDeviceParams{AccountID: accountID, TokenHash: hash[:], Kind: kind, Label: label})
		}
		if err != nil {
			return err
		}
		if err = q.TouchDevice(ctx, deviceID); err != nil {
			return err
		}
		live, err := q.LiveSessions(ctx, accountID)
		if err != nil {
			return err
		}
		for _, l := range live {
			// Only a finished sign-in is the live device: one stopped at the TOTP or password step is replaced below.
			if l.DeviceID == deviceID || l.Stage != "active" || takeover || !set.SignIn.OneDevice {
				continue
			}
			conflict = map[string]any{
				"activeDevice": map[string]any{"kind": l.Kind, "label": l.Label, "ip": MaskIP(l.Ip), "place": nil, "since": l.CreatedAt.UTC()},
				"thisDevice":   map[string]any{"kind": kind, "label": label, "ip": MaskIP(ip.String()), "refusedAt": now.UTC()},
			}
			if set.SignIn.SecondDevice == "kick" {
				id, codeErr := s.sendTakeoverCode(ctx, tx, accountID, deviceID, Lang(r))
				if codeErr != nil {
					return codeErr
				}
				conflict["takeoverChallengeId"] = id
			}
			return s.eventTx(ctx, q, &accountID, &deviceID, r, "device_in_use")
		}

		reason := "REPLACED"
		if takeover {
			reason = "SIGNED_OUT_ELSEWHERE"
			if err = q.RevokeAll(ctx, RevokeAllParams{AccountID: accountID, RevokeReason: &reason}); err != nil {
				return err
			}
		} else if err = q.RevokeDevice(ctx, RevokeDeviceParams{AccountID: accountID, DeviceID: deviceID, RevokeReason: &reason}); err != nil {
			return err
		}
		if err = q.RevokePending(ctx, accountID); err != nil {
			return err
		}
		stage = "active"
		switch {
		case role != accounts.Player && !s.skip2FA():
			stage = "totp"
		case mustChange:
			stage = "password"
		}
		life := shortLife
		switch {
		case stage != "active":
			life = pendingLife // the full life starts once the step is done (PromoteSession, FinishPasswordStep)
		case remember && role == accounts.Player:
			life = rememberLife
		}
		var tokenHash [32]byte
		sessionToken, tokenHash = crypto.NewToken()
		if err = q.InsertSession(ctx, InsertSessionParams{AccountID: accountID, DeviceID: deviceID, TokenHash: tokenHash[:],
			Ip: ip, Remember: remember && role == accounts.Player, Stage: stage, ExpiresAt: now.Add(life)}); err != nil {
			return err
		}
		result := map[string]string{"active": "ok", "totp": "totp_required", "password": "password_change_required"}[stage]
		if err = s.eventTx(ctx, q, &accountID, &deviceID, r, result); err != nil {
			return err
		}
		if stage == "totp" {
			if enrolled, err = q.TOTPEnrolled(ctx, accountID); err != nil {
				return err
			}
		}
		body, err = s.body(ctx, tx, accountID)
		return err
	})
	if err != nil {
		var cool otp.CooldownError
		if errors.As(err, &cool) {
			tooMany(w, cool.RetryAfter)
			return
		}
		internal(w, err)
		return
	}
	if newDevice {
		setCookie(w, deviceCookie, deviceToken, deviceLife)
	}
	if conflict != nil {
		httpx.WriteProblem(w, http.StatusConflict, "DEVICE_IN_USE", "You're already signed in on another device.", conflict)
		return
	}
	maxAge := time.Duration(0) // browser session
	if remember && role == accounts.Player {
		maxAge = rememberLife
	}
	setCookie(w, sessionCookie, sessionToken, maxAge)
	if !signedIn(w, &state{stage: stage, enrolled: enrolled}) {
		return
	}
	writeJSON(w, body)
}

// sendTakeoverCode texts the account's mobile a code bound to the new browser; the challenge ID goes back to it.
func (s *Service) sendTakeoverCode(ctx context.Context, tx pgx.Tx, accountID, deviceID int64, lang string) (string, error) {
	id, code, err := s.Codes.Create(ctx, tx, otp.DeviceTakeover, accountID, deviceBinding(deviceID), takeoverTTL)
	if err != nil {
		return "", err
	}
	mobile, err := s.mobileOf(ctx, tx, accountID)
	if err != nil {
		return "", err
	}
	if lang, err = notify.Language(ctx, tx, accountID, lang); err != nil {
		return "", err
	}
	return id, s.SMS.Enqueue(ctx, tx, notify.SMS{To: mobile, Template: "device_takeover", Lang: lang, Data: map[string]string{"code": code}})
}

func deviceBinding(deviceID int64) []byte { return []byte("device:" + strconv.FormatInt(deviceID, 10)) }

// takeover finishes "sign the first device out": the SMS code proves the account's phone, then this browser gets
// the session and every other device is signed out.
func (s *Service) takeover(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ChallengeID string `json:"challengeId"`
		Code        string `json:"code"`
		Remember    bool   `json:"remember"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	accountID, err := s.Codes.Subject(ctx, s.Pool, in.ChallengeID, otp.DeviceTakeover)
	if err != nil {
		WriteCodeError(w, err)
		return
	}
	q := New(s.Pool)
	hash := crypto.HashToken(cookie(r, deviceCookie))
	deviceID, err := q.Device(ctx, DeviceParams{AccountID: accountID, TokenHash: hash[:]})
	if errors.Is(err, pgx.ErrNoRows) {
		deviceID = 0 // another browser: the binding can't match, so the code counts as wrong
	} else if err != nil {
		internal(w, err)
		return
	}
	if err = s.Codes.Verify(ctx, s.Pool, in.ChallengeID, in.Code, deviceBinding(deviceID)); err != nil {
		WriteCodeError(w, err)
		return
	}
	a, err := q.AccountForSession(ctx, accountID)
	if err != nil {
		internal(w, err)
		return
	}
	if a.Status != "active" {
		invalidCredentials(w)
		return
	}
	s.open(w, r, accountID, accounts.Role(a.Role), a.MustChange, in.Remember, true)
}

// body is the Session answer for an account.
func (s *Service) body(ctx context.Context, q DBTX, accountID int64) (apigen.Session, error) {
	a, err := accounts.Get(ctx, q, accountID)
	if err != nil {
		return apigen.Session{}, err
	}
	var parentID, parentRole, parentName *string
	if a.ParentID != nil {
		p, err := accounts.Get(ctx, q, *a.ParentID)
		if err != nil {
			return apigen.Session{}, err
		}
		role := string(p.Role)
		parentID, parentRole, parentName = &p.PublicID, &role, &p.DisplayName
	}
	return sessionBody(a.Role, a.PublicID, a.DisplayName, parentID, parentRole, parentName), nil
}

// event writes an SI- row outside any transaction (refusals have nothing else to commit).
func (s *Service) event(ctx context.Context, accountID *int64, r *http.Request, result string) {
	_ = s.eventTx(ctx, New(s.Pool), accountID, nil, r, result)
}

func (s *Service) eventTx(ctx context.Context, q *Queries, accountID, deviceID *int64, r *http.Request, result string) error {
	return q.SignInEvent(ctx, SignInEventParams{AccountID: accountID, DeviceID: deviceID, Ip: httpx.ClientIP(r), Result: result})
}

func invalidCredentials(w http.ResponseWriter) {
	httpx.WriteProblem(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "That mobile number and password don't match.", nil)
}

func tooMany(w http.ResponseWriter, retry time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retry.Seconds()))))
	httpx.WriteProblem(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many attempts. Try again later.", nil)
}

// WriteCodeError answers a refused one-time code (spec §8.2); sign-up (package player) answers the same way.
func WriteCodeError(w http.ResponseWriter, err error) {
	var invalid otp.InvalidError
	switch {
	case errors.As(err, &invalid):
		httpx.WriteProblem(w, http.StatusBadRequest, "CODE_INVALID", "That code isn't right.", map[string]int{"attemptsLeft": invalid.AttemptsLeft})
	case errors.Is(err, otp.ErrLocked):
		httpx.WriteProblem(w, http.StatusLocked, "CODE_LOCKED", "Too many wrong codes. Ask for a new one.", nil)
	case errors.Is(err, otp.ErrExpired), errors.Is(err, otp.ErrUsed):
		httpx.WriteProblem(w, http.StatusGone, "CODE_EXPIRED", "That code has expired. Ask for a new one.", nil)
	default:
		internal(w, err)
	}
}
