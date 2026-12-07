//go:build integration

package auth_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"soussabet/backend/internal/settings"
)

func schema(t *testing.T, name string) *openapi3.Schema {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return doc.Components.Schemas[name].Value
}

// TestLoginContractMatchesFrontend: the bodies parse with the schemas the frontend's Zod is generated from.
func TestLoginContractMatchesFrontend(t *testing.T) {
	w := newWorld(t)
	r := w.browser("196.203.1.14", windows).login("22 123 456", "player-demo", false)
	if r.status != http.StatusOK || schema(t, "Session").VisitJSON(r.body) != nil {
		t.Fatalf("login = %d %s, want a Session", r.status, r.raw)
	}
	if r.body["accountId"] != w.player.PublicID || r.body["name"] != "Amira Ben Salah" || r.body["parentName"] != "0142 · Ariana Soghra" {
		t.Fatalf("session body = %v", r.body)
	}
	r = w.browser("41.226.10.77", iphone).login("22 123 456", "player-demo", false)
	details, _ := r.body["details"].(map[string]any)
	if r.status != http.StatusConflict || code(r) != "DEVICE_IN_USE" || schema(t, "DeviceConflict").VisitJSON(details) != nil {
		t.Fatalf("second device = %d %s, want 409 with a DeviceConflict", r.status, r.raw)
	}
	active, _ := details["activeDevice"].(map[string]any)
	if active["kind"] != "desktop" || active["ip"] != "196.203.•••.14" || !has(active["label"].(string), "Windows") {
		t.Fatalf("activeDevice = %v, want the Windows desktop with a masked IP", active)
	}
}

func TestInvalidCredentialsIdentical(t *testing.T) {
	w := newWorld(t)
	b := w.browser("196.203.1.14", windows)
	unknown, wrong := b.login("29 999 999", "player-demo", false), b.login("22 123 456", "not-it", false)
	if unknown.status != http.StatusUnauthorized || wrong.status != unknown.status || unknown.raw != wrong.raw || code(wrong) != "INVALID_CREDENTIALS" {
		t.Fatalf("unknown mobile %d %s vs wrong password %d %s: want the same 401", unknown.status, unknown.raw, wrong.status, wrong.raw)
	}
}

func TestSecondDeviceRefused(t *testing.T) {
	w := newWorld(t)
	w.setSignIn(settings.SignIn{OneDevice: true, OneIP: true, SecondDevice: "refuse"})
	first := w.browser("196.203.1.14", windows)
	first.login("22 123 456", "player-demo", false)
	if r := w.browser("41.226.10.77", iphone).login("22 123 456", "player-demo", false); r.status != http.StatusConflict {
		t.Fatalf("second device: %d, want 409", r.status)
	}
	if r := first.do(http.MethodGet, "/api/session", nil); r.status != http.StatusOK {
		t.Fatalf("the first device after a refused second one: %d %s, want still signed in", r.status, r.raw)
	}
}

// TestKickRequiresSmsCode: by default ("sign the first device out", user 2026-11-26) the second device gets an SMS
// code; the right code signs the first one out (SIGNED_OUT_ELSEWHERE) and this one in.
func TestKickRequiresSmsCode(t *testing.T) {
	w := newWorld(t)
	first, second := w.browser("196.203.1.14", windows), w.browser("41.226.10.77", iphone)
	first.login("22 123 456", "player-demo", false)
	r := second.login("22 123 456", "player-demo", false)
	details, _ := r.body["details"].(map[string]any)
	challenge, _ := details["takeoverChallengeId"].(string)
	if r.status != http.StatusConflict || challenge == "" {
		t.Fatalf("second device with kick: %d %s, want 409 with takeoverChallengeId", r.status, r.raw)
	}
	if bad := second.do(http.MethodPost, "/api/auth/device-takeover", map[string]any{"challengeId": challenge, "code": "000000", "remember": false}); bad.status == http.StatusOK {
		t.Fatal("a wrong code took the account over")
	}
	r = second.do(http.MethodPost, "/api/auth/device-takeover", map[string]any{"challengeId": challenge, "code": w.lastCode("+21622123456"), "remember": false})
	if r.status != http.StatusOK {
		t.Fatalf("takeover with the right code: %d %s", r.status, r.raw)
	}
	if r := second.do(http.MethodGet, "/api/session", nil); r.status != http.StatusOK {
		t.Fatalf("new device: %d, want signed in", r.status)
	}
	if r := first.do(http.MethodGet, "/api/session", nil); r.status != http.StatusUnauthorized || reason(r) != "SIGNED_OUT_ELSEWHERE" {
		t.Fatalf("old device: %d %s, want 401 SIGNED_OUT_ELSEWHERE", r.status, r.raw)
	}
}

func TestSameDeviceReLoginReplacesSession(t *testing.T) {
	w := newWorld(t)
	b := w.browser("196.203.1.14", windows)
	b.login("22 123 456", "player-demo", false)
	old := b.cookies["__Host-sb_sess"]
	if r := b.login("22 123 456", "player-demo", true); r.status != http.StatusOK || b.cookies["__Host-sb_sess"] == old {
		t.Fatalf("same device again: %d, want a new session", r.status)
	}
	var live int
	if err := w.pool.QueryRow(context.Background(), `SELECT count(*) FROM sessions WHERE account_id = $1 AND revoked_at IS NULL`, w.player.ID).Scan(&live); err != nil || live != 1 {
		t.Fatalf("live sessions = %d, %v; want 1", live, err)
	}
}

// TestIPChangeKeepsSessionByDefault (user, 2026-12-07): mobile networks change IPs often, so a new one doesn't sign
// the player out.
func TestIPChangeKeepsSessionByDefault(t *testing.T) {
	w := newWorld(t)
	b := w.browser("196.203.1.14", windows)
	b.login("22 123 456", "player-demo", false)
	b.ip = "196.203.1.99"
	if r := b.do(http.MethodGet, "/api/session", nil); r.status != http.StatusOK {
		t.Fatalf("after an IP change: %d %s, want still signed in", r.status, r.raw)
	}
}

// TestIPChangeEndsSessionWithReason is Review Focus #4: with "one IP" on, a new IP ends the session with IP_CHANGED,
// not a silent loop.
func TestIPChangeEndsSessionWithReason(t *testing.T) {
	w := newWorld(t)
	w.setSignIn(settings.SignIn{OneDevice: true, OneIP: true, SecondDevice: "kick"})
	b := w.browser("196.203.1.14", windows)
	b.login("22 123 456", "player-demo", false)
	b.ip = "196.203.1.99"
	if r := b.do(http.MethodGet, "/api/session", nil); r.status != http.StatusUnauthorized || code(r) != "UNAUTHENTICATED" || reason(r) != "IP_CHANGED" {
		t.Fatalf("after an IP change: %d %s, want 401 IP_CHANGED", r.status, r.raw)
	}
	b.ip = "196.203.1.14"
	if r := b.do(http.MethodGet, "/api/session", nil); r.status != http.StatusUnauthorized {
		t.Fatal("going back to the first IP revived the session")
	}
	if r := b.login("22 123 456", "player-demo", false); r.status != http.StatusOK {
		t.Fatalf("signing in again after IP_CHANGED: %d %s", r.status, r.raw)
	}
}

func TestCSRFOriginRequired(t *testing.T) {
	w := newWorld(t)
	b := w.browser("196.203.1.14", windows)
	b.origin = "https://evil.example"
	if r := b.login("22 123 456", "player-demo", false); r.status != http.StatusForbidden || code(r) != "FORBIDDEN" {
		t.Fatalf("login from another origin: %d %s, want 403 FORBIDDEN", r.status, r.raw)
	}
}

func TestPausedAccountRefused(t *testing.T) {
	w := newWorld(t)
	if _, err := w.super.Exec(context.Background(), `UPDATE accounts SET status = 'paused' WHERE id = $1`, w.player.ID); err != nil {
		t.Fatal(err)
	}
	r := w.browser("196.203.1.14", windows).login("22 123 456", "player-demo", false)
	if r.status != http.StatusUnauthorized || code(r) != "INVALID_CREDENTIALS" {
		t.Fatalf("paused account: %d %s, want 401 INVALID_CREDENTIALS", r.status, r.raw)
	}
}

func TestSignInEventsRecorded(t *testing.T) {
	w := newWorld(t)
	b := w.browser("196.203.1.14", windows)
	b.login("22 123 456", "wrong", false)
	b.login("22 123 456", "player-demo", false)
	w.browser("41.226.10.77", iphone).login("22 123 456", "player-demo", false)
	rows, err := w.pool.Query(context.Background(), `SELECT result FROM sign_in_events WHERE account_id = $1 ORDER BY id`, w.player.ID)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		got = append(got, s)
	}
	if len(got) != 3 || got[0] != "invalid_credentials" || got[1] != "ok" || got[2] != "device_in_use" {
		t.Fatalf("sign-in events = %v, want invalid_credentials, ok, device_in_use", got)
	}
	var ref string
	if err := w.pool.QueryRow(context.Background(), `SELECT ref FROM sign_in_events ORDER BY id LIMIT 1`).Scan(&ref); err != nil || !has(ref, "SI-") {
		t.Fatalf("ref = %q, %v; want SI-…", ref, err)
	}
}

func TestLoginRateLimited(t *testing.T) {
	w := newWorld(t)
	b := w.browser("196.203.1.14", windows)
	for range 5 {
		b.login("22 123 456", "wrong", false)
	}
	r := b.login("22 123 456", "player-demo", false)
	if r.status != http.StatusTooManyRequests || code(r) != "RATE_LIMITED" || r.header.Get("Retry-After") == "" {
		t.Fatalf("6th attempt in 15 min: %d %s (Retry-After %q), want 429", r.status, r.raw, r.header.Get("Retry-After"))
	}
}

func TestLogout(t *testing.T) {
	w := newWorld(t)
	b := w.browser("196.203.1.14", windows)
	b.login("22 123 456", "player-demo", false)
	if r := b.do(http.MethodPost, "/api/auth/logout", nil); r.status != http.StatusNoContent {
		t.Fatalf("logout: %d %s", r.status, r.raw)
	}
	if r := b.do(http.MethodGet, "/api/session", nil); r.status != http.StatusUnauthorized || reason(r) != "NO_SESSION" {
		t.Fatalf("after logout: %d %s, want 401 NO_SESSION", r.status, r.raw)
	}
	if r := w.browser("41.226.10.77", iphone).login("22 123 456", "player-demo", false); r.status != http.StatusOK {
		t.Fatalf("another device after logout: %d, want signed in", r.status)
	}
}

// Staff sign in on the office host only, behind Cloudflare Access (user decision 2026-11-03): on the player host a
// staff password gets the wrong-password answer, so it can't be tried outside Access.
func TestStaffRefusedOnPlayerHost(t *testing.T) {
	w := newWorld(t)
	r := w.browser("196.203.1.14", windows).login("50 000 003", "admin-demo", false)
	if r.status != http.StatusUnauthorized || code(r) != "INVALID_CREDENTIALS" {
		t.Fatalf("staff login on the player host: %d %s, want 401 INVALID_CREDENTIALS", r.status, r.raw)
	}
}

// In dev (Codes.Dev) staff skip their authenticator: signed in at once, and step-ups pass without enrolment.
func TestDevStaffSkipTOTP(t *testing.T) {
	w := newWorld(t)
	w.svc.Codes.Dev = true
	if r := w.office().login("50 000 001", "owner-demo", false); r.status != http.StatusOK {
		t.Fatalf("dev owner login: %d %s, want 200", r.status, r.raw)
	}
	if err := w.svc.VerifyTOTP(context.Background(), w.pool, w.owner.ID, ""); err != nil {
		t.Fatalf("dev step-up without an authenticator: %v", err)
	}
}

func TestStaffLoginStopsAtTOTP(t *testing.T) {
	w := newWorld(t)
	b := w.office()
	if r := b.login("50 000 003", "admin-demo", false); r.status != http.StatusUnauthorized || code(r) != "TOTP_REQUIRED" {
		t.Fatalf("staff login: %d %s, want 401 TOTP_REQUIRED", r.status, r.raw)
	}
	if r := b.do(http.MethodGet, "/api/session", nil); r.status != http.StatusUnauthorized || code(r) != "TOTP_REQUIRED" {
		t.Fatalf("staff session before TOTP: %d %s, want 401 TOTP_REQUIRED", r.status, r.raw)
	}
}
