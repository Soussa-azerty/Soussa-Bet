//go:build integration

package office_test

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
	"uuid"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/reports"
)

// post sends a money request with a fresh Idempotency-Key.
func post(b *authtest.Browser, path string, body any) authtest.Reply {
	return b.Do(http.MethodPost, path, body, uuid.New().String())
}

// fund gives the owner a reserve and sends sa1 its float, through the API.
func (w *world) fund(reserve, toSA1 int64) {
	w.t.Helper()
	owner := w.as(w.owner)
	if r := post(owner, "/api/office/reserve/additions", map[string]any{"amountMillimes": reserve, "totpCode": demoTOTP}); r.Status != http.StatusCreated {
		w.t.Fatalf("add funds: %d %s", r.Status, r.Raw)
	}
	if toSA1 > 0 {
		if r := post(owner, "/api/office/transfers", map[string]any{"toId": w.sa1.PublicID, "amountMillimes": toSA1, "note": ""}); r.Status != http.StatusCreated {
			w.t.Fatalf("send to SA-01: %d %s", r.Status, r.Raw)
		}
	}
}

// TestSendToAnyoneBelow (spec 2026-11-28 §1b): the owner and super admins send to anyone in their subtree — a
// staff account's balance, a player's cash — always as a transfer (TX-); never sideways or up, and admins top up instead.
func TestSendToAnyoneBelow(t *testing.T) {
	w := newWorld(t)
	w.fund(10_000_000, 4_000_000)
	owner, sa1 := w.as(w.owner), w.as(w.sa1)
	send := func(b *authtest.Browser, to accounts.Account) authtest.Reply {
		return post(b, "/api/office/transfers", map[string]any{"toId": to.PublicID, "amountMillimes": 1000, "note": ""})
	}
	for _, c := range []struct {
		name   string
		from   *authtest.Browser
		to     accounts.Account
		wallet string
	}{
		{"owner → 0142", owner, w.admin, "balance"},
		{"owner → player", owner, w.player, "cash"},
		{"SA-01 → player", sa1, w.player, "cash"},
	} {
		before := w.balance(c.to.ID, c.wallet)
		r := send(c.from, c.to)
		ref, _ := r.Body["ref"].(string)
		if r.Status != http.StatusCreated || !regexp.MustCompile(`^TX-\d+$`).MatchString(ref) {
			t.Fatalf("%s: %d %s, want 201 TX-…", c.name, r.Status, r.Raw)
		}
		if got := w.balance(c.to.ID, c.wallet); got != before+1000 {
			t.Fatalf("%s: %s %d, want %d", c.name, c.wallet, got, before+1000)
		}
		if n := w.count(`SELECT count(*) FROM ledger_txns WHERE ref = $1 AND kind = 'transfer'`, ref); n != 1 {
			t.Fatalf("%s: not a transfer", c.name)
		}
	}
	if n := w.count(`SELECT count(*) FROM audit_log WHERE action = 'transfer.send' AND target_id = $1`, w.player.ID); n != 2 {
		t.Fatalf("%d audit rows for the player, want 2", n)
	}
	if r := send(sa1, w.sa2); r.Status != http.StatusNotFound || r.Code() != "NOT_FOUND" {
		t.Errorf("SA-01 → SA-02: %d %s, want 404", r.Status, r.Raw)
	}
	if r := send(w.as(w.sa2), w.player); r.Status != http.StatusNotFound {
		t.Errorf("SA-02 → SA-01's player: %d %s, want 404", r.Status, r.Raw)
	}
	if r := send(w.as(w.admin), w.player); r.Status != http.StatusForbidden {
		t.Errorf("admin sends: %d %s, want 403 (counters top up instead)", r.Status, r.Raw)
	}
}

// TestGiftToPlayerIsNotATopUp (Review Focus 4): money the owner sends a player isn't a counter's cash in.
func TestGiftToPlayerIsNotATopUp(t *testing.T) {
	w := newWorld(t)
	w.fund(10_000_000, 0)
	if r := post(w.as(w.owner), "/api/office/transfers", map[string]any{"toId": w.player.PublicID, "amountMillimes": 5000, "note": ""}); r.Status != http.StatusCreated {
		t.Fatalf("owner → player: %d %s", r.Status, r.Raw)
	}
	if n := w.count(`SELECT count(*) FROM ledger_txns WHERE kind = 'top_up'`); n != 0 {
		t.Fatalf("%d top-ups, want 0", n)
	}
	if err := reports.AggregateHour(context.Background(), w.pool, time.Now()); err != nil {
		t.Fatal(err)
	}
	if n := w.count(`SELECT coalesce(sum(top_ups), 0) FROM report_daily WHERE account_id = $1`, w.player.ID); n != 0 {
		t.Fatalf("report_daily top_ups = %d, want 0", n)
	}
}

// TestRecipientsSearch (spec 2026-11-28 §1b, Review Focus 5): the Send screen finds anyone below by ID prefix or name,
// literally (no wildcards), 2 to 40 characters; nobody outside the subtree.
func TestRecipientsSearch(t *testing.T) {
	w := newWorld(t)
	search := func(b *authtest.Browser, q string) authtest.Reply {
		return b.Do(http.MethodGet, "/api/office/recipients?q="+url.QueryEscape(q), nil, "")
	}
	found := func(r authtest.Reply, id string) string {
		list, _ := r.Body["recipients"].([]any)
		for _, x := range list {
			if m, _ := x.(map[string]any); m["id"] == id {
				role, _ := m["role"].(string)
				return role
			}
		}
		return ""
	}
	owner := w.as(w.owner)
	if r := search(owner, "yas"); r.Status != http.StatusOK || found(r, w.player.PublicID) != "player" {
		t.Fatalf("owner, yas: %d %s, want Yassine as a player", r.Status, r.Raw)
	}
	if r := search(owner, w.admin.PublicID); found(r, w.admin.PublicID) != "admin" {
		t.Fatalf("owner, %s: %s, want the counter as an admin", w.admin.PublicID, r.Raw)
	}
	if r := search(w.as(w.sa2), "yas"); r.Status != http.StatusOK || found(r, w.player.PublicID) != "" {
		t.Fatalf("SA-02 finds SA-01's player: %s", r.Raw)
	}
	for _, q := range []string{"a", strings.Repeat("x", 41)} {
		r := search(owner, q)
		fields, _ := details(r)["fields"].(map[string]any)
		if r.Status != http.StatusBadRequest || fields["q"] != "common.validation.range" {
			t.Errorf("q of %d characters: %d %s, want 400 fields.q", len(q), r.Status, r.Raw)
		}
	}
	if r := search(owner, "%%"); r.Status != http.StatusOK || len(r.Body["recipients"].([]any)) != 0 {
		t.Errorf("%%%%: %d %s, want 200 and nobody (no wildcards)", r.Status, r.Raw)
	}
	if r := search(w.as(w.admin), "yas"); r.Status != http.StatusForbidden {
		t.Errorf("admin searches: %d, want 403", r.Status)
	}
}

func TestSendLimitedToOwnBalance(t *testing.T) {
	w := newWorld(t)
	w.fund(1_000_000, 0)
	r := post(w.as(w.owner), "/api/office/transfers", map[string]any{"toId": w.sa1.PublicID, "amountMillimes": 1_000_001, "note": ""})
	if r.Status != http.StatusConflict || r.Code() != "INSUFFICIENT_FUNDS" || details(r)["wallet"] != w.owner.PublicID {
		t.Fatalf("send beyond the reserve: %d %s, want 409 INSUFFICIENT_FUNDS wallet %s", r.Status, r.Raw, w.owner.PublicID)
	}
	if w.balance(w.owner.ID, "reserve") != 1_000_000 || w.count(`SELECT count(*) FROM ledger_txns`) != 1 {
		t.Fatal("a refused send moved money")
	}
}

func TestTakeBackLimitedToChildBalance(t *testing.T) {
	w := newWorld(t)
	w.fund(10_000_000, 3_000_000)
	owner := w.as(w.owner)
	if r := post(owner, "/api/office/transfers/take-back", map[string]any{"fromId": w.sa1.PublicID, "amountMillimes": 3_000_001}); r.Status != http.StatusConflict || r.Code() != "INSUFFICIENT_FUNDS" || details(r)["wallet"] != w.sa1.PublicID {
		t.Fatalf("take back beyond SA-01's balance: %d %s, want 409 INSUFFICIENT_FUNDS wallet %s", r.Status, r.Raw, w.sa1.PublicID)
	}
	if r := post(owner, "/api/office/transfers/take-back", map[string]any{"fromId": w.admin.PublicID, "amountMillimes": 1}); r.Status != http.StatusNotFound {
		t.Fatalf("take back from a grandchild: %d, want 404", r.Status)
	}
	r := post(owner, "/api/office/transfers/take-back", map[string]any{"fromId": w.sa1.PublicID, "amountMillimes": 1_000_000})
	if r.Status != http.StatusCreated || r.Body["balanceMillimes"] != float64(8_000_000) {
		t.Fatalf("take back: %d %s, want 201 balanceMillimes 8000000", r.Status, r.Raw)
	}
	if w.balance(w.sa1.ID, "balance") != 2_000_000 {
		t.Fatalf("SA-01 has %d, want 2000000", w.balance(w.sa1.ID, "balance"))
	}
	if n := w.count(`SELECT count(*) FROM ledger_txns WHERE kind = 'take_back'`); n != 1 {
		t.Fatalf("%d take_back txns, want 1", n)
	}
}

func TestTransferVisibleToAllAncestors(t *testing.T) {
	w := newWorld(t)
	w.fund(10_000_000, 3_000_000)
	r := post(w.as(w.sa1), "/api/office/transfers", map[string]any{"toId": w.admin.PublicID, "amountMillimes": 500_000, "note": ""})
	if r.Status != http.StatusCreated {
		t.Fatalf("SA-01 → 0142: %d %s", r.Status, r.Raw)
	}
	for _, a := range []accounts.Account{w.owner, w.sa1, w.admin} {
		if n := w.count(`SELECT count(*) FROM ledger_txn_scopes s JOIN ledger_txns t ON t.id = s.txn_id WHERE t.ref = $1 AND s.ancestor_account_id = $2`, r.Body["ref"], a.ID); n != 1 {
			t.Errorf("%s sees the SA-01 → 0142 transfer %d times, want 1", a.PublicID, n)
		}
	}
	if n := w.count(`SELECT count(*) FROM ledger_txn_scopes s JOIN ledger_txns t ON t.id = s.txn_id WHERE t.ref = $1 AND s.ancestor_account_id = $2`, r.Body["ref"], w.sa2.ID); n != 0 {
		t.Errorf("SA-02 sees SA-01's transfer")
	}
}
