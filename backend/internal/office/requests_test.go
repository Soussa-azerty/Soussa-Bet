//go:build integration

package office_test

import (
	"net/http"
	"regexp"
	"testing"
)

// ask has sa1 ask the owner for amount.
func (w *world) ask(amount int64, note string) string {
	w.t.Helper()
	r := w.as(w.sa1).Do(http.MethodPost, "/api/office/funds-requests", map[string]any{"amountMillimes": amount, "note": note}, "")
	ref, _ := r.Body["ref"].(string)
	if r.Status != http.StatusCreated || !regexp.MustCompile(`^RQ-\d+$`).MatchString(ref) {
		w.t.Fatalf("ask: %d %s, want 201 {ref RQ-…}", r.Status, r.Raw)
	}
	return ref
}

func TestRequestShowsOnParentSendContext(t *testing.T) {
	w := newWorld(t)
	w.fund(9_000_000, 0)
	ref := w.ask(2_000_000, "Saturday derby")
	// Asking again while the first is open updates it instead of stacking a second request.
	if again := w.ask(2_500_000, "Saturday derby, more"); again != ref {
		t.Fatalf("second ask got %s, want the open %s updated", again, ref)
	}
	r := w.as(w.owner).Do(http.MethodGet, "/api/office/send-context", nil, "")
	if r.Status != http.StatusOK || r.Body["balanceMillimes"] != float64(9_000_000) {
		t.Fatalf("send-context: %d %s", r.Status, r.Raw)
	}
	reqs, _ := r.Body["requests"].([]any)
	if len(reqs) != 1 {
		t.Fatalf("requests %v, want one", r.Body["requests"])
	}
	q, _ := reqs[0].(map[string]any)
	if q["ref"] != ref || q["fromId"] != w.sa1.PublicID || q["amountMillimes"] != float64(2_500_000) || q["note"] != "Saturday derby, more" {
		t.Fatalf("request %v", q)
	}
	recips, _ := r.Body["recipients"].([]any)
	if len(recips) != 2 {
		t.Fatalf("recipients %v, want SA-01 and SA-02", r.Body["recipients"])
	}
	// SA-01's own send screen lists its counter, not the request it sent up.
	mine := w.as(w.sa1).Do(http.MethodGet, "/api/office/send-context", nil, "")
	if rs, _ := mine.Body["requests"].([]any); mine.Status != http.StatusOK || len(rs) != 0 {
		t.Fatalf("SA-01 send-context: %d %s", mine.Status, mine.Raw)
	}
	if r := w.as(w.owner).Do(http.MethodPost, "/api/office/funds-requests", map[string]any{"amountMillimes": 1, "note": ""}, ""); r.Status != http.StatusForbidden {
		t.Fatalf("owner asks: %d, want 403 (no level above)", r.Status)
	}
	if r := w.as(w.sa1).Do(http.MethodPost, "/api/office/funds-requests", map[string]any{"amountMillimes": 0, "note": ""}, ""); r.Status != http.StatusBadRequest {
		t.Fatalf("ask for 0: %d, want 400", r.Status)
	}
}

func TestFillMovesFundsOnce(t *testing.T) {
	w := newWorld(t)
	w.fund(9_000_000, 0)
	ref := w.ask(2_000_000, "")
	owner, key := w.as(w.owner), "6a1f3c2e-0d4b-4b8e-9c55-2f3e1a7b9d10"
	first := owner.Do(http.MethodPost, "/api/office/funds-requests/"+ref+"/fill", nil, key)
	again := owner.Do(http.MethodPost, "/api/office/funds-requests/"+ref+"/fill", nil, key)
	if first.Status != http.StatusCreated || again.Status != first.Status || again.Raw != first.Raw {
		t.Fatalf("fill then replay: %d %s / %d %s", first.Status, first.Raw, again.Status, again.Raw)
	}
	if r := post(owner, "/api/office/funds-requests/"+ref+"/fill", nil); r.Status != http.StatusConflict || details(r)["reason"] != "ALREADY_FILLED" {
		t.Fatalf("fill a filled request: %d %s, want 409 reason ALREADY_FILLED", r.Status, r.Raw)
	}
	if n := w.count(`SELECT count(*) FROM ledger_txns WHERE kind = 'transfer'`); n != 1 || w.balance(w.sa1.ID, "balance") != 2_000_000 {
		t.Fatalf("%d transfers, SA-01 %d; want 1 and 2000000", n, w.balance(w.sa1.ID, "balance"))
	}
	if n := w.count(`SELECT count(*) FROM funds_requests WHERE ref = $1 AND status = 'filled' AND txn_id IS NOT NULL`, ref); n != 1 {
		t.Fatal("request not marked filled with its transaction")
	}
	// Only the parent asked can answer.
	if r := post(w.as(w.sa2), "/api/office/funds-requests/"+ref+"/fill", nil); r.Status != http.StatusForbidden && r.Status != http.StatusNotFound {
		t.Fatalf("SA-02 fills SA-01's request: %d", r.Status)
	}
}

func TestDeclineMovesNothing(t *testing.T) {
	w := newWorld(t)
	w.fund(9_000_000, 0)
	ref := w.ask(2_000_000, "")
	if r := w.as(w.sa2).Do(http.MethodPost, "/api/office/funds-requests/"+ref+"/decline", nil, ""); r.Status != http.StatusNotFound {
		t.Fatalf("SA-02 declines SA-01's request: %d, want 404", r.Status)
	}
	r := w.as(w.owner).Do(http.MethodPost, "/api/office/funds-requests/"+ref+"/decline", nil, "")
	if r.Status != http.StatusOK || r.Body["status"] != "declined" {
		t.Fatalf("decline: %d %s", r.Status, r.Raw)
	}
	if w.count(`SELECT count(*) FROM ledger_txns`) != 1 || w.balance(w.sa1.ID, "balance") != 0 {
		t.Fatal("a decline moved money")
	}
	if r := post(w.as(w.owner), "/api/office/funds-requests/"+ref+"/fill", nil); r.Status != http.StatusConflict || details(r)["reason"] != "ALREADY_DECLINED" {
		t.Fatalf("fill a declined request: %d %s, want 409 reason ALREADY_DECLINED", r.Status, r.Raw)
	}
	// A new ask is possible once the last one is answered.
	if again := w.ask(1_000_000, ""); again == ref {
		t.Fatal("a new ask reused the declined request")
	}
}
