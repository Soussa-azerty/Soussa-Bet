//go:build integration

package auth_test

import (
	"context"
	"encoding/base32"
	"net/http"
	"strings"
	"testing"
	"time"

	"soussabet/backend/internal/auth"
)

// office makes a browser on the office host.
func (w *world) office() *browser {
	b := w.browser("196.203.1.14", windows)
	b.host, b.origin = "office.localhost", "https://office.localhost"
	return b
}

// enroll signs a staff member in with the password, enrols an authenticator and confirms it; it returns the secret.
func enroll(t *testing.T, b *browser, mobile, password string) []byte {
	t.Helper()
	if r := b.login(mobile, password, false); code(r) != "TOTP_REQUIRED" {
		t.Fatalf("staff login: %d %s, want TOTP_REQUIRED", r.status, r.raw)
	}
	r := b.do(http.MethodPost, "/api/office/me/totp/enroll", nil)
	secretText, _ := r.body["secret"].(string)
	uri, _ := r.body["otpauthUri"].(string)
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secretText)
	if r.status != http.StatusOK || err != nil || !strings.HasPrefix(uri, "otpauth://totp/") || !strings.Contains(uri, "secret="+secretText) {
		t.Fatalf("enroll: %d %s", r.status, r.raw)
	}
	if r := b.do(http.MethodPost, "/api/office/me/totp/confirm", map[string]string{"code": auth.TOTPCode(secret, time.Now())}); r.status != http.StatusOK {
		t.Fatalf("confirm: %d %s", r.status, r.raw)
	}
	return secret
}

func TestFirstLoginForcesEnrollment(t *testing.T) {
	w := newWorld(t)
	b := w.office()
	r := b.login("50 000 003", "admin-demo", false)
	details, _ := r.body["details"].(map[string]any)
	if code(r) != "TOTP_REQUIRED" || details["enrolled"] != false {
		t.Fatalf("first staff login: %d %s, want TOTP_REQUIRED with enrolled false", r.status, r.raw)
	}
	if r := b.do(http.MethodPost, "/api/auth/totp", map[string]string{"code": "123456"}); r.status == http.StatusOK {
		t.Fatal("a code was accepted before any authenticator was enrolled")
	}
	enroll(t, b, "50 000 003", "admin-demo")
	// Once enrolled, nobody can enrol another authenticator, signed in or at the TOTP step with just the password.
	if r := b.do(http.MethodPost, "/api/office/me/totp/enroll", nil); r.status != http.StatusForbidden {
		t.Fatalf("second enrolment, signed in: %d %s, want 403", r.status, r.raw)
	}
	b.do(http.MethodPost, "/api/auth/logout", nil)
	b.login("50 000 003", "admin-demo", false)
	if r := b.do(http.MethodPost, "/api/office/me/totp/enroll", nil); r.status != http.StatusForbidden {
		t.Fatalf("second enrolment, password only: %d %s, want 403", r.status, r.raw)
	}
}

// relogin signs the browser out and in again: the next sign-in is at the TOTP step.
func relogin(b *browser) reply {
	b.do(http.MethodPost, "/api/auth/logout", nil)
	return b.login("50 000 003", "admin-demo", false)
}

func TestStaffLoginNeedsTOTP(t *testing.T) {
	w := newWorld(t)
	b := w.office()
	secret := enroll(t, b, "50 000 003", "admin-demo")
	r := relogin(b)
	details, _ := r.body["details"].(map[string]any)
	if code(r) != "TOTP_REQUIRED" || details["enrolled"] != true {
		t.Fatalf("enrolled staff login: %d %s, want TOTP_REQUIRED with enrolled true", r.status, r.raw)
	}
	if bad := b.do(http.MethodPost, "/api/auth/totp", map[string]string{"code": "000000"}); bad.status != http.StatusBadRequest || code(bad) != "CODE_INVALID" {
		t.Fatalf("wrong TOTP: %d %s, want 400 CODE_INVALID", bad.status, bad.raw)
	}
	// The code of the next 30-second step: the confirmation used this step's.
	r = b.do(http.MethodPost, "/api/auth/totp", map[string]string{"code": auth.TOTPCode(secret, time.Now().Add(30*time.Second))})
	if r.status != http.StatusOK || r.body["accountId"] != "0142" {
		t.Fatalf("right TOTP: %d %s, want the session", r.status, r.raw)
	}
	if r := b.do(http.MethodGet, "/api/session", nil); r.status != http.StatusOK || r.body["name"] != "0142 · Ariana Soghra" {
		t.Fatalf("after TOTP: %d %s, want signed in", r.status, r.raw)
	}
}

// An unfinished sign-in (password only) is not the live device: it can't lock the account, it lives 15 minutes,
// and the next sign-in replaces it.
func TestAbandonedTOTPStepDoesNotLockAccount(t *testing.T) {
	w := newWorld(t)
	a := w.office()
	if r := a.login("50 000 003", "admin-demo", false); code(r) != "TOTP_REQUIRED" {
		t.Fatalf("browser A: %d %s", r.status, r.raw)
	}
	// expires_at comes from Go's clock and created_at from the database's transaction start: allow a second between them.
	var life float64
	if err := w.pool.QueryRow(context.Background(), `SELECT extract(epoch FROM expires_at - created_at)::float8 FROM sessions
		WHERE account_id = $1 AND revoked_at IS NULL`, w.admin.ID).Scan(&life); err != nil || life > 15*60+1 {
		t.Fatalf("a pending session lives %v s (%v), want 15 min at most", life, err)
	}
	b := w.office()
	b.ip = "196.203.1.40"
	if r := b.login("50 000 003", "admin-demo", false); code(r) != "TOTP_REQUIRED" {
		t.Fatalf("browser B after A stopped at the TOTP step: %d %s, want TOTP_REQUIRED (not DEVICE_IN_USE)", r.status, r.raw)
	}
	if r := a.do(http.MethodGet, "/api/session", nil); r.status != http.StatusUnauthorized || code(r) != "UNAUTHENTICATED" {
		t.Fatalf("browser A after B signed in: %d %s, want its pending sign-in gone", r.status, r.raw)
	}
}

func TestTOTPReplayRefused(t *testing.T) {
	w := newWorld(t)
	b := w.office()
	secret := enroll(t, b, "50 000 003", "admin-demo")
	used := auth.TOTPCode(secret, time.Now()) // the confirmation just used it
	relogin(b)
	if r := b.do(http.MethodPost, "/api/auth/totp", map[string]string{"code": used}); r.status == http.StatusOK {
		t.Fatal("a TOTP code was accepted twice")
	}
}

func TestTOTPRateLimited(t *testing.T) {
	w := newWorld(t)
	b := w.office()
	enroll(t, b, "50 000 003", "admin-demo") // the confirmation is the 1st code of the window
	relogin(b)
	for range 4 {
		b.do(http.MethodPost, "/api/auth/totp", map[string]string{"code": "000000"})
	}
	if r := b.do(http.MethodPost, "/api/auth/totp", map[string]string{"code": "000000"}); r.status != http.StatusTooManyRequests {
		t.Fatalf("6th code in 15 min: %d, want 429", r.status)
	}
}

func TestPlayerHasNoTOTPStep(t *testing.T) {
	w := newWorld(t)
	b := w.browser("196.203.1.14", windows)
	if r := b.login("22 123 456", "player-demo", false); r.status != http.StatusOK {
		t.Fatalf("player login: %d %s, want signed in at once", r.status, r.raw)
	}
	if r := b.do(http.MethodPost, "/api/auth/totp", map[string]string{"code": "123456"}); r.status != http.StatusForbidden || code(r) != "FORBIDDEN" {
		t.Fatalf("player TOTP step: %d %s, want 403 FORBIDDEN (players have no TOTP step)", r.status, r.raw)
	}
}
