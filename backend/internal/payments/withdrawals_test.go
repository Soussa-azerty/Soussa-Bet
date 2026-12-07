//go:build integration

package payments_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/cashback"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/payments"
)

// withdraw asks for an online withdrawal of amount by method.
func (w *world) withdraw(b *authtest.Browser, method string, amount money.Millimes) authtest.Reply {
	w.t.Helper()
	return b.Do(http.MethodPost, "/api/withdrawals", map[string]any{"method": method, "amountMillimes": amount}, key())
}

// withdrawn asks for one that must be accepted and returns its reference.
func (w *world) withdrawn(b *authtest.Browser, amount money.Millimes) string {
	w.t.Helper()
	r := w.withdraw(b, "bank", amount)
	ref, _ := r.Body["ref"].(string)
	if r.Status != http.StatusCreated || !strings.HasPrefix(ref, "WD-") || r.Body["status"] != "pending" {
		w.t.Fatalf("withdrawal %d: %d %s", amount, r.Status, r.Raw)
	}
	return ref
}

func (w *world) kinds(kind string) int {
	w.t.Helper()
	return w.count(`SELECT count(*) FROM ledger_txns WHERE kind = $1`, kind)
}

// TestWithdrawalHoldsThenSettles (spec §5.14): the request moves cash to hold under its WD- reference (a withdrawal
// through the online channel); the provider's success moves the hold to the gateway, once.
func TestWithdrawalHoldsThenSettles(t *testing.T) {
	w := newWorld(t)
	w.topUp(w.yassine, 100_000)
	y, k := w.as(w.yassine), key()
	body := map[string]any{"method": "bank", "amountMillimes": 40_000}
	r := y.Do(http.MethodPost, "/api/withdrawals", body, k)
	ref, _ := r.Body["ref"].(string)
	if r.Status != http.StatusCreated || !strings.HasPrefix(ref, "WD-") || r.Body["status"] != "pending" || num(r.Body["amountMillimes"]) != 40_000 {
		t.Fatalf("POST /api/withdrawals = %d %s", r.Status, r.Raw)
	}
	if again := y.Do(http.MethodPost, "/api/withdrawals", body, k); again.Raw != r.Raw {
		t.Errorf("the same request again: %s, want %s", again.Raw, r.Raw)
	}
	if c, h := w.balance(w.yassine.ID, "cash"), w.balance(w.yassine.ID, "hold"); c != 60_000 || h != 40_000 {
		t.Fatalf("cash %d, hold %d; want 60 000 and 40 000", c, h)
	}
	if n := w.count(`SELECT count(*) FROM ledger_txns WHERE ref = $1 AND kind = 'withdrawal' AND meta ->> 'channel' = 'online'`, ref); n != 1 {
		t.Errorf("%d online withdrawal requests under %s, want 1", n, ref)
	}
	if s, p := w.status(ref), w.text(`SELECT provider_ref FROM payments WHERE ref = $1`, ref); s != "pending" || p != "fake-"+ref {
		t.Errorf("payment %s, provider ref %q; want pending with the provider's", s, p)
	}
	for range 2 {
		if h := w.hook(event("evt-1", ref, payments.PayoutSucceeded, 40_000)); h.Status != http.StatusOK {
			t.Fatalf("webhook = %d %s", h.Status, h.Raw)
		}
	}
	w.hook(event("evt-2", ref, payments.PayoutSucceeded, 40_000))
	if s, h, g := w.status(ref), w.balance(w.yassine.ID, "hold"), w.balance(0, "gateway"); s != "succeeded" || h != 0 || g != 40_000 {
		t.Errorf("status %s, hold %d, gateway %d; want succeeded, 0 and 40 000", s, h, g)
	}
	if n := w.kinds("withdrawal_paid"); n != 1 {
		t.Errorf("%d payouts booked, want 1", n)
	}
	if c := w.balance(w.yassine.ID, "cash"); c != 60_000 {
		t.Errorf("cash = %d, want 60 000", c)
	}
}

// TestPayoutFailedReleasesHold: a failed payout gives the hold back to cash, whether the provider refuses at once or
// reports it later; a success reported after the failure moves nothing and flags the payment (it would be paid twice),
// as does a failure after the success (the player is owed).
func TestPayoutFailedReleasesHold(t *testing.T) {
	w := newWorld(t)
	w.topUp(w.yassine, 100_000)
	y := w.as(w.yassine)
	ref := w.withdrawn(y, 40_000)
	if h := w.hook(event("evt-1", ref, payments.PayoutFailed, 40_000)); h.Status != http.StatusOK || h.Body["outcome"] != "applied" {
		t.Fatalf("failure = %d %s", h.Status, h.Raw)
	}
	if s, c, h := w.status(ref), w.balance(w.yassine.ID, "cash"), w.balance(w.yassine.ID, "hold"); s != "failed" || c != 100_000 || h != 0 {
		t.Fatalf("status %s, cash %d, hold %d; want failed, 100 000 and 0", s, c, h)
	}
	if h := w.hook(event("evt-2", ref, payments.PayoutSucceeded, 40_000)); h.Body["outcome"] != "flagged" {
		t.Errorf("a success after the failure: %s", h.Raw)
	}
	if f, c, g := w.text(`SELECT flag FROM payments WHERE ref = $1`, ref), w.balance(w.yassine.ID, "cash"), w.balance(0, "gateway"); f != "conflicting_outcome" || c != 100_000 || g != 0 {
		t.Errorf("flag %q, cash %d, gateway %d; want conflicting_outcome and nothing moved", f, c, g)
	}

	paid := w.withdrawn(y, 10_000)
	w.hook(event("evt-3", paid, payments.PayoutSucceeded, 10_000))
	if h := w.hook(event("evt-4", paid, payments.PayoutFailed, 10_000)); h.Body["outcome"] != "flagged" {
		t.Errorf("a failure after the success: %s", h.Raw)
	}
	if s, c := w.status(paid), w.balance(w.yassine.ID, "cash"); s != "succeeded" || c != 90_000 {
		t.Errorf("status %s, cash %d; want succeeded and 90 000", s, c)
	}

	w.gw.PayoutErr = payments.ErrRefused
	refused := w.withdrawn(y, 20_000)
	if s, c, h := w.status(refused), w.balance(w.yassine.ID, "cash"), w.balance(w.yassine.ID, "hold"); s != "failed" || c != 90_000 || h != 0 {
		t.Errorf("refused at once: status %s, cash %d, hold %d; want failed, 90 000 and 0", s, c, h)
	}
	if n := w.kinds("withdrawal_release"); n != 2 {
		t.Errorf("%d releases, want 2", n)
	}
}

// TestPayoutProviderDownStaysHeld (spec §11.6): the provider not answering keeps the hold and the request (unsent);
// its webhook, found by our reference, still settles it.
func TestPayoutProviderDownStaysHeld(t *testing.T) {
	w := newWorld(t)
	w.topUp(w.yassine, 100_000)
	w.gw.PayoutErr = errors.New("connection reset")
	ref := w.withdrawn(w.as(w.yassine), 40_000)
	if s, h := w.status(ref), w.balance(w.yassine.ID, "hold"); s != "unsent" || h != 40_000 {
		t.Fatalf("status %s, hold %d; want unsent and 40 000", s, h)
	}
	w.hook(event("evt-1", ref, payments.PayoutSucceeded, 40_000))
	if s, h, p := w.status(ref), w.balance(w.yassine.ID, "hold"), w.text(`SELECT provider_ref FROM payments WHERE ref = $1`, ref); s != "succeeded" || h != 0 || p != "fake-"+ref {
		t.Errorf("status %s, hold %d, provider ref %q; want succeeded, 0 and the event's", s, h, p)
	}
}

// TestWithdrawalUsesSharedChecks (spec §5.12, §5.8): an online withdrawal is refused while the player owes money,
// past the verification deadline unverified, or beyond their cash; a break or self-exclusion doesn't stop one.
func TestWithdrawalUsesSharedChecks(t *testing.T) {
	w := newWorld(t)
	y, n := w.as(w.yassine), w.as(w.nour)
	if r := w.withdraw(y, "bank", 10_000); r.Status != http.StatusConflict || r.Code() != "INSUFFICIENT_FUNDS" {
		t.Errorf("no cash: %d %s", r.Status, r.Raw)
	}
	w.topUp(w.yassine, 100_000)
	w.post(ledger.KindWin, ledger.PrefixBT, w.wallet(w.yassine.ID, "debt"), w.wallet(0, "house"), 3_000)
	if r := w.withdraw(y, "bank", 10_000); r.Status != http.StatusConflict || r.Code() != "DEBT_OUTSTANDING" || num(details(r)["debtMillimes"]) != 3_000 {
		t.Errorf("owing 3.000: %d %s", r.Status, r.Raw)
	}
	w.topUp(w.nour, 50_000)
	for _, bad := range []map[string]any{
		{"method": "voucher", "amountMillimes": 10_000}, {"method": "eWallet", "amountMillimes": 10_000},
		{"method": "bank", "amountMillimes": 0}, {"method": "bank", "amountMillimes": -1},
	} {
		if r := n.Do(http.MethodPost, "/api/withdrawals", bad, key()); r.Status != http.StatusBadRequest {
			t.Errorf("%v: %d %s, want 400", bad, r.Status, r.Raw)
		}
	}
	if c := w.count(`SELECT count(*) FROM payments`); c != 0 {
		t.Fatalf("%d payments after refusals, want 0", c)
	}
	w.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `INSERT INTO safer_settings (player_id, break_until) VALUES ($1, now() + interval '1 day')`, w.nour.ID)
		return err
	})
	w.withdrawn(n, 10_000) // on a break: taking money out is still allowed
	if r := n.Do(http.MethodPost, "/api/withdrawals", map[string]any{"method": "bank", "amountMillimes": 10_000}, ""); r.Code() != "IDEMPOTENCY_KEY_REQUIRED" {
		t.Errorf("no key: %d %s", r.Status, r.Raw)
	}
	if r := w.as(w.admin).Do(http.MethodPost, "/api/withdrawals", map[string]any{"method": "bank", "amountMillimes": 10_000}, key()); r.Status != http.StatusForbidden {
		t.Errorf("staff: %d", r.Status)
	}
}

// TestWithdrawalCountsForCashback (spec §5.9, O8): an online withdrawal request counts as a withdrawal for the
// day's cashback, paid out or failed.
func TestWithdrawalCountsForCashback(t *testing.T) {
	w := newWorld(t)
	w.topUp(w.yassine, 100_000)
	ref := w.withdrawn(w.as(w.yassine), 40_000)
	w.hook(event("evt-1", ref, payments.PayoutFailed, 40_000))
	now := time.Now()
	rows, err := cashback.New(w.pool).DayTotals(context.Background(), cashback.DayTotalsParams{BusinessDate: now, Lim: 10,
		FromAt: now.Add(-time.Hour), ToAt: now.Add(time.Hour), Products: []string{"sports"}, Since: now.Add(-time.Hour), PayoutAt: now.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(rows, func(r cashback.DayTotalsRow) bool { return r.PlayerID == w.yassine.ID })
	if i < 0 || len(rows[i].Withdrawals) != 1 {
		t.Fatalf("cashback sees %+v for Yassine, want one withdrawal", rows)
	}
}

// TestManualQueueVisibleToOwner (O15): a payout the provider leaves to us (manual), one it didn't answer for 15
// minutes, and a flagged payment wait in the owner's queue; the owner pays or fails them (audited), as the
// provider's webhook would.
func TestManualQueueVisibleToOwner(t *testing.T) {
	w := newWorld(t)
	w.topUp(w.yassine, 100_000)
	y, owner := w.as(w.yassine), w.as(w.owner)
	w.gw.PayoutErr = payments.ErrManual
	manual := w.withdrawn(y, 40_000)
	w.gw.PayoutErr = errors.New("timeout")
	unsent := w.withdrawn(y, 10_000)
	w.gw.PayoutErr = nil
	flagged := w.deposit(y, 5_000)
	w.hook(event("evt-1", flagged, payments.DepositSucceeded, 6_000))
	if s := w.status(manual); s != "manual" {
		t.Fatalf("status %s, want manual", s)
	}
	queue := func() []string {
		r := owner.Do(http.MethodGet, "/api/office/payments", nil, "")
		if r.Status != http.StatusOK {
			t.Fatalf("GET /api/office/payments = %d %s", r.Status, r.Raw)
		}
		items, _ := r.Body["items"].([]any)
		var refs []string
		for _, it := range items {
			m, _ := it.(map[string]any)
			refs = append(refs, m["ref"].(string))
		}
		slices.Sort(refs)
		return refs
	}
	want := []string{flagged, manual}
	if got := queue(); !slices.Equal(got, want) {
		t.Errorf("queue = %v, want %v (the unsent one only after 15 minutes)", got, want)
	}
	if r := owner.Do(http.MethodPost, "/api/office/withdrawals/"+unsent+"/failed", nil, key()); r.Status != http.StatusConflict {
		t.Errorf("failing a payout the provider may still be sending: %d %s", r.Status, r.Raw)
	}
	w.clock.add(16 * time.Minute)
	want = append(want, unsent)
	slices.Sort(want)
	if got := queue(); !slices.Equal(got, want) {
		t.Errorf("after 15 minutes: queue = %v, want %v", got, want)
	}
	if r := w.as(w.admin).Do(http.MethodGet, "/api/office/payments", nil, ""); r.Status != http.StatusForbidden {
		t.Errorf("an admin: %d", r.Status)
	}
	if r := y.Do(http.MethodGet, "/api/office/payments", nil, ""); r.Status != http.StatusNotFound {
		t.Errorf("a player (office routes aren't on the player host): %d", r.Status)
	}
	if r := owner.Do(http.MethodPost, "/api/office/withdrawals/"+manual+"/paid", nil, key()); r.Status != http.StatusOK || r.Body["status"] != "succeeded" {
		t.Fatalf("paid by hand: %d %s", r.Status, r.Raw)
	}
	if r := owner.Do(http.MethodPost, "/api/office/withdrawals/"+unsent+"/failed", nil, key()); r.Status != http.StatusOK || r.Body["status"] != "failed" {
		t.Fatalf("failed by hand: %d %s", r.Status, r.Raw)
	}
	if c, h, g := w.balance(w.yassine.ID, "cash"), w.balance(w.yassine.ID, "hold"), w.balance(0, "gateway"); c != 60_000 || h != 0 || g != 40_000 {
		t.Errorf("cash %d, hold %d, gateway %d; want 60 000, 0 and 40 000", c, h, g)
	}
	if r := owner.Do(http.MethodPost, "/api/office/withdrawals/"+manual+"/failed", nil, key()); r.Status != http.StatusConflict {
		t.Errorf("failing a paid payout: %d %s", r.Status, r.Raw)
	}
	if n := w.count(`SELECT count(*) FROM audit_log WHERE action IN ('payment.paid', 'payment.failed') AND actor_id = $1`, w.owner.ID); n != 2 {
		t.Errorf("%d audit entries, want 2", n)
	}
	if h := w.hook(event("evt-2", manual, payments.PayoutFailed, 40_000)); h.Body["outcome"] != "flagged" {
		t.Errorf("the provider failing a payout the owner paid: %s", h.Raw)
	}
	if got := queue(); !slices.Equal(got, []string{flagged, manual}) {
		t.Errorf("queue = %v, want the two flagged payments", got)
	}
	// A flagged payout is settled by hand, outside these routes: its events contradict each other.
	w.gw.PayoutErr = payments.ErrManual
	contradicted := w.withdrawn(y, 5_000)
	w.hook(event("evt-3", contradicted, payments.PayoutSucceeded, 6_000))
	if r := owner.Do(http.MethodPost, "/api/office/withdrawals/"+contradicted+"/paid", nil, key()); r.Status != http.StatusConflict {
		t.Errorf("paying a flagged payout: %d %s", r.Status, r.Raw)
	}
}
