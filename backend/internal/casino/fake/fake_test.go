package fake_test

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"soussabet/backend/internal/casino"
	"soussabet/backend/internal/casino/fake"
)

var now = time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)

func newFake() *fake.Fake {
	return &fake.Fake{Secret: []byte("fake-test-signing-key-32-bytes!!"), Now: func() time.Time { return now }}
}

func TestScriptedOutageAndSlowness(t *testing.T) {
	down := errors.New("down")
	f := newFake()
	f.Err = down
	if _, err := f.Launch(context.Background(), casino.LaunchRequest{GameID: "fake-bulldog-bonanza", Mode: casino.ModeDemo}); !errors.Is(err, down) {
		t.Errorf("Launch with Err set = %v, want it", err)
	}
	f = newFake()
	f.Delay = time.Minute
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if _, err := f.Catalog(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a slow Catalog past its deadline = %v, want DeadlineExceeded", err)
	}
}

func TestRTPChoices(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	if err := f.SetRTP(ctx, "fake-bulldog-bonanza", 9_200); err != nil {
		t.Fatal(err)
	}
	games, _ := f.Catalog(ctx)
	for _, g := range games {
		if g.ID == "fake-bulldog-bonanza" && g.RTPBP != 9_200 {
			t.Errorf("after SetRTP the catalog says %d, want 9200", g.RTPBP)
		}
	}
	if err := f.SetRTP(ctx, "fake-bulldog-bonanza", 9_500); err == nil || errors.Is(err, casino.ErrUnsupported) {
		t.Errorf("an uncertified variant: %v, want refused", err)
	}
	if err := f.SetRTP(ctx, "fake-blackjack-vip", 9_730); !errors.Is(err, casino.ErrUnsupported) {
		t.Errorf("a live table: %v, want ErrUnsupported", err)
	}
	f.NoRTP = true
	if err := f.SetRTP(ctx, "fake-bulldog-bonanza", 9_400); !errors.Is(err, casino.ErrUnsupported) {
		t.Errorf("NoRTP: %v, want ErrUnsupported", err)
	}
}

func TestIncompleteCallbackRefused(t *testing.T) {
	f := newFake()
	for _, c := range []casino.Callback{
		{Op: casino.OpDebit, Token: "s", TxnID: "t1", RoundID: "r1"},       // no amount
		{Op: casino.OpDebit, Token: "s", RoundID: "r1", Amount: 5},         // no transaction ID
		{Op: casino.OpRollback, Token: "s", TxnID: "t2"},                   // cancels nothing
		{Op: "transfer", Token: "s", TxnID: "t3", RoundID: "r", Amount: 5}, // not a wallet verb
		{Op: casino.OpBalance}, // no token
	} {
		r := f.Callback(c, now)
		body, _ := io.ReadAll(r.Body)
		if _, err := f.ParseCallback(r, body); err == nil || errors.Is(err, casino.ErrBadSignature) {
			t.Errorf("%+v: %v, want refused as incomplete", c, err)
		}
	}
}
