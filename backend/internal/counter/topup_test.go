//go:build integration

package counter_test

import (
	"context"
	"net/http"
	"regexp"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/cashout"
	"soussabet/backend/internal/ledger"
)

const key1, key2 = "6f1c2a52-6c0e-4a52-9a6f-0d7c1b9e1a01", "6f1c2a52-6c0e-4a52-9a6f-0d7c1b9e1a02"

func topUpBody(playerID string, amount int64) map[string]any {
	return map[string]any{"playerId": playerID, "amountMillimes": amount}
}

// TestTopUpMovesFloatToPlayer (plan Task 6.3): a top-up moves the counter's float to the player's cash as TP-,
// adds to today's drawer taken and is audited.
func TestTopUpMovesFloatToPlayer(t *testing.T) {
	w := newWorld(t)
	w.fund(w.admin, 500_000)
	r := w.as(w.admin).Do(http.MethodPost, "/api/office/counter/top-ups", topUpBody(w.yassine.PublicID, 160_000), key1)
	ref, _ := r.Body["ref"].(string)
	if r.Status != http.StatusCreated || !regexp.MustCompile(`^TP-\d+$`).MatchString(ref) || num(r.Body["playerCashMillimes"]) != 160_000 || num(r.Body["floatMillimes"]) != 340_000 {
		t.Fatalf("top-up: %d %s, want 201 {ref TP-…, playerCashMillimes 160000, floatMillimes 340000}", r.Status, r.Raw)
	}
	if w.balance(w.yassine.ID, "cash") != 160_000 || w.balance(w.admin.ID, "balance") != 340_000 {
		t.Fatal("the wallets didn't move")
	}
	if n := w.count(`SELECT count(*) FROM ledger_txns WHERE ref = $1 AND kind = 'top_up' AND initiator_id = $2`, ref, w.admin.ID); n != 1 {
		t.Fatal("no top_up transaction initiated by the counter")
	}
	d, err := cashout.DrawerOn(context.Background(), w.pool, w.admin.ID, time.Now())
	if err != nil || d.Taken != 160_000 || d.Paid != 0 {
		t.Fatalf("drawer = %+v, %v; want taken 160000", d, err)
	}
	if n := w.count(`SELECT count(*) FROM audit_log WHERE action = 'counter.top_up' AND actor_id = $1 AND target_id = $2 AND after->>'ref' = $3`, w.admin.ID, w.yassine.ID, ref); n != 1 {
		t.Fatal("the top-up isn't audited")
	}
	if r := w.as(w.admin).Do(http.MethodPost, "/api/office/counter/top-ups", topUpBody(w.yassine.PublicID, 0), key2); r.Status != http.StatusBadRequest || r.Code() != "VALIDATION" {
		t.Fatalf("zero top-up: %d %s, want 400 VALIDATION", r.Status, r.Raw)
	}
}

// TestTopUpRepaysDebtFirst (plan Task 6.3, spec §5.12): a player who owes money repays it from the top-up first.
func TestTopUpRepaysDebtFirst(t *testing.T) {
	w := newWorld(t)
	w.fund(w.admin, 500_000)
	var house int64
	if err := w.pool.QueryRow(context.Background(), `SELECT id FROM wallets WHERE kind = 'house'`).Scan(&house); err != nil {
		t.Fatal(err)
	}
	w.post("resettlement", ledger.PrefixBT, 0, w.wallet(w.yassine.ID, "debt"), house, 30_000)
	r := w.as(w.admin).Do(http.MethodPost, "/api/office/counter/top-ups", topUpBody(w.yassine.PublicID, 100_000), key1)
	if r.Status != http.StatusCreated || num(r.Body["playerCashMillimes"]) != 70_000 {
		t.Fatalf("top-up with 30000 debt: %d %s, want playerCashMillimes 70000", r.Status, r.Raw)
	}
	if w.balance(w.yassine.ID, "debt") != 0 || w.balance(w.yassine.ID, "cash") != 70_000 {
		t.Fatal("the debt wasn't repaid first")
	}
}

// TestTopUpLimitedToFloat (plan Task 6.3): the counter can't top up more than its float; nothing is written.
func TestTopUpLimitedToFloat(t *testing.T) {
	w := newWorld(t)
	w.fund(w.admin, 50_000)
	txns := w.count(`SELECT count(*) FROM ledger_txns`)
	r := w.as(w.admin).Do(http.MethodPost, "/api/office/counter/top-ups", topUpBody(w.yassine.PublicID, 60_000), key1)
	if r.Status != http.StatusConflict || r.Code() != "INSUFFICIENT_FUNDS" || details(r)["wallet"] != w.admin.PublicID {
		t.Fatalf("top-up beyond the float: %d %s, want 409 INSUFFICIENT_FUNDS wallet %s", r.Status, r.Raw, w.admin.PublicID)
	}
	if w.count(`SELECT count(*) FROM ledger_txns`) != txns || w.count(`SELECT count(*) FROM drawer_days`) != 0 {
		t.Fatal("a refused top-up left a transaction or a drawer row")
	}
}

// TestTopUpOwnPlayersOnly (plan Task 6.3): another counter's player answers 404; other roles can't top up.
func TestTopUpOwnPlayersOnly(t *testing.T) {
	w := newWorld(t)
	w.fund(w.admin, 500_000)
	if r := w.as(w.admin).Do(http.MethodPost, "/api/office/counter/top-ups", topUpBody(w.ines.PublicID, 10_000), key1); r.Status != http.StatusNotFound || r.Code() != "NOT_FOUND" {
		t.Fatalf("another counter's player: %d %s, want 404", r.Status, r.Raw)
	}
	if r := w.as(w.admin).Do(http.MethodPost, "/api/office/counter/top-ups", topUpBody(w.admin2.PublicID, 10_000), key2); r.Status != http.StatusNotFound {
		t.Fatalf("a counter as the player: %d %s, want 404", r.Status, r.Raw)
	}
	if r := w.as(w.sa).Do(http.MethodPost, "/api/office/counter/top-ups", topUpBody(w.yassine.PublicID, 10_000), key1); r.Status != http.StatusForbidden {
		t.Fatalf("super admin topping up: %d, want 403", r.Status)
	}
}

// TestTopUpIdempotent (plan Task 6.3): a repeat with the same key gets the same answer and moves money once.
func TestTopUpIdempotent(t *testing.T) {
	w := newWorld(t)
	w.fund(w.admin, 500_000)
	b := w.as(w.admin)
	first := b.Do(http.MethodPost, "/api/office/counter/top-ups", topUpBody(w.yassine.PublicID, 40_000), key1)
	again := b.Do(http.MethodPost, "/api/office/counter/top-ups", topUpBody(w.yassine.PublicID, 40_000), key1)
	if first.Status != http.StatusCreated || again.Raw != first.Raw || w.balance(w.yassine.ID, "cash") != 40_000 {
		t.Fatalf("repeat: %d %s then %s, want the same answer and one top-up", first.Status, first.Raw, again.Raw)
	}
	if r := b.Do(http.MethodPost, "/api/office/counter/top-ups", topUpBody(w.yassine.PublicID, 41_000), key1); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("same key, other amount: %d, want 422", r.Status)
	}
	if r := b.Do(http.MethodPost, "/api/office/counter/top-ups", topUpBody(w.yassine.PublicID, 40_000), ""); r.Status != http.StatusBadRequest || r.Code() != "IDEMPOTENCY_KEY_REQUIRED" {
		t.Fatalf("no key: %d %s, want 400 IDEMPOTENCY_KEY_REQUIRED", r.Status, r.Raw)
	}
}

// TestTopUpRefusedOnBreak (plan Task 7.5, spec §5.10: enforced at deposit): no cash is taken from a player on a
// break or self-excluded; the refusal says until when, and nothing moves.
func TestTopUpRefusedOnBreak(t *testing.T) {
	w := newWorld(t)
	w.fund(w.admin, 500_000)
	week := time.Now().Add(7 * 24 * time.Hour)
	for i, c := range []struct {
		brk, excl *time.Time
		want      string
	}{{&week, nil, "ON_BREAK"}, {nil, &week, "SELF_EXCLUDED"}} {
		w.tx(func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), `INSERT INTO safer_settings (player_id, break_until, excluded_until) VALUES ($1, $2, $3)
				ON CONFLICT (player_id) DO UPDATE SET break_until = excluded.break_until, excluded_until = excluded.excluded_until`, w.yassine.ID, c.brk, c.excl)
			return err
		})
		column, want := map[string]string{"ON_BREAK": "a break", "SELF_EXCLUDED": "self-excluded"}[c.want], c.want
		r := w.as(w.admin).Do(http.MethodPost, "/api/office/counter/top-ups", topUpBody(w.yassine.PublicID, 10_000), []string{key1, key2}[i])
		if d, _ := r.Body["details"].(map[string]any); r.Status != http.StatusForbidden || r.Code() != want || d["until"] == nil {
			t.Errorf("%s: %d %s, want 403 %s with until", column, r.Status, r.Raw, want)
		}
	}
	if w.balance(w.yassine.ID, "cash") != 0 || w.balance(w.admin.ID, "balance") != 500_000 {
		t.Error("money moved")
	}
}
