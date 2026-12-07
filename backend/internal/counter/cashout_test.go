//go:build integration

package counter_test

import (
	"context"
	"net/http"
	"net/netip"
	"regexp"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/cashout"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/settings"
)

const yassineMobile = "+21620123456"

// desk is a counter (0142) ready to pay Yassine out: a float, Yassine's mobile, and cash he topped up (which is in
// today's drawer).
func desk(t *testing.T, cash money.Millimes) (*world, *authtest.Browser) {
	t.Helper()
	w := newWorld(t)
	w.setMobile(w.yassine, "+216 20 123 456")
	w.fund(w.admin, 1_000_000)
	w.topUp(w.admin, w.yassine, cash)
	return w, w.as(w.admin)
}

func cashOut(b *authtest.Browser, playerID string, amount money.Millimes, key string) authtest.Reply {
	return b.Do(http.MethodPost, "/api/office/counter/cash-outs", map[string]any{"playerId": playerID, "amountMillimes": amount}, key)
}

// TestCashOutPaysInOneStep (spec 2026-11-28 §1a): the counter picks the player and the amount and pays: Yassine's
// cash goes to the counter's float as WD- channel counter, today's drawer counts it, and no SMS goes out.
func TestCashOutPaysInOneStep(t *testing.T) {
	w, b := desk(t, 200_000)
	r := cashOut(b, w.yassine.PublicID, 96_000, key1)
	ref, _ := r.Body["ref"].(string)
	if r.Status != http.StatusCreated || !regexp.MustCompile(`^WD-\d+$`).MatchString(ref) || num(r.Body["playerCashMillimes"]) != 104_000 || num(r.Body["floatMillimes"]) != 1_000_000-200_000+96_000 {
		t.Fatalf("cash-out: %d %s, want 201 {ref WD-…, playerCashMillimes 104000, floatMillimes 896000}", r.Status, r.Raw)
	}
	if n := w.count(`SELECT count(*) FROM ledger_txns WHERE ref = $1 AND kind = 'withdrawal' AND meta->>'channel' = 'counter' AND initiator_id = $2`, ref, w.admin.ID); n != 1 {
		t.Fatal("not a counter withdrawal by this counter")
	}
	d, _ := r.Body["drawer"].(map[string]any)
	if num(d["paidMillimes"]) != 96_000 || num(d["inDrawerMillimes"]) != 104_000 {
		t.Fatalf("drawer = %v, want paid 96000 and 104000 left", d)
	}
	if n := w.count(`SELECT count(*) FROM audit_log WHERE action = 'counter.cash_out' AND target_id = $1 AND after->>'ref' = $2`, w.yassine.ID, ref); n != 1 {
		t.Fatal("the cash-out isn't audited")
	}
	latest := list(w.as(w.admin).Do(http.MethodGet, "/api/office/counter", nil, ""), "latest")
	if latest[0]["ref"] != ref || latest[0]["kind"] != "cashOut" || num(latest[0]["amountMillimes"]) != -96_000 {
		t.Fatalf("latest = %v, want the cash-out first, −96000", latest[0])
	}
	if texts := w.texts(yassineMobile); len(texts) != 0 {
		t.Fatalf("texted %q, want no SMS", texts)
	}
}

// TestCashOutRetriedWithSameKeyPaysOnce (Review Focus 2): a retry after a lost answer gets the same payout back.
func TestCashOutRetriedWithSameKeyPaysOnce(t *testing.T) {
	w, b := desk(t, 200_000)
	first, again := cashOut(b, w.yassine.PublicID, 96_000, key1), cashOut(b, w.yassine.PublicID, 96_000, key1)
	if first.Status != http.StatusCreated || again.Status != http.StatusCreated || first.Body["ref"] != again.Body["ref"] {
		t.Fatalf("retry: %d %s then %d %s, want the same 201", first.Status, first.Raw, again.Status, again.Raw)
	}
	if n := w.count(`SELECT count(*) FROM ledger_txns WHERE kind = 'withdrawal'`); n != 1 || w.balance(w.yassine.ID, "cash") != 104_000 {
		t.Fatalf("%d withdrawals, cash %d: want one payout and 104000", n, w.balance(w.yassine.ID, "cash"))
	}
}

// TestCashOutWhileSMSDown (Review Focus 1): nothing is texted any more, so a failing SMS provider doesn't stop a payout.
func TestCashOutWhileSMSDown(t *testing.T) {
	w, b := desk(t, 100_000)
	if _, err := w.super.Exec(context.Background(), `INSERT INTO sms_messages (mobile_enc, mobile_bidx, body_enc, key_id, template, lang, attempts)
		VALUES ('m', 'b', 't', 'k', 'otp', 'fr', 3)`); err != nil {
		t.Fatal(err)
	}
	if r := cashOut(b, w.yassine.PublicID, 50_000, key1); r.Status != http.StatusCreated {
		t.Fatalf("SMS down: %d %s, want 201", r.Status, r.Raw)
	}
}

func TestCashOutAmountMustBePositive(t *testing.T) {
	w, b := desk(t, 100_000)
	r := cashOut(b, w.yassine.PublicID, 0, key1)
	fields, _ := details(r)["fields"].(map[string]any)
	if r.Status != http.StatusBadRequest || r.Code() != "VALIDATION" || fields["amountMillimes"] != "common.validation.amount" {
		t.Fatalf("0 TND: %d %s, want 400 VALIDATION fields.amountMillimes", r.Status, r.Raw)
	}
	if n := w.count(`SELECT count(*) FROM ledger_txns WHERE kind = 'withdrawal'`); n != 0 {
		t.Fatal("money moved")
	}
}

// TestCashOutLimitedByDrawer (plan Task 6.4): the drawer must hold the cash.
func TestCashOutLimitedByDrawer(t *testing.T) {
	w, b := desk(t, 100_000)
	w.post("win", ledger.PrefixBT, 0, w.house(), w.wallet(w.yassine.ID, "cash"), 100_000) // cash that never passed this drawer
	if r := cashOut(b, w.yassine.PublicID, 150_000, key1); r.Status != http.StatusConflict || r.Code() != "LIMIT_REACHED" || details(r)["limit"] != "DRAWER" {
		t.Fatalf("more than the drawer holds: %d %s, want 409 LIMIT_REACHED DRAWER", r.Status, r.Raw)
	}
	w.tx(func(tx pgx.Tx) error {
		return cashout.AddPaid(context.Background(), tx, w.admin.ID, time.Now(), 50_000)
	})
	r := cashOut(b, w.yassine.PublicID, 96_000, key2)
	if r.Status != http.StatusConflict || details(r)["limit"] != "DRAWER" || w.balance(w.yassine.ID, "cash") != 200_000 {
		t.Fatalf("paying 96000 from 50000 in drawer: %d %s, want 409 DRAWER and no money moved", r.Status, r.Raw)
	}
}

// TestDailyLimit (plan Task 6.4, spec §5.6): the owner's per-player daily limit covers counter cash-outs and codes.
func TestDailyLimit(t *testing.T) {
	w, b := desk(t, 300_000)
	limit := money.Millimes(100_000)
	w.tx(func(tx pgx.Tx) error {
		s, err := settings.Get(context.Background(), tx)
		if err != nil {
			return err
		}
		s.Counters.DailyCashOutLimit = &limit
		_, err = settings.Update(context.Background(), tx, w.owner.ID, netip.Addr{}, s)
		return err
	})
	if r := cashOut(b, w.yassine.PublicID, 60_000, key1); r.Status != http.StatusCreated {
		t.Fatalf("first cash-out: %d %s", r.Status, r.Raw)
	}
	w.waitingCode(w.yassine, w.admin, 30_000, "h1")
	if r := cashOut(b, w.yassine.PublicID, 20_000, key2); r.Status != http.StatusConflict || r.Code() != "LIMIT_REACHED" || details(r)["limit"] != "DAILY_CASHOUT" {
		t.Fatalf("60000 + 30000 + 20000 over 100000: %d %s, want 409 LIMIT_REACHED DAILY_CASHOUT", r.Status, r.Raw)
	}
	if r := cashOut(b, w.yassine.PublicID, 10_000, "6f1c2a52-6c0e-4a52-9a6f-0d7c1b9e1a03"); r.Status != http.StatusCreated {
		t.Fatalf("up to the limit: %d %s", r.Status, r.Raw)
	}
}

// TestWithdrawRefusedWhileDebt (plan Task 6.4, Review Focus #5): a player who owes money can't cash out.
func TestWithdrawRefusedWhileDebt(t *testing.T) {
	w, b := desk(t, 100_000)
	w.post("resettlement", ledger.PrefixBT, 0, w.wallet(w.yassine.ID, "debt"), w.house(), 30_000)
	if r := cashOut(b, w.yassine.PublicID, 50_000, key1); r.Status != http.StatusConflict || r.Code() != "DEBT_OUTSTANDING" || num(details(r)["debtMillimes"]) != 30_000 {
		t.Fatalf("cash-out while owing 30000: %d %s, want 409 DEBT_OUTSTANDING debtMillimes 30000", r.Status, r.Raw)
	}
}

func (w *world) house() int64 {
	w.t.Helper()
	var id int64
	if err := w.pool.QueryRow(context.Background(), `SELECT id FROM wallets WHERE kind = 'house'`).Scan(&id); err != nil {
		w.t.Fatal(err)
	}
	return id
}
