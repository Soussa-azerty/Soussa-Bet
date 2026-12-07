package fake_test

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"soussabet/backend/internal/payments"
	"soussabet/backend/internal/payments/fake"
)

var now = time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)

func newFake() *fake.Fake {
	return &fake.Fake{Secret: []byte("fake-test-signing-key-32-bytes!!"), Now: func() time.Time { return now }}
}

func parse(f *fake.Fake, ev payments.Event, signedAt time.Time, edit func(header string) string) error {
	r := f.Delivery(ev, signedAt)
	if edit != nil {
		r.Header.Set(fake.Header, edit(r.Header.Get(fake.Header)))
	}
	body, _ := io.ReadAll(r.Body)
	_, err := f.ParseWebhook(r, body)
	return err
}

// An old delivery can't be replayed with a fresh timestamp: the time is signed with the body (spec §10.5).
func TestTimestampIsSigned(t *testing.T) {
	f, old := newFake(), now.Add(-10*time.Minute)
	err := parse(f, payments.Event{ID: "evt-1", Ref: "DP-1", Kind: payments.DepositSucceeded, Amount: 5_000, At: old}, old,
		func(h string) string {
			return strings.Replace(h, fmt.Sprintf("t=%d", old.Unix()), fmt.Sprintf("t=%d", now.Unix()), 1)
		})
	if !errors.Is(err, payments.ErrBadSignature) {
		t.Errorf("a ten-minute-old delivery with a new timestamp: err = %v, want ErrBadSignature", err)
	}
}

// A signed event of a kind the fake doesn't send is refused rather than read as some other kind.
func TestUnknownKindRefused(t *testing.T) {
	if err := parse(newFake(), payments.Event{ID: "evt-2", Ref: "DP-1", Kind: "deposit_refunded", Amount: 5_000, At: now}, now, nil); err == nil {
		t.Error("kind deposit_refunded was accepted")
	}
}
