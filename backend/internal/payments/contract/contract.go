// Package contract is the suite every payments.Gateway must pass, the fake and each real adapter alike (spec §12):
// signed webhooks verify and anything else is refused, a retried event reads the same, amounts round-trip in whole
// millimes, and a payout asked for twice under one reference is one payout.
package contract

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"soussabet/backend/internal/money"
	"soussabet/backend/internal/payments"
)

// Harness is one gateway under test. Deliver is the webhook the provider sends for ev, signed at signedAt (a real
// adapter's harness signs with the sandbox's test secret, as the provider documents). Now is the gateway's clock.
type Harness struct {
	Gateway payments.Gateway
	Deliver func(ev payments.Event, signedAt time.Time) *http.Request
	Now     func() time.Time
}

// RunGatewayContract runs the suite against gateways from newHarness, a fresh one per case.
func RunGatewayContract(t *testing.T, newHarness func(t *testing.T) Harness) {
	t.Run("a signed webhook reads back every field", func(t *testing.T) {
		h := newHarness(t)
		for _, kind := range []string{payments.DepositSucceeded, payments.DepositFailed, payments.PayoutSucceeded, payments.PayoutFailed} {
			ev := event(h, kind, 12_345)
			got, err := parse(h, h.Deliver(ev, h.Now()))
			if err != nil {
				t.Fatalf("%s: %v", kind, err)
			}
			if got != ev {
				t.Errorf("%s: read %+v, want %+v", kind, got, ev)
			}
		}
	})
	t.Run("a changed body is refused", func(t *testing.T) {
		h := newHarness(t)
		r := h.Deliver(event(h, payments.DepositSucceeded, 5_000), h.Now())
		body := mustBody(t, r)
		tampered := bytes.Replace(body, []byte("5000"), []byte("9000"), 1)
		if bytes.Equal(tampered, body) {
			t.Fatal("the delivery's body doesn't carry the amount as 5000; the tamper changed nothing")
		}
		if _, err := h.Gateway.ParseWebhook(r, tampered); !errors.Is(err, payments.ErrBadSignature) {
			t.Errorf("a tampered body: err = %v, want ErrBadSignature", err)
		}
	})
	t.Run("a delivery signed more than 60 s away is refused", func(t *testing.T) {
		h := newHarness(t)
		for _, skew := range []time.Duration{-61 * time.Second, 61 * time.Second} {
			if _, err := parse(h, h.Deliver(event(h, payments.DepositSucceeded, 5_000), h.Now().Add(skew))); !errors.Is(err, payments.ErrBadSignature) {
				t.Errorf("signed %v from now: err = %v, want ErrBadSignature", skew, err)
			}
		}
		if _, err := parse(h, h.Deliver(event(h, payments.DepositSucceeded, 5_000), h.Now().Add(-59*time.Second))); err != nil {
			t.Errorf("signed 59 s ago: %v, want accepted", err)
		}
	})
	t.Run("a retried event reads the same", func(t *testing.T) {
		h := newHarness(t)
		ev := event(h, payments.PayoutSucceeded, 70_000)
		first, err1 := parse(h, h.Deliver(ev, h.Now()))
		second, err2 := parse(h, h.Deliver(ev, h.Now()))
		if err1 != nil || err2 != nil || first != second || first.ID != ev.ID {
			t.Errorf("the same event twice: %+v (%v) and %+v (%v)", first, err1, second, err2)
		}
	})
	t.Run("amounts round-trip in whole millimes", func(t *testing.T) {
		h := newHarness(t)
		for _, amount := range []money.Millimes{1, 999, 12_345, 1_000_000_001} {
			got, err := parse(h, h.Deliver(event(h, payments.DepositSucceeded, amount), h.Now()))
			if err != nil || got.Amount != amount {
				t.Errorf("amount %d read as %d (%v)", amount, got.Amount, err)
			}
		}
	})
	t.Run("a deposit opens a hosted page", func(t *testing.T) {
		h := newHarness(t)
		url, ref, err := h.Gateway.CreateDeposit(context.Background(), payments.DepositRequest{Ref: "DP-7", Amount: 50_000, Method: "card", ReturnURL: "/wallet/deposits/DP-7"})
		if err != nil || url == "" || ref == "" {
			t.Errorf("CreateDeposit = %q, %q, %v; want a page and a provider reference", url, ref, err)
		}
	})
	t.Run("a payout asked for twice under one reference is one payout", func(t *testing.T) {
		h := newHarness(t)
		in := payments.PayoutRequest{Ref: "WD-9", Amount: 40_000, Method: "bank"}
		first, err1 := h.Gateway.CreatePayout(context.Background(), in)
		second, err2 := h.Gateway.CreatePayout(context.Background(), in)
		if errors.Is(err1, payments.ErrManual) && errors.Is(err2, payments.ErrManual) {
			return // the owner pays this provider's payouts: nothing was sent twice
		}
		if err1 != nil || err2 != nil || first == "" || first != second {
			t.Errorf("CreatePayout twice = %q (%v), %q (%v); want the same payout", first, err1, second, err2)
		}
	})
}

func event(h Harness, kind string, amount money.Millimes) payments.Event {
	return payments.Event{ID: "evt-" + kind, Ref: "DP-41", ProviderRef: "prov-41", Kind: kind, Amount: amount,
		At: h.Now().Add(-time.Minute).UTC().Truncate(time.Second)}
}

func parse(h Harness, r *http.Request) (payments.Event, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return payments.Event{}, err
	}
	return h.Gateway.ParseWebhook(r, body)
}

// mustBody reads r's body and puts it back, so r can still be parsed.
func mustBody(t *testing.T, r *http.Request) []byte {
	t.Helper()
	b, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	r.Body = io.NopCloser(bytes.NewReader(b))
	return b
}
