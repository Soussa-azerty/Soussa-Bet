// Package fake is the payment provider used until O5 picks a real one (dev and tests): its hosted page is a dev stub
// with Succeed and Fail buttons (package payments serves it), payouts are accepted at once, and webhooks are
// HMAC-signed like a real provider's. Its errors are scriptable, for the nasty cases (spec §12).
package fake

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"soussabet/backend/internal/money"
	"soussabet/backend/internal/payments"
)

// Header carries the signature: "t=<unix seconds>,v1=<hex HMAC-SHA256 of t + "." + raw body>".
const Header = "Fake-Signature"

const (
	minAmount money.Millimes = 1_000       // 1.000 TND: the fake's own minimum and maximum per payment
	maxAmount money.Millimes = 100_000_000 // 100 000.000 TND
	maxSkew                  = 60 * time.Second
)

// Fake is the provider. Secret signs its webhooks and Now is its clock. DepositErr and PayoutErr, when set, are what
// CreateDeposit and CreatePayout answer (payments.ErrManual leaves payouts to the owner, O15).
type Fake struct {
	Secret     []byte
	Now        func() time.Time
	DepositErr error
	PayoutErr  error
}

// CreateDeposit sends the player to the dev pay page; the provider's reference is derived from ours. The page
// returns the player to the deposit's own status page, so ReturnURL isn't needed here.
func (f *Fake) CreateDeposit(_ context.Context, in payments.DepositRequest) (string, string, error) {
	if err := f.check(in.Amount, f.DepositErr); err != nil {
		return "", "", err
	}
	return "/api/dev/pay/" + url.PathEscape(in.Ref), "fake-" + in.Ref, nil
}

// CreatePayout accepts the payout; the same Ref gives the same payout.
func (f *Fake) CreatePayout(_ context.Context, in payments.PayoutRequest) (string, error) {
	if err := f.check(in.Amount, f.PayoutErr); err != nil {
		return "", err
	}
	return "fake-" + in.Ref, nil
}

func (f *Fake) check(amount money.Millimes, scripted error) error {
	if scripted != nil {
		return scripted
	}
	if amount < minAmount || amount > maxAmount {
		return payments.ErrAmount
	}
	return nil
}

type wire struct {
	ID          string    `json:"id"`
	Ref         string    `json:"ref"`
	ProviderRef string    `json:"providerRef"`
	Kind        string    `json:"kind"`
	Amount      int64     `json:"amountMillimes"`
	At          time.Time `json:"at"`
}

func (f *Fake) sign(t int64, body []byte) []byte {
	m := hmac.New(sha256.New, f.Secret)
	m.Write([]byte(strconv.FormatInt(t, 10) + "."))
	m.Write(body)
	return m.Sum(nil)
}

// ParseWebhook checks the signature and its time first, then reads the event strictly.
func (f *Fake) ParseWebhook(r *http.Request, body []byte) (payments.Event, error) {
	var t int64
	var sig []byte
	for part := range strings.SplitSeq(r.Header.Get(Header), ",") {
		k, v, _ := strings.Cut(part, "=")
		switch k {
		case "t":
			t, _ = strconv.ParseInt(v, 10, 64)
		case "v1":
			sig, _ = hex.DecodeString(v)
		}
	}
	if t == 0 || !hmac.Equal(sig, f.sign(t, body)) {
		return payments.Event{}, payments.ErrBadSignature
	}
	if d := f.Now().Sub(time.Unix(t, 0)); d > maxSkew || d < -maxSkew {
		return payments.Event{}, payments.ErrBadSignature
	}
	var w wire
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&w); err != nil {
		return payments.Event{}, fmt.Errorf("fake: event: %w", err)
	}
	switch {
	case w.ID == "" || w.Ref == "" || w.Amount <= 0:
		return payments.Event{}, fmt.Errorf("fake: event %q is incomplete", w.ID)
	case w.Kind != payments.DepositSucceeded && w.Kind != payments.DepositFailed && w.Kind != payments.PayoutSucceeded && w.Kind != payments.PayoutFailed:
		return payments.Event{}, fmt.Errorf("fake: event kind %q", w.Kind)
	}
	return payments.Event{ID: w.ID, Ref: w.Ref, ProviderRef: w.ProviderRef, Kind: w.Kind, Amount: money.Millimes(w.Amount), At: w.At.UTC()}, nil
}

// Delivery is the webhook the fake sends for ev, signed at signedAt.
func (f *Fake) Delivery(ev payments.Event, signedAt time.Time) *http.Request {
	body, _ := json.Marshal(wire{ID: ev.ID, Ref: ev.Ref, ProviderRef: ev.ProviderRef, Kind: ev.Kind, Amount: int64(ev.Amount), At: ev.At.UTC()})
	r, _ := http.NewRequest(http.MethodPost, "/hooks/payments/fake", bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(Header, fmt.Sprintf("t=%d,v1=%x", signedAt.Unix(), f.sign(signedAt.Unix(), body)))
	return r
}
