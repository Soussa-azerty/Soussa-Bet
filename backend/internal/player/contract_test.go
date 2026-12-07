//go:build integration

package player_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/player"
)

// TestPlayerAnswersMatchContract (plan Task 7.8): every M7 player and reviewer route answers as openapi.yaml says,
// refusals included.
func TestPlayerAnswersMatchContract(t *testing.T) {
	doc := authtest.Contract(t, "../../api/openapi.yaml")
	w := newWorld(t)
	c := func(method, path string, r authtest.Reply) { t.Helper(); authtest.Check(t, doc, method, path, r) }

	// Sign-up.
	b := w.browser("196.203.1.99")
	c("GET", "/counters", b.Do(http.MethodGet, "/api/counters?governorate=Ariana", nil, ""))
	c("GET", "/counters", b.Do(http.MethodGet, "/api/counters", nil, ""))
	ch := b.Do(http.MethodPost, "/api/signup/mobile-challenges", map[string]any{"mobile": "22 123 456", "turnstileToken": "ok"}, "")
	c("POST", "/signup/mobile-challenges", ch)
	c("POST", "/signup/mobile-challenges", b.Do(http.MethodPost, "/api/signup/mobile-challenges", map[string]any{"mobile": "123", "turnstileToken": "ok"}, ""))
	id, _ := ch.Body["challengeId"].(string)
	verify := "/signup/mobile-challenges/{id}/verify"
	c("POST", verify, b.Do(http.MethodPost, "/api/signup/mobile-challenges/"+id+"/verify", map[string]any{"mobile": "22 999 999", "code": "000000"}, ""))
	v := b.Do(http.MethodPost, "/api/signup/mobile-challenges/"+id+"/verify", map[string]any{"mobile": "22 123 456", "code": w.code("+21622123456")}, "")
	c("POST", verify, v)
	c("POST", verify, b.Do(http.MethodPost, "/api/signup/mobile-challenges/"+id+"/verify", map[string]any{"mobile": "22 123 456", "code": "000000"}, "")) // 410
	token, _ := v.Body["verificationToken"].(string)
	c("POST", "/signup", b.Do(http.MethodPost, "/api/signup", w.form(token, func(f map[string]any) { f["dob"] = "2020-01-01" }), ""))
	c("POST", "/signup", b.Do(http.MethodPost, "/api/signup", w.form(token, nil), ""))
	c("POST", "/signup", w.browser("196.203.1.98").Do(http.MethodPost, "/api/signup", w.form(token, nil), "")) // 409 MOBILE_TAKEN

	// Profile and verification (Amira, signed up just now).
	c("GET", "/me", b.Do(http.MethodGet, "/api/me", nil, ""))
	c("GET", "/me", w.browser("196.203.1.97").Do(http.MethodGet, "/api/me", nil, "")) // 401
	c("PATCH", "/me", b.Do(http.MethodPatch, "/api/me", map[string]any{"email": "", "language": "ar"}, ""))
	c("PATCH", "/me", b.Do(http.MethodPatch, "/api/me", map[string]any{"oddsFormat": "american"}, ""))
	c("GET", "/me/verification", b.Do(http.MethodGet, "/api/me/verification", nil, ""))
	upload := b.Do(http.MethodPost, "/api/me/verification/proof-of-address/upload-url", map[string]any{"contentType": "image/png", "sizeBytes": 5000}, "")
	c("POST", "/me/verification/proof-of-address/upload-url", upload)
	c("POST", "/me/verification/proof-of-address/upload-url", b.Do(http.MethodPost, "/api/me/verification/proof-of-address/upload-url", map[string]any{"contentType": "image/gif", "sizeBytes": 5000}, ""))
	key, _ := upload.Body["objectKey"].(string)
	w.store.Put(key, pngFile)
	c("POST", "/me/verification/proof-of-address", b.Do(http.MethodPost, "/api/me/verification/proof-of-address", map[string]any{"objectKey": key}, ""))
	c("POST", "/me/verification/proof-of-address", b.Do(http.MethodPost, "/api/me/verification/proof-of-address", map[string]any{"objectKey": key}, "")) // 409
	c("POST", "/me/verification/proof-of-address", b.Do(http.MethodPost, "/api/me/verification/proof-of-address", map[string]any{"objectKey": "x"}, "")) // 404
	if err := player.CheckUploads(context.Background(), w.pool, w.store, time.Now()); err != nil {
		t.Fatal(err)
	}
	doc0, _, _ := w.document()
	owner := w.as(w.owner, "196.203.1.96")
	c("GET", "/office/verifications", owner.Do(http.MethodGet, "/api/office/verifications", nil, ""))
	c("GET", "/office/verifications", owner.Do(http.MethodGet, "/api/office/verifications?status=lost", nil, ""))
	c("GET", "/office/verifications", w.as(w.ariana, "196.203.1.95").Do(http.MethodGet, "/api/office/verifications", nil, "")) // 403
	reject := fmt.Sprintf("/api/office/verifications/%d/reject", doc0)
	c("POST", "/office/verifications/{id}/reject", owner.Do(http.MethodPost, reject, map[string]any{"reason": ""}, ""))
	c("POST", "/office/verifications/{id}/reject", owner.Do(http.MethodPost, reject, map[string]any{"reason": "Blurred"}, ""))
	c("POST", "/office/verifications/{id}/approve", owner.Do(http.MethodPost, fmt.Sprintf("/api/office/verifications/%d/approve", doc0), nil, "")) // 409
	c("POST", "/office/verifications/{id}/approve", owner.Do(http.MethodPost, "/api/office/verifications/999/approve", nil, ""))                   // 404
	c("GET", "/me/verification", b.Do(http.MethodGet, "/api/me/verification", nil, ""))                                                            // rejected, with the reason
	again := b.Do(http.MethodPost, "/api/me/verification/proof-of-address/upload-url", map[string]any{"contentType": "application/pdf", "sizeBytes": 5000}, "")
	key2, _ := again.Body["objectKey"].(string)
	w.store.Put(key2, []byte("%PDF-1.7 proof"))
	b.Do(http.MethodPost, "/api/me/verification/proof-of-address", map[string]any{"objectKey": key2}, "")
	if err := player.CheckUploads(context.Background(), w.pool, w.store, time.Now()); err != nil {
		t.Fatal(err)
	}
	doc1, _, _ := w.document()
	c("POST", "/office/verifications/{id}/approve", owner.Do(http.MethodPost, fmt.Sprintf("/api/office/verifications/%d/approve", doc1), nil, ""))

	// Wallet and history (Yassine).
	y := w.as(w.yassine, "196.203.1.94")
	w.topUp(100_000)
	w.requestCode(30_000)
	w.post(ledger.KindWithdrawal, ledger.PrefixWD, w.wallet(w.yassine.ID, "cash"), w.wallet(0, "gateway"), 10_000, map[string]any{"channel": "online"})
	c("GET", "/wallet", y.Do(http.MethodGet, "/api/wallet", nil, ""))
	c("GET", "/wallet/movements", y.Do(http.MethodGet, "/api/wallet/movements?limit=2", nil, ""))
	c("GET", "/wallet/movements", y.Do(http.MethodGet, "/api/wallet/movements?type=bets", nil, ""))
	c("GET", "/wallet/statement.csv", y.Do(http.MethodGet, "/api/wallet/statement.csv?type=cash", nil, ""))
	c("GET", "/wallet/statement.csv", y.Do(http.MethodGet, "/api/wallet/statement.csv?from=nope", nil, ""))

	// Security, notifications, favourites.
	c("GET", "/me/sessions", y.Do(http.MethodGet, "/api/me/sessions", nil, ""))
	w.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `INSERT INTO notifications (player_id, topic, template, data) VALUES ($1, 'cashback', 'cashback_paid', '{"amountMillimes": 1234}')`, w.yassine.ID)
		return err
	})
	c("GET", "/me/notifications", y.Do(http.MethodGet, "/api/me/notifications", nil, ""))
	c("GET", "/me/notifications", y.Do(http.MethodGet, "/api/me/notifications?limit=0", nil, ""))
	c("PUT", "/me/notification-preferences", y.Do(http.MethodPut, "/api/me/notification-preferences", map[string]any{"bets": map[string]any{"sms": true}}, ""))
	c("PUT", "/me/notification-preferences", y.Do(http.MethodPut, "/api/me/notification-preferences", map[string]any{"security": map[string]any{"sms": false}}, ""))
	c("PUT", "/me/favourites/{slug}", y.Do(http.MethodPut, "/api/me/favourites/crash-kennel", nil, ""))
	c("PUT", "/me/favourites/{slug}", y.Do(http.MethodPut, "/api/me/favourites/Bad_Slug", nil, ""))
	c("GET", "/me/favourites", y.Do(http.MethodGet, "/api/me/favourites", nil, ""))
	c("DELETE", "/me/favourites/{slug}", y.Do(http.MethodDelete, "/api/me/favourites/crash-kennel", nil, ""))

	// No bucket: 503.
	w.svc.Store = nil
	c("POST", "/me/verification/proof-of-address/upload-url", y.Do(http.MethodPost, "/api/me/verification/proof-of-address/upload-url", map[string]any{"contentType": "image/png", "sizeBytes": 5000}, ""))
}
