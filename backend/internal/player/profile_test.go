//go:build integration

package player_test

import (
	"net/http"
	"strings"
	"testing"
	"unicode"

	"soussabet/backend/internal/settings"
)

// TestMeShowsIdentityAndCounter (plan Task 7.3): GET /api/me opens the signed-in player's own sealed details, and
// nobody else's; staff and signed-out browsers get none.
func TestMeShowsIdentityAndCounter(t *testing.T) {
	w := newWorld(t)
	b := w.browser("196.203.1.40")
	if r := b.Do(http.MethodPost, "/api/signup", w.form(w.verified(b), nil), ""); r.Status != http.StatusOK {
		t.Fatalf("sign-up: %d %s", r.Status, r.Raw)
	}
	r := b.Do(http.MethodGet, "/api/me", nil, "")
	if r.Status != http.StatusOK {
		t.Fatalf("me: %d %s", r.Status, r.Raw)
	}
	for k, v := range map[string]any{"name": "Amira Ben Salah", "mobile": "+21622123456", "email": "amira@example.com", "dob": "1998-03-12",
		"governorate": "Ariana", "address": "12 rue de Marseille", "language": "fr", "oddsFormat": "decimal", "marketing": true,
		"welcomeOffer": "sports", "detailsLocked": true} {
		if r.Body[k] != v {
			t.Errorf("%s = %v, want %v", k, r.Body[k], v)
		}
	}
	c, _ := r.Body["counter"].(map[string]any)
	if c["id"] != "0142" || c["name"] != "Ariana Soghra" || c["address"] != "Ariana Soghra street" || c["openingHours"] != "9:00–22:00" {
		t.Errorf("counter = %v", c)
	}

	// Yassine, opened at the counter: his own mobile, and nothing he never gave.
	y := w.as(w.yassine, "196.203.1.41").Do(http.MethodGet, "/api/me", nil, "")
	if y.Status != http.StatusOK || y.Body["name"] != "Yassine Mansouri" || y.Body["mobile"] != "+21650482917" || y.Body["email"] != nil ||
		y.Body["dob"] != nil || y.Body["address"] != nil || y.Body["governorate"] != nil || y.Body["detailsLocked"] != false {
		t.Errorf("Yassine's me: %d %s", y.Status, y.Raw)
	}
	if strings.Contains(y.Raw, "amira") || strings.Contains(y.Raw, "22123456") {
		t.Errorf("Yassine sees Amira's details: %s", y.Raw)
	}

	if r := w.as(w.ariana, "196.203.1.42").Do(http.MethodGet, "/api/me", nil, ""); r.Status != http.StatusForbidden {
		t.Errorf("staff: %d %s, want 403", r.Status, r.Raw)
	}
	if r := w.browser("196.203.1.43").Do(http.MethodGet, "/api/me", nil, ""); r.Status != http.StatusUnauthorized {
		t.Errorf("signed out: %d %s, want 401", r.Status, r.Raw)
	}
}

// TestIdentityFieldsLocked: name, date of birth, governorate and mobile can't be changed online (spec §5.8:
// corrections go through the counter).
func TestIdentityFieldsLocked(t *testing.T) {
	w := newWorld(t)
	y := w.as(w.yassine, "196.203.1.44")
	for _, field := range []string{"firstName", "lastName", "name", "dob", "governorate", "mobile"} {
		if r := y.Do(http.MethodPatch, "/api/me", map[string]any{field: "1990-01-01"}, ""); r.Status != http.StatusBadRequest || r.Code() != "VALIDATION" {
			t.Errorf("PATCH %s: %d %s, want 400 VALIDATION", field, r.Status, r.Raw)
		}
	}
	if r := y.Do(http.MethodGet, "/api/me", nil, ""); r.Body["name"] != "Yassine Mansouri" || r.Body["dob"] != nil {
		t.Errorf("after the refused changes: %s", r.Raw)
	}
}

// TestPATCHAudited: the editable fields change, each refusal names its field, and the audit row says what changed
// without the personal data itself.
func TestPATCHAudited(t *testing.T) {
	w := newWorld(t)
	y := w.as(w.yassine, "196.203.1.45")
	for field, body := range map[string]map[string]any{
		"email": {"email": "not an email"}, "address": {"address": " "}, "language": {"language": "de"},
		"oddsFormat": {"oddsFormat": "american"},
	} {
		if r := y.Do(http.MethodPatch, "/api/me", body, ""); r.Status != http.StatusBadRequest || fields(r)[field] == nil {
			t.Errorf("bad %s: %d %s, want 400 on %s", field, r.Status, r.Raw, field)
		}
	}
	r := y.Do(http.MethodPatch, "/api/me", map[string]any{"email": "yassine@example.com", "address": "5 rue de Rome, Ariana",
		"oddsFormat": "fractional", "marketing": true}, "")
	if r.Status != http.StatusOK || r.Body["email"] != "yassine@example.com" || r.Body["address"] != "5 rue de Rome, Ariana" ||
		r.Body["oddsFormat"] != "fractional" || r.Body["marketing"] != true || r.Body["language"] != "fr" {
		t.Fatalf("PATCH: %d %s", r.Status, r.Raw)
	}
	if r := y.Do(http.MethodPatch, "/api/me", map[string]any{"email": ""}, ""); r.Status != http.StatusOK || r.Body["email"] != nil ||
		r.Body["address"] != "5 rue de Rome, Ariana" {
		t.Errorf("clearing the email: %d %s", r.Status, r.Raw)
	}
	var after string
	if err := w.pool.QueryRow(t.Context(), `SELECT coalesce(string_agg(after::text, ' '), '') FROM audit_log
		WHERE action = 'player.profile' AND actor_id = $1 AND target_id = $1`, w.yassine.ID).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if n := w.count(`SELECT count(*) FROM audit_log WHERE action = 'player.profile'`); n != 2 ||
		!strings.Contains(after, "address") || !strings.Contains(after, "oddsFormat") {
		t.Errorf("audit: %d rows, after %s; want 2 naming the changed fields", n, after)
	}
	if strings.Contains(after, "yassine@") || strings.Contains(after, "Rome") {
		t.Errorf("the audit row keeps personal data: %s", after)
	}
}

// TestLanguageDrivesSMSLanguage: once the player picks a language, their SMS come in it, whatever the language of
// the browser that caused them.
func TestLanguageDrivesSMSLanguage(t *testing.T) {
	w := newWorld(t)
	w.set(func(s *settings.Settings) {
		s.SignIn = settings.SignIn{OneDevice: true, OneIP: true, SecondDevice: "kick"}
	})
	y := w.as(w.yassine, "196.203.1.46")
	if r := y.Do(http.MethodPatch, "/api/me", map[string]any{"language": "ar"}, ""); r.Status != http.StatusOK || r.Body["language"] != "ar" {
		t.Fatalf("PATCH language: %d %s", r.Status, r.Raw)
	}
	// A second browser (no Accept-Language: French) signs in: the takeover code goes to Yassine's phone.
	r := w.browser("196.203.1.47").Do(http.MethodPost, "/api/auth/login", map[string]any{"mobile": "50 482 917", "password": "password-123", "turnstileToken": "ok"}, "")
	if r.Status != http.StatusConflict || r.Code() != "DEVICE_IN_USE" {
		t.Fatalf("second device: %d %s", r.Status, r.Raw)
	}
	texts := w.texts("+21650482917")
	if len(texts) != 1 || !strings.ContainsFunc(texts[0], func(c rune) bool { return unicode.Is(unicode.Arabic, c) }) {
		t.Errorf("takeover SMS = %q, want it in Arabic", texts)
	}
}
