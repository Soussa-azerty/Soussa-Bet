//go:build integration

package payments_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/payments"
	"soussabet/backend/internal/payments/fake"
)

const credits = `SELECT count(*) FROM ledger_txns WHERE kind = 'deposit'`

// TestDepositNeverCreditedFromRedirect (spec §5.14): opening a deposit, visiting its hosted page and asking for its
// status credit nothing; only the provider's verified webhook does, under the deposit's own DP- reference.
func TestDepositNeverCreditedFromRedirect(t *testing.T) {
	w := newWorld(t)
	y := w.as(w.yassine)
	r := y.Do(http.MethodPost, "/api/deposits", map[string]any{"method": "card", "amountMillimes": 50_000}, key())
	ref, _ := r.Body["ref"].(string)
	page, _ := r.Body["redirectUrl"].(string)
	if r.Status != http.StatusCreated || !strings.HasPrefix(ref, "DP-") || page == "" || r.Body["status"] != "pending" {
		t.Fatalf("POST /api/deposits = %d %s", r.Status, r.Raw)
	}
	if got := y.Do(http.MethodGet, page, nil, ""); got.Status != http.StatusOK {
		t.Fatalf("the hosted page %s = %d", page, got.Status)
	}
	if got := y.Do(http.MethodGet, "/api/deposits/"+ref, nil, ""); got.Status != http.StatusOK || got.Body["status"] != "pending" || num(got.Body["amountMillimes"]) != 50_000 {
		t.Fatalf("GET /api/deposits/%s = %d %s", ref, got.Status, got.Raw)
	}
	if c := w.balance(w.yassine.ID, "cash"); c != 0 || w.count(credits) != 0 {
		t.Fatalf("before the webhook: cash %d, %d credits; want nothing", c, w.count(credits))
	}
	if h := w.hook(event("evt-1", ref, payments.DepositSucceeded, 50_000)); h.Status != http.StatusOK {
		t.Fatalf("webhook = %d %s", h.Status, h.Raw)
	}
	if got := y.Do(http.MethodGet, "/api/deposits/"+ref, nil, ""); got.Body["status"] != "succeeded" {
		t.Errorf("after the webhook: %s", got.Raw)
	}
	if c := w.balance(w.yassine.ID, "cash"); c != 50_000 {
		t.Errorf("cash = %d, want 50 000", c)
	}
	if n := w.count(`SELECT count(*) FROM ledger_txns WHERE ref = $1 AND kind = 'deposit'`, ref); n != 1 {
		t.Errorf("%d credits under %s, want 1", n, ref)
	}
	if g := w.balance(0, "gateway"); g != -50_000 {
		t.Errorf("gateway wallet = %d, want −50 000 (the provider owes it)", g)
	}
}

// TestDuplicateWebhookCreditsOnce (Review Focus #2): the same event delivered twice, and a second success under
// another event ID, credit once.
func TestDuplicateWebhookCreditsOnce(t *testing.T) {
	w := newWorld(t)
	ref := w.deposit(w.as(w.yassine), 50_000)
	for i, ev := range []payments.Event{
		event("evt-1", ref, payments.DepositSucceeded, 50_000),
		event("evt-1", ref, payments.DepositSucceeded, 50_000),
		event("evt-2", ref, payments.DepositSucceeded, 50_000),
	} {
		if h := w.hook(ev); h.Status != http.StatusOK {
			t.Fatalf("delivery %d = %d %s", i, h.Status, h.Raw)
		}
	}
	if n, c := w.count(credits), w.balance(w.yassine.ID, "cash"); n != 1 || c != 50_000 {
		t.Fatalf("%d credits, cash %d; want 1 and 50 000", n, c)
	}
	if n := w.count(`SELECT count(*) FROM payment_events WHERE event_id = 'evt-1'`); n != 1 {
		t.Errorf("evt-1 stored %d times, want once", n)
	}
	if o := w.text(`SELECT outcome FROM payment_events WHERE event_id = 'evt-2'`); o != "ignored" {
		t.Errorf("the second success's outcome = %q, want ignored", o)
	}
}

// TestConcurrentWebhooksCreditOnce: deliveries of the same success at once, on two api instances with their own
// pools (the provider retrying while the first is still being handled), credit once.
func TestConcurrentWebhooksCreditOnce(t *testing.T) {
	w := newWorld(t)
	ref := w.deposit(w.as(w.yassine), 50_000)
	other := w.serve(w.service(dbtest.AsApp(t, w.super)))
	var wg sync.WaitGroup
	for i := range 16 {
		srv, id := w.srv, "evt-1"
		if i%2 == 1 {
			srv = other
		}
		if i%4 == 3 {
			id = "evt-2"
		}
		r := w.gw.Delivery(event(id, ref, payments.DepositSucceeded, 50_000), w.clock.Now())
		wg.Go(func() {
			if h := w.deliverTo(srv, r); h.Status != http.StatusOK && h.Status != http.StatusInternalServerError {
				t.Errorf("delivery %d = %d %s", i, h.Status, h.Raw)
			}
		})
	}
	wg.Wait()
	if n, c := w.count(credits), w.balance(w.yassine.ID, "cash"); n != 1 || c != 50_000 {
		t.Fatalf("%d credits, cash %d; want 1 and 50 000", n, c)
	}
}

// TestOutOfOrderFailedAfterSucceededIgnored: a failure reported after the success changes nothing.
func TestOutOfOrderFailedAfterSucceededIgnored(t *testing.T) {
	w := newWorld(t)
	ref := w.deposit(w.as(w.yassine), 50_000)
	w.hook(event("evt-1", ref, payments.DepositSucceeded, 50_000))
	if h := w.hook(event("evt-2", ref, payments.DepositFailed, 50_000)); h.Status != http.StatusOK {
		t.Fatalf("late failure = %d %s", h.Status, h.Raw)
	}
	if s, c := w.status(ref), w.balance(w.yassine.ID, "cash"); s != "succeeded" || c != 50_000 {
		t.Errorf("status %s, cash %d; want succeeded and 50 000", s, c)
	}
	if o := w.text(`SELECT outcome FROM payment_events WHERE event_id = 'evt-2'`); o != "ignored" {
		t.Errorf("the late failure's outcome = %q, want ignored", o)
	}
}

// TestSucceededAfterFailedCredits: the provider reported a failed attempt, then the player paid on the same page:
// the money arrived, so it's credited.
func TestSucceededAfterFailedCredits(t *testing.T) {
	w := newWorld(t)
	ref := w.deposit(w.as(w.yassine), 50_000)
	w.hook(event("evt-1", ref, payments.DepositFailed, 50_000))
	if s := w.status(ref); s != "failed" {
		t.Fatalf("after the failure: %s", s)
	}
	w.hook(event("evt-2", ref, payments.DepositSucceeded, 50_000))
	if s, c := w.status(ref), w.balance(w.yassine.ID, "cash"); s != "succeeded" || c != 50_000 {
		t.Errorf("status %s, cash %d; want succeeded and 50 000", s, c)
	}
}

// TestBadSignature401: a delivery that doesn't verify answers 401, is kept as unverified (no event ID, at most
// 4 KiB) and credits nothing.
func TestBadSignature401(t *testing.T) {
	w := newWorld(t)
	ref := w.deposit(w.as(w.yassine), 50_000)
	forger := &fake.Fake{Secret: []byte("someone-elses-key-32-bytes-long!"), Now: w.clock.Now}
	h := w.deliverTo(w.srv, forger.Delivery(event("evt-1", ref, payments.DepositSucceeded, 50_000), w.clock.Now()))
	if h.Status != http.StatusUnauthorized || h.Body["code"] != "UNAUTHENTICATED" {
		t.Fatalf("forged delivery = %d %s", h.Status, h.Raw)
	}
	big := w.gw.Delivery(event("evt-1", ref, payments.DepositSucceeded, 50_000), w.clock.Now())
	big.Body = io.NopCloser(bytes.NewReader(bytes.Repeat([]byte("x"), 10_000)))
	if h := w.deliverTo(w.srv, big); h.Status != http.StatusUnauthorized {
		t.Fatalf("10 kB of junk = %d %s", h.Status, h.Raw)
	}
	if n := w.count(`SELECT count(*) FROM payment_events WHERE NOT verified AND event_id IS NULL AND outcome = 'rejected' AND octet_length(payload) <= 4096`); n != 2 {
		t.Errorf("%d unverified deliveries kept as such, want 2", n)
	}
	if s, c := w.status(ref), w.balance(w.yassine.ID, "cash"); s != "pending" || c != 0 {
		t.Errorf("status %s, cash %d; want pending and nothing credited", s, c)
	}
	// The forged delivery used evt-1: the real one still credits.
	if w.hook(event("evt-1", ref, payments.DepositSucceeded, 50_000)); w.balance(w.yassine.ID, "cash") != 50_000 {
		t.Error("the real evt-1 didn't credit after a forged one")
	}
}

// TestAmountMismatchFlagged: a success for another amount (or under another provider reference) credits nothing,
// flags the payment for the owner and counts it (which pages, alert PaymentFlagged).
func TestAmountMismatchFlagged(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	w := newWorld(t)
	y := w.as(w.yassine)
	ref, other := w.deposit(y, 50_000), w.deposit(y, 20_000)
	if h := w.hook(event("evt-1", ref, payments.DepositSucceeded, 60_000)); h.Status != http.StatusOK || h.Body["outcome"] != "flagged" {
		t.Fatalf("a success for 60.000 on a 50.000 deposit = %d %s", h.Status, h.Raw)
	}
	ev := event("evt-2", other, payments.DepositSucceeded, 20_000)
	ev.ProviderRef = "someone-else"
	w.hook(ev)
	if c := w.balance(w.yassine.ID, "cash"); c != 0 {
		t.Errorf("cash = %d, want nothing credited", c)
	}
	for ref, want := range map[string]string{ref: "amount_mismatch", other: "provider_ref_mismatch"} {
		if f := w.text(`SELECT flag FROM payments WHERE ref = $1`, ref); f != want {
			t.Errorf("%s flag = %q, want %s", ref, f, want)
		}
	}
	// Flagged is the owner's: a correct success afterwards still credits nothing by itself.
	w.hook(event("evt-3", ref, payments.DepositSucceeded, 50_000))
	if c := w.balance(w.yassine.ID, "cash"); c != 0 {
		t.Errorf("cash = %d after a flagged deposit's next event, want 0", c)
	}
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatal(err)
	}
	var flagged int64
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if sum, ok := m.Data.(metricdata.Sum[int64]); ok && m.Name == "payments.flagged" {
				for _, dp := range sum.DataPoints {
					flagged += dp.Value
				}
			}
		}
	}
	if flagged != 2 {
		t.Errorf("payments.flagged = %d, want 2", flagged)
	}
}

// TestDepositBlockedOnBreak (spec §5.10): a player on a break or self-excluded can't open a deposit.
func TestDepositBlockedOnBreak(t *testing.T) {
	w := newWorld(t)
	w.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `INSERT INTO safer_settings (player_id, break_until) VALUES ($1, now() + interval '1 day')`, w.yassine.ID)
		return err
	})
	w.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `INSERT INTO safer_settings (player_id, excluded_until) VALUES ($1, now() + interval '200 days')`, w.nour.ID)
		return err
	})
	for who, code := range map[string]string{"yassine": "ON_BREAK", "nour": "SELF_EXCLUDED"} {
		a := w.yassine
		if who == "nour" {
			a = w.nour
		}
		r := w.as(a).Do(http.MethodPost, "/api/deposits", map[string]any{"method": "card", "amountMillimes": 50_000}, key())
		if r.Status != http.StatusForbidden || r.Code() != code || details(r)["until"] == nil {
			t.Errorf("%s: %d %s, want 403 %s with until", who, r.Status, r.Raw, code)
		}
	}
	if n := w.count(`SELECT count(*) FROM payments`); n != 0 {
		t.Errorf("%d payments opened, want none", n)
	}
}

// TestNoDepositLimit (Decided: no deposit limits): any amount within the provider's own minimum and maximum, as
// often as the player likes; outside the provider's range is a field error. A bonus code is accepted (M12 reads it).
func TestNoDepositLimit(t *testing.T) {
	w := newWorld(t)
	y := w.as(w.yassine)
	for range 3 {
		w.deposit(y, 90_000_000) // 90 000 TND each
	}
	for _, amount := range []int64{0, -5, 999, 100_000_001} {
		r := y.Do(http.MethodPost, "/api/deposits", map[string]any{"method": "card", "amountMillimes": amount}, key())
		if r.Status != http.StatusBadRequest || field(r, "amountMillimes") == "" {
			t.Errorf("amount %d: %d %s, want 400 on amountMillimes", amount, r.Status, r.Raw)
		}
	}
	if r := y.Do(http.MethodPost, "/api/deposits", map[string]any{"method": "cash", "amountMillimes": 5_000}, key()); r.Status != http.StatusBadRequest || field(r, "method") == "" {
		t.Errorf("method cash: %d %s, want 400 on method", r.Status, r.Raw)
	}
	if r := y.Do(http.MethodPost, "/api/deposits", map[string]any{"method": "voucher", "amountMillimes": 5_000}, key()); r.Status != http.StatusCreated {
		t.Errorf("a voucher: %d %s", r.Status, r.Raw)
	}
}

// TestDepositRepaysDebtFirst (spec §5.12): a credited deposit pays off what the player owes before reaching cash.
func TestDepositRepaysDebtFirst(t *testing.T) {
	w := newWorld(t)
	w.post(ledger.KindWin, ledger.PrefixBT, w.wallet(w.yassine.ID, "debt"), w.wallet(0, "house"), 3_000) // owes 3.000
	ref := w.deposit(w.as(w.yassine), 10_000)
	w.hook(event("evt-1", ref, payments.DepositSucceeded, 10_000))
	if d, c := w.balance(w.yassine.ID, "debt"), w.balance(w.yassine.ID, "cash"); d != 0 || c != 7_000 {
		t.Errorf("debt %d, cash %d; want 0 and 7 000", d, c)
	}
}

// TestDepositIdempotencyKey (spec §8.1): the same key and body answer the same deposit; another body under the key
// is refused; no key is refused.
func TestDepositIdempotencyKey(t *testing.T) {
	w := newWorld(t)
	y, k := w.as(w.yassine), key()
	body := map[string]any{"method": "card", "amountMillimes": 50_000}
	first, again := y.Do(http.MethodPost, "/api/deposits", body, k), y.Do(http.MethodPost, "/api/deposits", body, k)
	if first.Status != http.StatusCreated || again.Raw != first.Raw {
		t.Fatalf("the same request twice: %d %s, then %d %s", first.Status, first.Raw, again.Status, again.Raw)
	}
	if r := y.Do(http.MethodPost, "/api/deposits", map[string]any{"method": "card", "amountMillimes": 60_000}, k); r.Status != http.StatusUnprocessableEntity {
		t.Errorf("another body under the key: %d, want 422", r.Status)
	}
	if r := y.Do(http.MethodPost, "/api/deposits", body, ""); r.Status != http.StatusBadRequest || r.Code() != "IDEMPOTENCY_KEY_REQUIRED" {
		t.Errorf("no key: %d %s", r.Status, r.Raw)
	}
	if n := w.count(`SELECT count(*) FROM payments`); n != 1 {
		t.Errorf("%d payments, want 1", n)
	}
}

// TestDepositsAreThePlayers: a deposit's status is only its own player's; staff can't open one; the webhook lives
// only on the hooks host; an unknown provider or reference is not found (and the provider retries).
func TestDepositsAreThePlayers(t *testing.T) {
	w := newWorld(t)
	ref := w.deposit(w.as(w.yassine), 50_000)
	if r := w.as(w.nour).Do(http.MethodGet, "/api/deposits/"+ref, nil, ""); r.Status != http.StatusNotFound {
		t.Errorf("another player's deposit: %d", r.Status)
	}
	if r := w.as(w.admin).Do(http.MethodPost, "/api/deposits", map[string]any{"method": "card", "amountMillimes": 5_000}, key()); r.Status != http.StatusForbidden {
		t.Errorf("staff opening a deposit: %d", r.Status)
	}
	onPlayerHost := w.gw.Delivery(event("evt-1", ref, payments.DepositSucceeded, 50_000), w.clock.Now())
	req, _ := http.NewRequest(http.MethodPost, w.srv.URL+onPlayerHost.URL.Path, onPlayerHost.Body)
	req.Header, req.Host = onPlayerHost.Header, "localhost"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("the webhook on the player host: %d", resp.StatusCode)
	}
	wrong := w.gw.Delivery(event("evt-1", ref, payments.DepositSucceeded, 50_000), w.clock.Now())
	wrong.URL.Path = "/hooks/payments/other"
	if h := w.deliverTo(w.srv, wrong); h.Status != http.StatusNotFound {
		t.Errorf("an unknown provider: %d", h.Status)
	}
	if h := w.hook(event("evt-9", "DP-999999", payments.DepositSucceeded, 50_000)); h.Status != http.StatusNotFound {
		t.Errorf("an unknown reference: %d %s", h.Status, h.Raw)
	}
	if n := w.count(`SELECT count(*) FROM payment_events WHERE verified`); n != 0 {
		t.Errorf("%d events stored for nothing, want 0 (the provider retries)", n)
	}
	if c := w.balance(w.yassine.ID, "cash"); c != 0 {
		t.Errorf("cash = %d, want 0", c)
	}
}

// TestProviderDownForDeposits (spec §11.6): the provider failing to open its page answers 503 and keeps nothing.
func TestProviderDownForDeposits(t *testing.T) {
	w := newWorld(t)
	w.gw.DepositErr = errors.New("connection refused")
	r := w.as(w.yassine).Do(http.MethodPost, "/api/deposits", map[string]any{"method": "card", "amountMillimes": 50_000}, key())
	if r.Status != http.StatusServiceUnavailable || r.Code() != "PROVIDER_UNAVAILABLE" {
		t.Errorf("provider down: %d %s", r.Status, r.Raw)
	}
	if n := w.count(`SELECT count(*) FROM payments`); n != 0 {
		t.Errorf("%d payments kept, want 0", n)
	}
}

// TestNoProviderNoPayments: production until O5 has no gateway: payments answer 503, the webhook and the dev pay
// page don't exist.
func TestNoProviderNoPayments(t *testing.T) {
	w := newWorld(t)
	srv := w.serve(&payments.Service{Pool: w.pool, Now: w.clock.Now})
	y := w.on(srv, w.yassine)
	if r := y.Do(http.MethodPost, "/api/deposits", map[string]any{"method": "card", "amountMillimes": 50_000}, key()); r.Status != http.StatusServiceUnavailable || r.Code() != "PROVIDER_UNAVAILABLE" {
		t.Errorf("a deposit: %d %s", r.Status, r.Raw)
	}
	if r := y.Do(http.MethodPost, "/api/withdrawals", map[string]any{"method": "bank", "amountMillimes": 50_000}, key()); r.Status != http.StatusServiceUnavailable || r.Code() != "PROVIDER_UNAVAILABLE" {
		t.Errorf("a withdrawal: %d %s", r.Status, r.Raw)
	}
	if h := w.deliverTo(srv, w.gw.Delivery(event("evt-1", "DP-1", payments.DepositSucceeded, 50_000), w.clock.Now())); h.Status != http.StatusNotFound {
		t.Errorf("the webhook: %d", h.Status)
	}
	if r := y.Do(http.MethodGet, "/api/dev/pay/DP-1", nil, ""); r.Status != http.StatusNotFound {
		t.Errorf("the dev pay page: %d", r.Status)
	}
}

// TestDevPayPage: the fake's hosted page shows the deposit, and its buttons send the fake's signed webhooks, with
// the nasty cases on request (the success twice, a failure after it).
func TestDevPayPage(t *testing.T) {
	w := newWorld(t)
	y := w.as(w.yassine)
	ref := w.deposit(y, 50_000)
	page := y.Do(http.MethodGet, "/api/dev/pay/"+ref, nil, "")
	if page.Status != http.StatusOK || !strings.Contains(page.Raw, ref) || !strings.Contains(page.Raw, "50.000") || !strings.Contains(page.Raw, "Succeed") {
		t.Fatalf("the page: %d %s", page.Status, page.Raw)
	}
	y.Do(http.MethodPost, "/api/dev/pay/"+ref+"?outcome=duplicate", nil, "")
	if n, c := w.count(credits), w.balance(w.yassine.ID, "cash"); n != 1 || c != 50_000 {
		t.Errorf("succeed twice: %d credits, cash %d; want 1 and 50 000", n, c)
	}
	y.Do(http.MethodPost, "/api/dev/pay/"+ref+"?outcome=fail", nil, "")
	if s := w.status(ref); s != "succeeded" {
		t.Errorf("a failure after the success: %s", s)
	}
	failed := w.deposit(y, 20_000)
	y.Do(http.MethodPost, "/api/dev/pay/"+failed+"?outcome=fail", nil, "")
	if s := w.status(failed); s != "failed" {
		t.Errorf("fail: %s", s)
	}
}
