//go:build integration

package player_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/cashout"
	"soussabet/backend/internal/player"
)

var (
	pngFile = append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{7}, 2000)...)
	htmlPNG = []byte("<html><script>alert(1)</script></html>")
)

func uploadURL(b *authtest.Browser, contentType string, size int64) authtest.Reply {
	return b.Do(http.MethodPost, "/api/me/verification/proof-of-address/upload-url", map[string]any{"contentType": contentType, "sizeBytes": size}, "")
}

func submit(b *authtest.Browser, key string) authtest.Reply {
	return b.Do(http.MethodPost, "/api/me/verification/proof-of-address", map[string]any{"objectKey": key}, "")
}

// upload gets an upload URL on b (declaring 1 MB, whatever body holds: R2 may not enforce it), PUTs body to it
// (the fake bucket) and submits it; it returns the key.
func (w *world) upload(b *authtest.Browser, body []byte) string {
	w.t.Helper()
	r := uploadURL(b, "image/png", 1<<20)
	key, _ := r.Body["objectKey"].(string)
	if r.Status != http.StatusOK || key == "" {
		w.t.Fatalf("upload URL: %d %s", r.Status, r.Raw)
	}
	w.store.Put(key, body)
	if r := submit(b, key); r.Status != http.StatusAccepted {
		w.t.Fatalf("submit: %d %s", r.Status, r.Raw)
	}
	return key
}

// check runs the upload check, as the worker does.
func (w *world) check() {
	w.t.Helper()
	if err := player.CheckUploads(context.Background(), w.pool, w.store, time.Now()); err != nil {
		w.t.Fatal(err)
	}
}

// document is the newest document's ID, status and reason.
func (w *world) document() (id int64, status, reason string) {
	w.t.Helper()
	if err := w.pool.QueryRow(context.Background(), `SELECT id, status, coalesce(reason, '') FROM verification_documents ORDER BY id DESC LIMIT 1`).
		Scan(&id, &status, &reason); err != nil {
		w.t.Fatal(err)
	}
	return id, status, reason
}

// signedUp is Amira, signed up online at 0142 (her details checked), signed in on her own browser.
func (w *world) signedUp() *authtest.Browser {
	w.t.Helper()
	b := w.browser("196.203.1.60")
	if r := b.Do(http.MethodPost, "/api/signup", w.form(w.verified(b), nil), ""); r.Status != http.StatusOK {
		w.t.Fatalf("sign-up: %d %s", r.Status, r.Raw)
	}
	return b
}

// TestUploadURLLimits (plan Task 7.4): JPG, PNG or PDF of at most 10 MB, a key under the player's own folder, a URL
// that lives 10 minutes.
func TestUploadURLLimits(t *testing.T) {
	w := newWorld(t)
	y := w.as(w.yassine, "196.203.1.50")
	for _, bad := range []struct {
		contentType string
		size        int64
		field       string
	}{{"image/gif", 1000, "contentType"}, {"text/html", 1000, "contentType"}, {"image/png", 10<<20 + 1, "sizeBytes"}, {"image/png", 0, "sizeBytes"}} {
		if r := uploadURL(y, bad.contentType, bad.size); r.Status != http.StatusBadRequest || fields(r)[bad.field] == nil {
			t.Errorf("%s of %d bytes: %d %s, want 400 on %s", bad.contentType, bad.size, r.Status, r.Raw, bad.field)
		}
	}
	for ext, contentType := range map[string]string{"png": "image/png", "jpg": "image/jpeg", "pdf": "application/pdf"} {
		r := uploadURL(y, contentType, 10<<20)
		key, _ := r.Body["objectKey"].(string)
		at, _ := time.Parse(time.RFC3339, fmt.Sprint(r.Body["expiresAt"]))
		if r.Status != http.StatusOK || !regexp.MustCompile(`^verif/`+w.yassine.PublicID+`/[0-9a-f-]{36}\.`+ext+`$`).MatchString(key) {
			t.Errorf("%s: %d %s, want 200 with a key verif/%s/<uuid>.%s", contentType, r.Status, r.Raw, w.yassine.PublicID, ext)
		}
		if d := time.Until(at); d < 9*time.Minute || d > 10*time.Minute+time.Second {
			t.Errorf("%s: expires in %s, want 10 minutes", contentType, d)
		}
		if u, _ := r.Body["url"].(string); !strings.Contains(u, key) || !strings.Contains(u, "X-Amz-Expires=600") {
			t.Errorf("%s: url %q isn't a 10-minute URL for the key", contentType, u)
		}
	}
}

// TestUploadURLsPerPlayer (M7 review, for the R2 adapter): each URL is a file the bucket may store, so a player gets
// player.UploadsPerHour of them an hour; refused requests don't count, and another player has their own.
func TestUploadURLsPerPlayer(t *testing.T) {
	w := newWorld(t)
	y := w.as(w.yassine, "196.203.1.52")
	if r := uploadURL(y, "image/gif", 1000); r.Status != http.StatusBadRequest {
		t.Fatalf("a GIF: %d %s, want 400", r.Status, r.Raw)
	}
	for i := 1; i <= player.UploadsPerHour; i++ {
		if r := uploadURL(y, "image/png", 5000); r.Status != http.StatusOK {
			t.Fatalf("URL %d: %d %s, want 200", i, r.Status, r.Raw)
		}
	}
	r := uploadURL(y, "image/png", 5000)
	if r.Status != http.StatusTooManyRequests || r.Code() != "RATE_LIMITED" || r.Header.Get("Retry-After") == "" {
		t.Errorf("URL %d: %d %s (Retry-After %q), want 429 RATE_LIMITED with Retry-After", player.UploadsPerHour+1, r.Status, r.Raw,
			r.Header.Get("Retry-After"))
	}
	if r := uploadURL(w.signedUp(), "image/png", 5000); r.Status != http.StatusOK {
		t.Errorf("another player: %d %s, want 200", r.Status, r.Raw)
	}
}

// TestSubmitRejectsForeignKey: a player submits only keys from their own folder; anything else is not found.
func TestSubmitRejectsForeignKey(t *testing.T) {
	w := newWorld(t)
	y := w.as(w.yassine, "196.203.1.51")
	key, _ := uploadURL(y, "image/png", 5000).Body["objectKey"].(string)
	amira := w.signedUp()
	for _, k := range []string{key, "review/1", "verif/" + w.yassine.PublicID + "/../x.png", "", "verif/" + w.yassine.PublicID + "/abc.png"} {
		if r := submit(amira, k); r.Status != http.StatusNotFound {
			t.Errorf("Amira submits %q: %d %s, want 404", k, r.Status, r.Raw)
		}
	}
	if n := w.count(`SELECT count(*) FROM verification_documents`); n != 0 {
		t.Errorf("documents = %d, want none", n)
	}
	w.store.Put(key, pngFile)
	if r := submit(y, key); r.Status != http.StatusAccepted {
		t.Errorf("Yassine submits his own: %d %s, want 202", r.Status, r.Raw)
	}
	if r := submit(y, key); r.Status != http.StatusConflict {
		t.Errorf("a second while the first is open: %d %s, want 409", r.Status, r.Raw)
	}
}

// TestWorkerChecksMagicBytes: before a person sees a file, its first bytes must match its type and its size the
// limit; a file that fails is rejected and moved to rejected/.
func TestWorkerChecksMagicBytes(t *testing.T) {
	w := newWorld(t)
	y := w.as(w.yassine, "196.203.1.52")
	for name, body := range map[string][]byte{"HTML in a .png": htmlPNG, "over 10 MB": append(bytes.Clone(pngFile), make([]byte, 10<<20)...)} {
		key := w.upload(y, body)
		w.check()
		id, status, reason := w.document()
		if status != "rejected" || reason == "" {
			t.Errorf("%s: %s %q, want rejected with a reason", name, status, reason)
		}
		if _, ok := w.store.Get(fmt.Sprintf("rejected/%d", id)); !ok {
			t.Errorf("%s: not moved to rejected/%d", name, id)
		}
		for _, k := range []string{key, fmt.Sprintf("review/%d", id)} {
			if _, ok := w.store.Get(k); ok {
				t.Errorf("%s: %s still holds the file", name, k)
			}
		}
	}
	w.upload(y, pngFile)
	w.check()
	if _, status, _ := w.document(); status != "in_review" {
		t.Errorf("a real PNG: %s, want in_review", status)
	}
}

// TestReviewSeesTheCheckedFile: the upload URL still works after the check, but the reviewer reads the checked
// copy, not what the player PUTs later.
func TestReviewSeesTheCheckedFile(t *testing.T) {
	w := newWorld(t)
	y := w.as(w.yassine, "196.203.1.53")
	key := w.upload(y, pngFile)
	w.check()
	w.store.Put(key, htmlPNG) // within the URL's 10 minutes
	r := w.as(w.owner, "196.203.1.54").Do(http.MethodGet, "/api/office/verifications", nil, "")
	items, _ := r.Body["items"].([]any)
	if r.Status != http.StatusOK || len(items) != 1 {
		t.Fatalf("queue: %d %s", r.Status, r.Raw)
	}
	id, _, _ := w.document()
	item := items[0].(map[string]any)
	if u, _ := item["url"].(string); !strings.Contains(u, fmt.Sprintf("review/%d", id)) || strings.Contains(u, "verif/") {
		t.Errorf("reviewer url = %q, want the checked copy review/%d", u, id)
	}
	if got, _ := w.store.Get(fmt.Sprintf("review/%d", id)); !bytes.Equal(got, pngFile) {
		t.Error("the checked copy changed")
	}
}

// TestReviewApprovesAndCompletes: only the reviewer (the owner, O7's default) sees the queue and decides; approving
// completes verification, and it's audited.
func TestReviewApprovesAndCompletes(t *testing.T) {
	w := newWorld(t)
	amira := w.signedUp()
	w.upload(amira, pngFile)
	w.check()
	id, _, _ := w.document()
	path := fmt.Sprintf("/api/office/verifications/%d/approve", id)
	for _, staff := range []*authtest.Browser{w.as(w.ariana, "196.203.1.61"), w.as(w.sa, "196.203.1.62")} {
		if r := staff.Do(http.MethodGet, "/api/office/verifications", nil, ""); r.Status != http.StatusForbidden {
			t.Errorf("queue as %s: %d, want 403", staff.Host, r.Status)
		}
		if r := staff.Do(http.MethodPost, path, nil, ""); r.Status != http.StatusForbidden {
			t.Errorf("approve as %s: %d, want 403", staff.Host, r.Status)
		}
	}
	owner := w.as(w.owner, "196.203.1.63")
	q := owner.Do(http.MethodGet, "/api/office/verifications?status=in_review", nil, "")
	items, _ := q.Body["items"].([]any)
	if q.Status != http.StatusOK || len(items) != 1 {
		t.Fatalf("queue: %d %s", q.Status, q.Raw)
	}
	if it := items[0].(map[string]any); it["id"] != fmt.Sprint(id) || it["contentType"] != "image/png" || it["status"] != "in_review" ||
		it["player"].(map[string]any)["name"] != "Amira Ben Salah" || it["player"].(map[string]any)["counter"] != "0142" {
		t.Errorf("queue item = %v", it)
	}
	if r := owner.Do(http.MethodPost, path, nil, ""); r.Status != http.StatusOK {
		t.Fatalf("approve: %d %s", r.Status, r.Raw)
	}
	if r := owner.Do(http.MethodPost, path, nil, ""); r.Status != http.StatusConflict {
		t.Errorf("approve twice: %d %s, want 409", r.Status, r.Raw)
	}
	if n := w.count(`SELECT count(*) FROM verification_documents d JOIN players p ON p.account_id = d.player_id
		WHERE d.id = $1 AND d.status = 'approved' AND d.reviewed_by = $2 AND p.verified_at IS NOT NULL`, id, w.owner.ID); n != 1 {
		t.Error("not approved, or the player isn't verified")
	}
	if n := w.count(`SELECT count(*) FROM audit_log WHERE action = 'verification.approve' AND actor_id = $1`, w.owner.ID); n != 1 {
		t.Errorf("audit rows = %d, want 1", n)
	}
	v := amira.Do(http.MethodGet, "/api/me/verification", nil, "")
	if v.Status != http.StatusOK || v.Body["complete"] != true || !strings.Contains(v.Raw, `"proofOfAddress","status":"done"`) {
		t.Errorf("verification after approval: %d %s", v.Status, v.Raw)
	}
}

// TestRejectNotifiesPlayer: a rejection needs a reason, which the player sees with an in-app notification; they
// can then send another file.
func TestRejectNotifiesPlayer(t *testing.T) {
	w := newWorld(t)
	y := w.as(w.yassine, "196.203.1.64")
	before := y.Do(http.MethodGet, "/api/me/verification", nil, "")
	if before.Status != http.StatusOK || !strings.Contains(before.Raw, `"proofOfAddress","status":"todo"`) || !strings.Contains(before.Raw, `"details","status":"todo"`) {
		t.Fatalf("verification before: %d %s", before.Status, before.Raw)
	}
	w.upload(y, pngFile)
	w.check()
	id, _, _ := w.document()
	owner := w.as(w.owner, "196.203.1.65")
	path := fmt.Sprintf("/api/office/verifications/%d/reject", id)
	if r := owner.Do(http.MethodPost, path, map[string]any{"reason": " "}, ""); r.Status != http.StatusBadRequest || fields(r)["reason"] == nil {
		t.Errorf("no reason: %d %s, want 400 on reason", r.Status, r.Raw)
	}
	if r := owner.Do(http.MethodPost, path, map[string]any{"reason": "The address isn't readable"}, ""); r.Status != http.StatusOK {
		t.Fatalf("reject: %d %s", r.Status, r.Raw)
	}
	if n := w.count(`SELECT count(*) FROM notifications WHERE player_id = $1 AND topic = 'security' AND template = 'verification_rejected'
		AND data->>'reason' = 'The address isn''t readable'`, w.yassine.ID); n != 1 {
		t.Errorf("notifications = %d, want 1", n)
	}
	if _, ok := w.store.Get(fmt.Sprintf("rejected/%d", id)); !ok {
		t.Error("the file isn't in rejected/")
	}
	v := y.Do(http.MethodGet, "/api/me/verification", nil, "")
	if !strings.Contains(v.Raw, `"status":"rejected","reason":"The address isn't readable"`) {
		t.Errorf("verification after the rejection: %s", v.Raw)
	}
	w.upload(y, pngFile) // another file may follow
}

// TestRejectAfterFileMoved (M7 final review): a reject whose transaction failed after the file had moved leaves the
// document in review with no review copy; deciding again still rejects it, so the player can send another file.
func TestRejectAfterFileMoved(t *testing.T) {
	w := newWorld(t)
	y := w.as(w.yassine, "196.203.1.66")
	w.upload(y, pngFile)
	w.check()
	id, _, _ := w.document()
	review := fmt.Sprintf("review/%d", id)
	w.store.Put(fmt.Sprintf("rejected/%d", id), pngFile) // what the failed attempt had already done
	if err := w.store.Delete(context.Background(), review); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/office/verifications/%d/reject", id)
	if r := w.as(w.owner, "196.203.1.67").Do(http.MethodPost, path, map[string]any{"reason": "The address isn't readable"}, ""); r.Status != http.StatusOK {
		t.Fatalf("reject again: %d %s, want 200", r.Status, r.Raw)
	}
	if _, status, _ := w.document(); status != "rejected" {
		t.Errorf("status = %s, want rejected", status)
	}
	w.upload(y, pngFile) // another file may follow
}

// TestUnverifiedPlayerMayWithdraw (spec 2026-11-28 §1a): nothing blocks a withdrawal any more, even with a
// verification deadline saved before it was dropped and long past; the player's verification answer has no deadline.
func TestUnverifiedPlayerMayWithdraw(t *testing.T) {
	w := newWorld(t)
	w.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `INSERT INTO settings (key, value, version, updated_by)
			VALUES ('verification', '{"deadline": "2020-01-01T00:00:00Z"}', 1, $1)`, w.owner.ID)
		return err
	})
	var err error
	w.tx(func(tx pgx.Tx) error {
		err = cashout.CheckWithdrawable(context.Background(), tx, w.yassine.ID, 0, cashout.ChannelCode)
		return nil
	})
	if err != nil {
		t.Errorf("unverified, old deadline long past: %v, want no refusal", err)
	}
	v := w.as(w.yassine, "196.203.1.66").Do(http.MethodGet, "/api/me/verification", nil, "")
	if _, ok := v.Body["withdrawalsBlocked"]; ok || v.Body["deadline"] != nil {
		t.Errorf("verification: %s, want no withdrawalsBlocked and no deadline", v.Raw)
	}
}

// TestUploadsNeedStorage: without a bucket (production until the R2 adapter lands) uploads answer 503, never a fake.
func TestUploadsNeedStorage(t *testing.T) {
	w := newWorld(t)
	w.svc.Store = nil
	y := w.as(w.yassine, "196.203.1.67")
	if r := uploadURL(y, "image/png", 5000); r.Status != http.StatusServiceUnavailable || r.Code() != "PROVIDER_UNAVAILABLE" {
		t.Errorf("upload URL: %d %s, want 503 PROVIDER_UNAVAILABLE", r.Status, r.Raw)
	}
	if r := submit(y, "verif/"+w.yassine.PublicID+"/0b7e2f4e-7a43-4b8e-9a3c-1c2d3e4f5a6b.png"); r.Status != http.StatusServiceUnavailable {
		t.Errorf("submit: %d %s, want 503", r.Status, r.Raw)
	}
}
