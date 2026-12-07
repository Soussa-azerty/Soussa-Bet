//go:build integration

package office_test

import (
	"net/http"
	"regexp"
	"testing"
	"uuid"
)

func TestAddFundsRequiresValidTOTP(t *testing.T) {
	w := newWorld(t)
	r := w.as(w.owner).Do(http.MethodPost, "/api/office/reserve/additions", map[string]any{"amountMillimes": 640_000_000, "totpCode": "000000"}, uuid.New().String())
	if r.Status != http.StatusForbidden || r.Code() != "FORBIDDEN" || details(r)["reason"] != "TOTP_INVALID" {
		t.Fatalf("wrong TOTP: %d %s, want 403 FORBIDDEN reason TOTP_INVALID", r.Status, r.Raw)
	}
	if n := w.count(`SELECT count(*) FROM ledger_txns`); n != 0 {
		t.Fatalf("%d ledger transactions after a refused addition, want 0", n)
	}
}

func TestAddFundsOwnerOnly(t *testing.T) {
	w := newWorld(t)
	r := w.as(w.sa1).Do(http.MethodPost, "/api/office/reserve/additions", map[string]any{"amountMillimes": 1000, "totpCode": demoTOTP}, uuid.New().String())
	if r.Status != http.StatusForbidden {
		t.Fatalf("super admin adds funds: %d %s, want 403", r.Status, r.Raw)
	}
	if r := w.as(w.owner).Do(http.MethodPost, "/api/office/reserve/additions", map[string]any{"amountMillimes": 1000, "totpCode": demoTOTP}, ""); r.Status != http.StatusBadRequest || r.Code() != "IDEMPOTENCY_KEY_REQUIRED" {
		t.Fatalf("without an Idempotency-Key: %d %s, want 400 IDEMPOTENCY_KEY_REQUIRED", r.Status, r.Raw)
	}
	for _, amount := range []int64{0, -5} {
		if r := w.as(w.owner).Do(http.MethodPost, "/api/office/reserve/additions", map[string]any{"amountMillimes": amount, "totpCode": demoTOTP}, uuid.New().String()); r.Status != http.StatusBadRequest {
			t.Errorf("amount %d: %d, want 400 VALIDATION", amount, r.Status)
		}
	}
}

func TestAddFundsMintsIntoReserve(t *testing.T) {
	w := newWorld(t)
	r := w.as(w.owner).Do(http.MethodPost, "/api/office/reserve/additions", map[string]any{"amountMillimes": 640_000_000, "totpCode": demoTOTP}, uuid.New().String())
	ref, _ := r.Body["ref"].(string)
	if r.Status != http.StatusCreated || !regexp.MustCompile(`^TX-\d+$`).MatchString(ref) || r.Body["reserveMillimes"] != float64(640_000_000) {
		t.Fatalf("add funds: %d %s, want 201 {ref TX-…, reserveMillimes 640000000}", r.Status, r.Raw)
	}
	if w.balance(w.owner.ID, "reserve") != 640_000_000 || w.balance(0, "mint") != -640_000_000 {
		t.Fatalf("reserve %d mint %d", w.balance(w.owner.ID, "reserve"), w.balance(0, "mint"))
	}
	if n := w.count(`SELECT count(*) FROM audit_log WHERE action = 'reserve.add' AND actor_id = $1`, w.owner.ID); n != 1 {
		t.Fatalf("%d audit rows, want 1", n)
	}
}

func TestAddFundsIdempotent(t *testing.T) {
	w := newWorld(t)
	owner, key := w.as(w.owner), uuid.New().String()
	body := map[string]any{"amountMillimes": 5_000_000, "totpCode": demoTOTP}
	first := owner.Do(http.MethodPost, "/api/office/reserve/additions", body, key)
	again := owner.Do(http.MethodPost, "/api/office/reserve/additions", body, key)
	if first.Status != http.StatusCreated || again.Raw != first.Raw || again.Status != first.Status {
		t.Fatalf("replay: %d %s then %d %s, want the same answer", first.Status, first.Raw, again.Status, again.Raw)
	}
	if n := w.count(`SELECT count(*) FROM ledger_txns`); n != 1 || w.balance(w.owner.ID, "reserve") != 5_000_000 {
		t.Fatalf("%d transactions, reserve %d; want 1 and 5000000", n, w.balance(w.owner.ID, "reserve"))
	}
}
