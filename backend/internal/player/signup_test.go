//go:build integration

package player_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/settings"
)

// TestCountersByGovernorate (plan Task 7.2): sign-up lists the active counters of the chosen governorate.
func TestCountersByGovernorate(t *testing.T) {
	w := newWorld(t)
	b := w.browser("196.203.1.20")
	ids := func(governorate string) []string {
		r := b.Do(http.MethodGet, "/api/counters?governorate="+governorate, nil, "")
		if r.Status != http.StatusOK {
			t.Fatalf("%s: %d %s", governorate, r.Status, r.Raw)
		}
		var out []string
		for _, c := range r.Body["counters"].([]any) {
			m := c.(map[string]any)
			out = append(out, fmt.Sprint(m["id"], " ", m["name"], " ", m["address"], " ", m["openingHours"]))
		}
		return out
	}
	if got := ids("Ariana"); len(got) != 1 || got[0] != "0142 Ariana Soghra Ariana Soghra street 9:00–22:00" {
		t.Errorf("Ariana = %q, want 0142 only (the paused counter isn't listed)", got)
	}
	if got := ids("Tunis"); len(got) != 1 || got[0][:4] != "0143" {
		t.Errorf("Tunis = %q, want 0143", got)
	}
	if r := b.Do(http.MethodGet, "/api/counters", nil, ""); r.Status != http.StatusBadRequest {
		t.Errorf("no governorate: %d, want 400", r.Status)
	}
}

// TestSignupNeedsVerifiedMobile: only a code texted to the mobile proves it, and the proof expires.
func TestSignupNeedsVerifiedMobile(t *testing.T) {
	w := newWorld(t)
	b := w.browser("196.203.1.21")

	id := w.challenge(b, "22 123 456")
	r := b.Do(http.MethodPost, "/api/signup/mobile-challenges/"+id+"/verify", map[string]any{"mobile": "22 999 999", "code": w.code("+21622123456")}, "")
	if r.Status != http.StatusBadRequest || r.Code() != "CODE_INVALID" {
		t.Fatalf("another mobile's code: %d %s, want 400 CODE_INVALID", r.Status, r.Raw)
	}

	for name, token := range map[string]string{"none": "", "forged": "k1.AAAA"} {
		if r := b.Do(http.MethodPost, "/api/signup", w.form(token, nil), ""); r.Status != http.StatusBadRequest || fields(r)["verificationToken"] == nil {
			t.Errorf("%s token: %d %s, want 400 on verificationToken", name, r.Status, r.Raw)
		}
	}

	token := w.verified(b)
	w.later.Store(int64(31 * time.Minute))
	if r := b.Do(http.MethodPost, "/api/signup", w.form(token, nil), ""); r.Status != http.StatusBadRequest || fields(r)["verificationToken"] == nil {
		t.Errorf("expired token: %d %s, want 400 on verificationToken", r.Status, r.Raw)
	}
	if n := w.count(`SELECT count(*) FROM accounts WHERE role = 'player'`); n != 1 {
		t.Errorf("players = %d, want only Yassine", n)
	}
}

// TestSignupCreatesPlayerUnderChosenCounter: the new player sits under the counter they chose, with their details
// sealed and their choices kept.
func TestSignupCreatesPlayerUnderChosenCounter(t *testing.T) {
	w := newWorld(t)
	b := w.browser("196.203.1.22")
	r := b.Do(http.MethodPost, "/api/signup", w.form(w.verified(b), nil), "")
	if r.Status != http.StatusOK || r.Body["role"] != "player" {
		t.Fatalf("sign-up: %d %s", r.Status, r.Raw)
	}
	var ok bool
	if err := w.pool.QueryRow(t.Context(), `
		SELECT a.parent_id = $1 AND a.ancestors = ARRAY[$2, $3, $1]::bigint[] AND a.display_name = 'Amira Ben Salah'
		   AND c.email_enc IS NOT NULL AND c.dob_enc IS NOT NULL AND p.governorate = 'Ariana' AND p.address_enc IS NOT NULL
		   AND pl.welcome_offer = 'sports' AND pl.marketing AND pl.terms_accepted_at IS NOT NULL AND pl.language = 'fr'
		FROM accounts a JOIN contacts c ON c.account_id = a.id JOIN account_profiles p ON p.account_id = a.id
		JOIN players pl ON pl.account_id = a.id
		WHERE a.role = 'player' AND a.id <> $4`, w.ariana.ID, w.owner.ID, w.sa.ID, w.yassine.ID).Scan(&ok); err != nil || !ok {
		t.Errorf("the new player: ok = %v, err = %v", ok, err)
	}
	if n := w.count(`SELECT count(*) FROM audit_log WHERE action = 'player.signup'`); n != 1 {
		t.Errorf("audit rows = %d, want 1", n)
	}
}

// TestSignupValidation: 18+, both names, an 8-character password, the terms ticked, a counter of the governorate.
func TestSignupValidation(t *testing.T) {
	w := newWorld(t)
	b := w.browser("196.203.1.23")
	token := w.verified(b)
	for field, edit := range map[string]func(map[string]any){
		"dob":           func(f map[string]any) { f["dob"] = time.Now().AddDate(-17, 0, 0).Format(time.DateOnly) },
		"firstName":     func(f map[string]any) { f["firstName"] = " " },
		"lastName":      func(f map[string]any) { f["lastName"] = "" },
		"password":      func(f map[string]any) { f["password"] = "short" },
		"termsAccepted": func(f map[string]any) { f["termsAccepted"] = false },
		"governorate":   func(f map[string]any) { f["governorate"] = "" },
		"address":       func(f map[string]any) { f["address"] = "" },
		"email":         func(f map[string]any) { f["email"] = "not an email" },
		"offer":         func(f map[string]any) { f["offer"] = "poker" },
		"counterId":     func(f map[string]any) { f["counterId"] = "0143" }, // Tunis, not Ariana
	} {
		r := b.Do(http.MethodPost, "/api/signup", w.form(token, edit), "")
		if r.Status != http.StatusBadRequest || fields(r)[field] == nil {
			t.Errorf("bad %s: %d %s, want 400 on %s", field, r.Status, r.Raw, field)
		}
	}
	if r := b.Do(http.MethodPost, "/api/signup", w.form(token, func(f map[string]any) { f["counterId"] = w.paused.PublicID }), ""); fields(r)["counterId"] == nil {
		t.Errorf("a paused counter: %d %s, want 400 on counterId", r.Status, r.Raw)
	}
	if n := w.count(`SELECT count(*) FROM accounts WHERE role = 'player'`); n != 1 {
		t.Errorf("players = %d, want only Yassine", n)
	}
}

// TestMobileTakenOnlyAfterOTP: asking for a code looks the same for any mobile; only someone holding the phone
// learns that it's already registered.
func TestMobileTakenOnlyAfterOTP(t *testing.T) {
	w := newWorld(t)
	b := w.browser("196.203.1.24")
	taken := b.Do(http.MethodPost, "/api/signup/mobile-challenges", map[string]any{"mobile": "50 482 917", "turnstileToken": "ok"}, "")
	fresh := b.Do(http.MethodPost, "/api/signup/mobile-challenges", map[string]any{"mobile": "22 123 456", "turnstileToken": "ok"}, "")
	if taken.Status != fresh.Status || len(taken.Body) != len(fresh.Body) {
		t.Fatalf("a registered mobile answers %d %s, a new one %d %s: they must look alike", taken.Status, taken.Raw, fresh.Status, fresh.Raw)
	}
	id, _ := taken.Body["challengeId"].(string)
	r := b.Do(http.MethodPost, "/api/signup/mobile-challenges/"+id+"/verify", map[string]any{"mobile": "50 482 917", "code": w.code("+21650482917")}, "")
	if r.Status != http.StatusConflict || r.Code() != "CONFLICT" || r.Body["details"].(map[string]any)["reason"] != "MOBILE_TAKEN" {
		t.Errorf("verified registered mobile: %d %s, want 409 CONFLICT MOBILE_TAKEN", r.Status, r.Raw)
	}
}

// TestSignupStartsSession: sign-up signs the player in on this browser, and the one-device rule then applies.
func TestSignupStartsSession(t *testing.T) {
	w := newWorld(t)
	b := w.browser("196.203.1.25")
	if r := b.Do(http.MethodPost, "/api/signup", w.form(w.verified(b), nil), ""); r.Status != http.StatusOK {
		t.Fatalf("sign-up: %d %s", r.Status, r.Raw)
	}
	if r := b.Do(http.MethodGet, "/api/session", nil, ""); r.Status != http.StatusOK || r.Body["role"] != "player" {
		t.Errorf("session after sign-up: %d %s", r.Status, r.Raw)
	}
	other := w.browser("196.203.1.26")
	r := other.Do(http.MethodPost, "/api/auth/login", map[string]any{"mobile": "22 123 456", "password": "Bulldog-7392", "turnstileToken": "ok"}, "")
	if r.Status != http.StatusConflict || r.Code() != "DEVICE_IN_USE" {
		t.Errorf("a second device: %d %s, want 409 DEVICE_IN_USE", r.Status, r.Raw)
	}
}

// TestVerificationStepsAfterSignup: after sign-up the mobile and personal details are done; proof of address isn't.
func TestVerificationStepsAfterSignup(t *testing.T) {
	w := newWorld(t)
	b := w.browser("196.203.1.27")
	if r := b.Do(http.MethodPost, "/api/signup", w.form(w.verified(b), nil), ""); r.Status != http.StatusOK {
		t.Fatalf("sign-up: %d %s", r.Status, r.Raw)
	}
	if n := w.count(`SELECT count(*) FROM players p JOIN accounts a ON a.id = p.account_id
		WHERE a.id <> $1 AND p.details_locked_at IS NOT NULL AND p.verified_at IS NULL`, w.yassine.ID); n != 1 {
		t.Errorf("details locked, not verified: %d rows, want 1", n)
	}
	if n := w.count(`SELECT count(*) FROM verification_documents`); n != 0 {
		t.Errorf("documents = %d, want none yet", n)
	}
}

// TestOTPSendRateLimited: 5 codes an hour per mobile (spec §10.4) and 300 per IP, then 429 with Retry-After.
func TestOTPSendRateLimited(t *testing.T) {
	w := newWorld(t)
	ask := func(b *authtest.Browser, mobile string) authtest.Reply {
		return b.Do(http.MethodPost, "/api/signup/mobile-challenges", map[string]any{"mobile": mobile, "turnstileToken": "ok"}, "")
	}
	b := w.browser("196.203.1.28")
	for i := range 5 {
		if r := ask(b, "22 123 456"); r.Status != http.StatusCreated {
			t.Fatalf("code %d: %d %s", i+1, r.Status, r.Raw)
		}
	}
	if r := ask(w.browser("196.203.1.29"), "22 123 456"); r.Status != http.StatusTooManyRequests || r.Header.Get("Retry-After") == "" {
		t.Errorf("6th code for the mobile: %d %s, want 429 with Retry-After", r.Status, r.Raw)
	}
	for i := range 295 {
		if r := ask(b, fmt.Sprintf("22 %03d 000", i)); r.Status != http.StatusCreated {
			t.Fatalf("mobile %d from the IP: %d %s", i, r.Status, r.Raw)
		}
	}
	if r := ask(b, "22 300 000"); r.Status != http.StatusTooManyRequests {
		t.Errorf("301st code from one IP: %d %s, want 429", r.Status, r.Raw)
	}
}

// TestSignupSMSCapPerIPPerDay: the owner's daily cap per IP (spec §5.15, against SMS pumping) stops sign-up codes
// from one IP; other IPs still get theirs.
func TestSignupSMSCapPerIPPerDay(t *testing.T) {
	w := newWorld(t)
	two := 2
	w.set(func(s *settings.Settings) { s.SMS.PerIPPerDay = &two })
	b := w.browser("196.203.1.30")
	for _, m := range []string{"22 400 001", "22 400 002"} {
		if r := b.Do(http.MethodPost, "/api/signup/mobile-challenges", map[string]any{"mobile": m, "turnstileToken": "ok"}, ""); r.Status != http.StatusCreated {
			t.Fatalf("%s: %d %s", m, r.Status, r.Raw)
		}
	}
	r := b.Do(http.MethodPost, "/api/signup/mobile-challenges", map[string]any{"mobile": "22 400 003", "turnstileToken": "ok"}, "")
	if d, _ := r.Body["details"].(map[string]any); r.Status != http.StatusConflict || r.Code() != "LIMIT_REACHED" || d["limit"] != "SMS_CAP" {
		t.Errorf("3rd code from the IP today: %d %s, want 409 LIMIT_REACHED SMS_CAP", r.Status, r.Raw)
	}
	if r := w.browser("196.203.1.31").Do(http.MethodPost, "/api/signup/mobile-challenges", map[string]any{"mobile": "22 400 003", "turnstileToken": "ok"}, ""); r.Status != http.StatusCreated {
		t.Errorf("another IP: %d %s, want 201", r.Status, r.Raw)
	}
}
