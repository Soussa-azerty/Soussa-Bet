//go:build integration

package auth_test

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/notify"
	"soussabet/backend/internal/settings"
)

func (w *world) setResetMode(mode string) {
	w.t.Helper()
	s := settings.Defaults()
	s.PasswordReset.Mode = &mode
	err := db.WithTx(context.Background(), w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		_, err := settings.Update(context.Background(), tx, w.owner.ID, netip.Addr{}, s)
		return err
	})
	if err != nil {
		w.t.Fatal(err)
	}
}

// sms sends the queue through a fake provider and returns what reached mobile.
func (w *world) sms(mobile string) []string {
	w.t.Helper()
	fake := &notify.FakeSender{}
	if _, err := w.svc.SMS.Dispatch(context.Background(), w.pool, fake); err != nil {
		w.t.Fatal(err)
	}
	var texts []string
	for _, m := range fake.Messages() {
		if m.To == mobile {
			texts = append(texts, m.Text)
		}
	}
	return texts
}

func (w *world) count(sql string, args ...any) int {
	w.t.Helper()
	var n int
	if err := w.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

// ownerSignedIn is the owner on the office host, password and TOTP done.
func (w *world) ownerSignedIn() *browser {
	w.t.Helper()
	b := w.office()
	enroll(w.t, b, "50 000 001", "owner-demo")
	return b
}

func resetRequest(b *browser, mobile string) reply {
	return b.do(http.MethodPost, "/api/auth/password-reset-requests", map[string]string{"mobile": mobile})
}

func TestResetRequestSameAnswerForUnknownMobile(t *testing.T) {
	w := newWorld(t)
	b := w.browser("196.203.1.14", windows)
	known, unknown := resetRequest(b, "22 123 456"), resetRequest(b, "29 999 456")
	for _, r := range []reply{known, unknown} {
		ref, _ := r.body["reference"].(string)
		if r.status != http.StatusAccepted || schema(t, "PasswordResetAccepted").VisitJSON(r.body) != nil ||
			r.body["maskedMobile"] != "+216 •• ••• 456" || !regexp.MustCompile(`^PW-\d+$`).MatchString(ref) {
			t.Fatalf("reset request: %d %s, want 202 PasswordResetAccepted masked to 456", r.status, r.raw)
		}
	}
	if !slices.Equal(slices.Sorted(maps.Keys(known.body)), slices.Sorted(maps.Keys(unknown.body))) || known.body["maskedMobile"] != unknown.body["maskedMobile"] {
		t.Fatalf("answers differ in shape: %s vs %s", known.raw, unknown.raw)
	}
	if got := w.sms("+21629999456"); len(got) != 0 {
		t.Fatalf("an unknown mobile was texted: %v", got)
	}
}

func TestAutoModeSetsAndTextsPassword(t *testing.T) {
	w := newWorld(t)
	w.setResetMode("auto")
	player := w.browser("196.203.1.14", windows)
	player.login("22 123 456", "player-demo", false)
	if r := resetRequest(w.browser("41.226.10.77", iphone), "22 123 456"); r.status != http.StatusAccepted {
		t.Fatalf("reset request: %d %s", r.status, r.raw)
	}
	texts := w.sms("+21622123456")
	password := ""
	if len(texts) == 1 {
		password = regexp.MustCompile(`[A-Z][a-z]+-\d{4}-[A-Z][a-z]+`).FindString(texts[0])
	}
	if password == "" {
		t.Fatalf("SMS = %v, want one with a new Word-NNNN-Word password", texts)
	}
	if r := player.do(http.MethodGet, "/api/session", nil); r.status != http.StatusUnauthorized {
		t.Fatalf("the old session after a reset: %d, want signed out", r.status)
	}
	if r := player.login("22 123 456", "player-demo", false); r.status != http.StatusUnauthorized {
		t.Fatal("the old password still works")
	}
	if r := player.login("22 123 456", password, false); r.status != http.StatusOK {
		t.Fatalf("the texted password: %d %s, want signed in", r.status, r.raw)
	}
	if n := w.count(`SELECT count(*) FROM password_reset_requests WHERE account_id = $1 AND status = 'done' AND ref LIKE 'PW-%'`, w.player.ID); n != 1 {
		t.Fatalf("%d done PW- rows, want 1", n)
	}
}

func TestQueueModeListsForOwner(t *testing.T) {
	w := newWorld(t) // no mode set: requests wait in the queue
	resetRequest(w.browser("41.226.10.77", iphone), "22 123 456")
	resetRequest(w.browser("41.226.10.77", iphone), "50 000 001") // the owner's: nobody can reset it, so it isn't listed
	if got := w.sms("+21622123456"); len(got) != 0 {
		t.Fatalf("queue mode texted %v", got)
	}
	owner := w.ownerSignedIn()
	r := owner.do(http.MethodGet, "/api/office/password-reset-requests", nil)
	items, _ := r.body["items"].([]any)
	if r.status != http.StatusOK || len(items) != 1 {
		t.Fatalf("queue: %d %s, want the player's request only", r.status, r.raw)
	}
	item, _ := items[0].(map[string]any)
	if item["accountId"] != w.player.PublicID || item["name"] != "Amira Ben Salah" {
		t.Fatalf("queued item = %v", item)
	}
	sa := w.office()
	sa.ip = "196.203.1.30"
	enroll(t, sa, "50 000 002", "super-demo")
	if r := sa.do(http.MethodGet, "/api/office/password-reset-requests", nil); r.status != http.StatusForbidden {
		t.Fatalf("super admin reads the queue: %d, want 403", r.status)
	}
}

func TestStaffResetRevokesSessionsAndLogs(t *testing.T) {
	w := newWorld(t)
	player := w.browser("196.203.1.14", windows)
	player.login("22 123 456", "player-demo", false)
	resetRequest(w.browser("41.226.10.77", iphone), "22 123 456") // waits in the queue
	owner := w.ownerSignedIn()
	r := owner.do(http.MethodPost, "/api/office/accounts/"+w.player.PublicID+"/password", map[string]any{"generate": true, "sendSms": true})
	password, _ := r.body["password"].(string)
	if r.status != http.StatusOK || !regexp.MustCompile(`^[A-Z][a-z]+-\d{4}-[A-Z][a-z]+$`).MatchString(password) {
		t.Fatalf("staff reset: %d %s, want the generated password", r.status, r.raw)
	}
	if r := player.do(http.MethodGet, "/api/session", nil); r.status != http.StatusUnauthorized || reason(r) != "SIGNED_OUT_ELSEWHERE" {
		t.Fatalf("player after the reset: %d %s, want SIGNED_OUT_ELSEWHERE", r.status, r.raw)
	}
	if texts := w.sms("+21622123456"); len(texts) != 1 || !has(texts[0], password) {
		t.Fatalf("SMS = %v, want the new password", texts)
	}
	if n := w.count(`SELECT count(*) FROM password_reset_requests WHERE kind = 'staff' AND account_id = $1 AND handled_by = $2`, w.player.ID, w.owner.ID); n != 1 {
		t.Fatalf("%d staff PW- rows, want 1", n)
	}
	if n := w.count(`SELECT count(*) FROM password_reset_requests WHERE kind = 'request' AND status = 'queued'`); n != 0 {
		t.Fatalf("%d requests still queued after the staff reset, want 0", n)
	}
	var after string
	if err := w.pool.QueryRow(context.Background(), `SELECT after::text FROM audit_log WHERE action = 'password.reset' AND target_id = $1`, w.player.ID).Scan(&after); err != nil || has(after, password) {
		t.Fatalf("audit row %q, %v; want one, without the password", after, err)
	}
	if r := owner.do(http.MethodPost, "/api/office/accounts/P-999999/password", map[string]any{"generate": true}); r.status != http.StatusNotFound {
		t.Fatalf("unknown account: %d, want 404", r.status)
	}
}

// A mobile at its daily SMS cap can't be texted a new password: the reset is refused whole, and works without the SMS.
func TestStaffResetAtSMSCap(t *testing.T) {
	w := newWorld(t)
	one, s := 1, settings.Defaults()
	s.SMS.PerMobilePerDay = &one
	if err := db.WithTx(context.Background(), w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		_, err := settings.Update(context.Background(), tx, w.owner.ID, netip.Addr{}, s)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	owner := w.ownerSignedIn()
	reset := func(password string, sms bool) reply {
		return owner.do(http.MethodPost, "/api/office/accounts/"+w.player.PublicID+"/password", map[string]any{"newPassword": password, "sendSms": sms})
	}
	if r := reset("Medina-4821-Sfax", true); r.status != http.StatusOK {
		t.Fatalf("the day's first SMS: %d %s, want 200", r.status, r.raw)
	}
	r := reset("Kennel-2651-Ari", true)
	if d, _ := r.body["details"].(map[string]any); r.status != http.StatusConflict || code(r) != "LIMIT_REACHED" || d["limit"] != "SMS_CAP" {
		t.Fatalf("past the cap: %d %s, want 409 LIMIT_REACHED SMS_CAP", r.status, r.raw)
	}
	if r := w.browser("196.203.1.14", windows).login("22 123 456", "Medina-4821-Sfax", false); r.status != http.StatusOK {
		t.Fatalf("the password before the refused reset: %d %s, want it unchanged", r.status, r.raw)
	}
	if r := reset("Kennel-2651-Ari", false); r.status != http.StatusOK {
		t.Fatalf("without the SMS: %d %s, want 200", r.status, r.raw)
	}
}

func TestStaffResetOnlyBelow(t *testing.T) {
	w := newWorld(t)
	admin := w.office()
	enroll(t, admin, "50 000 003", "admin-demo")
	if r := admin.do(http.MethodPost, "/api/office/accounts/"+w.player.PublicID+"/password", map[string]any{"generate": true}); r.status != http.StatusForbidden {
		t.Fatalf("a counter resets a player: %d, want 403 (owner and super admins only)", r.status)
	}
	sa := w.office()
	sa.ip = "196.203.1.30"
	enroll(t, sa, "50 000 002", "super-demo")
	if r := sa.do(http.MethodPost, "/api/office/accounts/OWNER/password", map[string]any{"generate": true}); r.status != http.StatusNotFound {
		t.Fatalf("a super admin resets the owner: %d, want 404", r.status)
	}
	if r := sa.do(http.MethodPost, "/api/office/accounts/SA-01/password", map[string]any{"generate": true}); r.status != http.StatusNotFound {
		t.Fatalf("a super admin resets itself here: %d, want 404 (only accounts below)", r.status)
	}
	if r := sa.do(http.MethodPost, "/api/office/accounts/"+w.player.PublicID+"/password", map[string]any{"newPassword": "short"}); r.status != http.StatusBadRequest {
		t.Fatalf("a 5-character password: %d, want 400", r.status)
	}
	if r := sa.do(http.MethodPost, "/api/office/accounts/"+w.player.PublicID+"/password", map[string]any{"newPassword": "Medina-4821-Sfax"}); r.status != http.StatusOK {
		t.Fatalf("SA-01 resets its counter's player: %d %s, want 200", r.status, r.raw)
	}
}

// A staff reset of a staff account also clears its authenticator, so someone who lost their phone can enrol again.
func TestStaffResetClearsTOTP(t *testing.T) {
	w := newWorld(t)
	admin := w.office()
	admin.ip = "196.203.1.60"
	enroll(t, admin, "50 000 003", "admin-demo")
	admin.do(http.MethodPost, "/api/auth/logout", nil)
	owner := w.ownerSignedIn()
	owner.do(http.MethodPost, "/api/office/accounts/0142/password", map[string]any{"newPassword": "Kennel-2651-Ari"})
	r := admin.login("50 000 003", "Kennel-2651-Ari", false)
	details, _ := r.body["details"].(map[string]any)
	if code(r) != "TOTP_REQUIRED" || details["enrolled"] != false {
		t.Fatalf("staff login after a reset: %d %s, want TOTP_REQUIRED with enrolled false", r.status, r.raw)
	}
	if r := admin.do(http.MethodPost, "/api/office/me/totp/enroll", nil); r.status != http.StatusOK {
		t.Fatalf("enrolling again: %d %s", r.status, r.raw)
	}
}

func TestMustChangeFlow(t *testing.T) {
	w := newWorld(t)
	owner := w.ownerSignedIn()
	owner.do(http.MethodPost, "/api/office/accounts/"+w.player.PublicID+"/password", map[string]any{"newPassword": "Medina-4821-Sfax", "mustChange": true})
	b := w.browser("196.203.1.14", windows)
	if r := b.login("22 123 456", "Medina-4821-Sfax", false); r.status != http.StatusForbidden || code(r) != "MUST_CHANGE_PASSWORD" {
		t.Fatalf("login after a forced reset: %d %s, want 403 MUST_CHANGE_PASSWORD", r.status, r.raw)
	}
	if r := b.do(http.MethodPost, "/api/auth/password", map[string]string{"newPassword": "short"}); r.status != http.StatusBadRequest {
		t.Fatalf("a 5-character password: %d, want 400", r.status)
	}
	if r := b.do(http.MethodPost, "/api/auth/password", map[string]string{"newPassword": "my-own-Password-9"}); r.status != http.StatusOK {
		t.Fatalf("choosing a password: %d %s, want signed in", r.status, r.raw)
	}
	if r := b.do(http.MethodGet, "/api/session", nil); r.status != http.StatusOK {
		t.Fatalf("after the change: %d, want signed in", r.status)
	}
	b.do(http.MethodPost, "/api/auth/logout", nil)
	if r := b.login("22 123 456", "my-own-Password-9", false); r.status != http.StatusOK {
		t.Fatalf("the chosen password: %d %s", r.status, r.raw)
	}
}

func TestPlayerCannotChangeOwnPassword(t *testing.T) {
	w := newWorld(t)
	b := w.browser("196.203.1.14", windows)
	b.login("22 123 456", "player-demo", false)
	if r := b.do(http.MethodPost, "/api/auth/password", map[string]string{"newPassword": "my-own-Password-9"}); r.status != http.StatusForbidden || code(r) != "FORBIDDEN" {
		t.Fatalf("player changes own password: %d %s, want 403 FORBIDDEN", r.status, r.raw)
	}
}

func TestResetRateLimited(t *testing.T) {
	w := newWorld(t)
	w.setResetMode("auto")
	b := w.browser("41.226.10.77", iphone)
	for i := range 4 {
		if r := resetRequest(b, "22 123 456"); r.status != http.StatusAccepted {
			t.Fatalf("request %d: %d, want 202 every time", i+1, r.status)
		}
	}
	if texts := w.sms("+21622123456"); len(texts) != 3 {
		t.Fatalf("%d SMS for 4 requests in a day, want 3", len(texts))
	}
	if n := w.count(`SELECT count(*) FROM password_reset_requests WHERE status = 'limited'`); n != 1 {
		t.Fatalf("%d limited PW- rows, want 1", n)
	}
}

// A flood of reset requests from one IP (many mobiles) gets 429 before it writes rows or texts anyone; the answer is
// per IP, so it says nothing about which mobiles have accounts.
func TestResetRateLimitedPerIP(t *testing.T) {
	w := newWorld(t)
	b := w.browser("41.226.10.77", iphone)
	for i := range 300 {
		if r := resetRequest(b, fmt.Sprintf("29 %03d %03d", i, i)); r.status != http.StatusAccepted {
			t.Fatalf("request %d: %d, want 202", i+1, r.status)
		}
	}
	r := resetRequest(b, "29 999 999")
	if r.status != http.StatusTooManyRequests || r.header.Get("Retry-After") == "" {
		t.Fatalf("301st request from one IP in an hour: %d %s, want 429 with Retry-After", r.status, r.raw)
	}
	if n := w.count(`SELECT count(*) FROM password_reset_requests`); n != 300 {
		t.Fatalf("%d PW- rows, want 300 (the refused request writes none)", n)
	}
	if r := resetRequest(w.browser("196.203.1.14", windows), "29 999 999"); r.status != http.StatusAccepted {
		t.Fatalf("another IP: %d, want 202", r.status)
	}
}

func TestMakePassword(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		p := auth.MakePassword()
		if !regexp.MustCompile(`^[A-Z][a-z]+-[1-9]\d{3}-[A-Z][a-z]+$`).MatchString(p) {
			t.Fatalf("MakePassword = %q, want Word-NNNN-Word", p)
		}
		seen[p] = true
	}
	if len(seen) < 150 {
		t.Fatalf("only %d different passwords in 200", len(seen))
	}
}
