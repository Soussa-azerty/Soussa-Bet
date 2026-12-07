//go:build integration

package counter_test

import (
	"net/http"
	"regexp"
	"testing"

	"soussabet/backend/internal/authtest"
)

func requestCode(b *authtest.Browser, amount int64, key string) authtest.Reply {
	return b.Do(http.MethodPost, "/api/cash-out-codes", map[string]any{"amountMillimes": amount}, key)
}

// TestCodeRoutes (plan Task 6.5): a player asks for a code, sees it (digits only in that answer), resends it after
// the cooldown, and the counter checks and pays it; a second code is cancelled back to cash. Staff can't use the
// player routes.
func TestCodeRoutes(t *testing.T) {
	w, counter := desk(t, 200_000)
	player := w.as(w.yassine)
	r := requestCode(player, 80_000, key1)
	ref, _ := r.Body["ref"].(string)
	plain, _ := r.Body["code"].(string)
	at, _ := r.Body["counter"].(map[string]any)
	if r.Status != http.StatusCreated || !regexp.MustCompile(`^CC-\d+$`).MatchString(ref) || !regexp.MustCompile(`^\d{6}$`).MatchString(plain) ||
		num(r.Body["amountMillimes"]) != 80_000 || at["id"] != w.admin.PublicID || at["name"] != "Ariana Soghra" {
		t.Fatalf("request: %d %s", r.Status, r.Raw)
	}
	cur := player.Do(http.MethodGet, "/api/cash-out-codes/current", nil, "")
	if _, has := cur.Body["code"]; cur.Status != http.StatusOK || cur.Body["ref"] != ref || has {
		t.Fatalf("current: %d %s, want the code without its digits", cur.Status, cur.Raw)
	}
	if r := player.Do(http.MethodPost, "/api/cash-out-codes/"+ref+"/resend", nil, ""); r.Status != http.StatusTooManyRequests || r.Header.Get("Retry-After") == "" {
		t.Fatalf("resend at once: %d %s, want 429 with Retry-After", r.Status, r.Raw)
	}
	w.clock.pastCooldown()
	re := player.Do(http.MethodPost, "/api/cash-out-codes/"+ref+"/resend", nil, "")
	if fresh, _ := re.Body["code"].(string); re.Status != http.StatusOK || re.Body["ref"] != ref || len(fresh) != 6 {
		t.Fatalf("resend: %d %s", re.Status, re.Raw)
	}
	plain = re.Body["code"].(string)

	c := counter.Do(http.MethodPost, "/api/office/counter/codes/check", map[string]any{"code": plain[:3] + " " + plain[3:]}, "")
	if c.Status != http.StatusOK || c.Body["ref"] != ref || c.Body["playerId"] != w.yassine.PublicID || num(c.Body["amountMillimes"]) != 80_000 {
		t.Fatalf("check: %d %s", c.Status, c.Raw)
	}
	p := counter.Do(http.MethodPost, "/api/office/counter/codes/"+ref+"/pay", map[string]any{"code": plain}, key2)
	d, _ := p.Body["drawer"].(map[string]any)
	if p.Status != http.StatusCreated || p.Body["codeRef"] != ref || num(p.Body["playerCashMillimes"]) != 120_000 || num(d["paidMillimes"]) != 80_000 {
		t.Fatalf("pay: %d %s", p.Status, p.Raw)
	}
	if r := player.Do(http.MethodGet, "/api/cash-out-codes/current", nil, ""); r.Status != http.StatusNotFound {
		t.Fatalf("current after payment: %d, want 404", r.Status)
	}

	second := requestCode(player, 30_000, "6f1c2a52-6c0e-4a52-9a6f-0d7c1b9e1a03")
	ref2, _ := second.Body["ref"].(string)
	del := player.Do(http.MethodDelete, "/api/cash-out-codes/"+ref2, nil, "6f1c2a52-6c0e-4a52-9a6f-0d7c1b9e1a04")
	if del.Status != http.StatusOK || num(del.Body["cashMillimes"]) != 120_000 || w.balance(w.yassine.ID, "hold") != 0 {
		t.Fatalf("cancel: %d %s, want the 30000 back in cash", del.Status, del.Raw)
	}
	if r := player.Do(http.MethodDelete, "/api/cash-out-codes/"+ref2, nil, ""); r.Status != http.StatusBadRequest || r.Code() != "IDEMPOTENCY_KEY_REQUIRED" {
		t.Fatalf("cancel without a key: %d %s", r.Status, r.Raw)
	}
	if r := requestCode(counter, 10_000, key1); r.Status != http.StatusForbidden {
		t.Fatalf("a counter asking for a player's code: %d, want 403", r.Status)
	}
}

// TestPayTwiceOnce (plan Task 6.5): a repeated payout with the same key replays the answer; with another key the
// code is already paid (409).
func TestPayTwiceOnce(t *testing.T) {
	w, counter := desk(t, 200_000)
	r := requestCode(w.as(w.yassine), 50_000, key1)
	ref, plain := r.Body["ref"].(string), r.Body["code"].(string)
	first := counter.Do(http.MethodPost, "/api/office/counter/codes/"+ref+"/pay", map[string]any{"code": plain}, key1)
	again := counter.Do(http.MethodPost, "/api/office/counter/codes/"+ref+"/pay", map[string]any{"code": plain}, key1)
	if first.Status != http.StatusCreated || again.Raw != first.Raw {
		t.Fatalf("same key twice: %d %s then %s", first.Status, first.Raw, again.Raw)
	}
	other := counter.Do(http.MethodPost, "/api/office/counter/codes/"+ref+"/pay", map[string]any{"code": plain}, key2)
	if other.Status != http.StatusConflict || details(other)["reason"] != "PAID" || w.balance(w.admin.ID, "balance") != 1_000_000-200_000+50_000 {
		t.Fatalf("another key: %d %s, want 409 PAID and one payout", other.Status, other.Raw)
	}
	if r := counter.Do(http.MethodPost, "/api/office/counter/codes/check", map[string]any{"code": "000000"}, ""); r.Status != http.StatusBadRequest || r.Code() != "CODE_INVALID" {
		t.Fatalf("a wrong code: %d %s", r.Status, r.Raw)
	}
}
