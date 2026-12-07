//go:build integration

package otp_test

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/otp"
)

// clock is a settable time for the codes' expiry and cooldown.
type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

func setup(t *testing.T) (*pgxpool.Pool, *otp.Codes, *clock, int64) {
	t.Helper()
	pool := dbtest.AsApp(t, dbtest.New(t))
	c := &clock{now: time.Date(2026, 10, 17, 17, 0, 0, 0, time.UTC)}
	codes := &otp.Codes{Keys: crypto.DevKeyring(crypto.Argon2{MemoryKiB: 1024, Time: 1, Threads: 1}), Now: c.Now}
	var owner int64
	err := db.WithTx(context.Background(), pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		a, err := accounts.Create(context.Background(), tx, accounts.CreateInput{Role: accounts.Owner, DisplayName: "Owner"})
		owner = a.ID
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return pool, codes, c, owner
}

func create(t *testing.T, pool *pgxpool.Pool, codes *otp.Codes, subject int64, binding string) (id, code string) {
	t.Helper()
	err := db.WithTx(context.Background(), pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		var err error
		id, code, err = codes.Create(context.Background(), tx, otp.DeviceTakeover, subject, []byte(binding), 5*time.Minute)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return id, code
}

func wrong(code string) string {
	if code == "000000" {
		return "000001"
	}
	return "000000"
}

func TestVerifyOK(t *testing.T) {
	pool, codes, _, owner := setup(t)
	id, code := create(t, pool, codes, owner, "device:7")
	if !regexp.MustCompile(`^\d{6}$`).MatchString(code) {
		t.Fatalf("code %q is not 6 digits", code)
	}
	if err := codes.Verify(context.Background(), pool, id, code, []byte("device:7")); err != nil {
		t.Fatalf("right code: %v", err)
	}
}

// DevCode passes only with Dev on (ENV=dev); otherwise it is just a wrong code.
func TestDevCode(t *testing.T) {
	pool, codes, _, owner := setup(t)
	id, code := create(t, pool, codes, owner, "device:7")
	if code != otp.DevCode {
		var invalid otp.InvalidError
		if err := codes.Verify(context.Background(), pool, id, otp.DevCode, []byte("device:7")); !errors.As(err, &invalid) {
			t.Fatalf("dev code with Dev off: %v, want InvalidError", err)
		}
	}
	codes.Dev = true
	if err := codes.Verify(context.Background(), pool, id, otp.DevCode, []byte("device:7")); err != nil {
		t.Fatalf("dev code with Dev on: %v", err)
	}
	if (*otp.Codes)(nil).DevBypass(otp.DevCode) {
		t.Fatal("nil Codes allowed the dev code")
	}
}

func TestWrongCodeCountsDown(t *testing.T) {
	pool, codes, _, owner := setup(t)
	id, code := create(t, pool, codes, owner, "device:7")
	for _, left := range []int{2, 1} {
		var invalid otp.InvalidError
		if err := codes.Verify(context.Background(), pool, id, wrong(code), []byte("device:7")); !errors.As(err, &invalid) || invalid.AttemptsLeft != left {
			t.Fatalf("wrong code: %v, want InvalidError{AttemptsLeft: %d}", err, left)
		}
	}
	if err := codes.Verify(context.Background(), pool, id, wrong(code), []byte("device:7")); !errors.Is(err, otp.ErrLocked) {
		t.Fatalf("3rd wrong code: %v, want ErrLocked", err)
	}
	if err := codes.Verify(context.Background(), pool, id, code, []byte("device:7")); !errors.Is(err, otp.ErrLocked) {
		t.Fatalf("right code after locking: %v, want ErrLocked", err)
	}
}

// A wrong attempt counts even though the caller's own transaction rolls back (Verify commits it itself).
func TestWrongAttemptSurvivesRollback(t *testing.T) {
	pool, codes, _, owner := setup(t)
	id, code := create(t, pool, codes, owner, "device:7")
	_ = db.WithTx(context.Background(), pool, pgx.TxOptions{}, func(pgx.Tx) error {
		return codes.Verify(context.Background(), pool, id, wrong(code), []byte("device:7"))
	})
	var invalid otp.InvalidError
	if err := codes.Verify(context.Background(), pool, id, wrong(code), []byte("device:7")); !errors.As(err, &invalid) || invalid.AttemptsLeft != 1 {
		t.Fatalf("after a rolled-back caller: %v, want 1 attempt left", err)
	}
}

func TestExpired(t *testing.T) {
	pool, codes, c, owner := setup(t)
	id, code := create(t, pool, codes, owner, "device:7")
	c.now = c.now.Add(5*time.Minute + time.Second)
	if err := codes.Verify(context.Background(), pool, id, code, []byte("device:7")); !errors.Is(err, otp.ErrExpired) {
		t.Fatalf("after 5 min 1 s: %v, want ErrExpired", err)
	}
}

func TestBindingMismatchFails(t *testing.T) {
	pool, codes, _, owner := setup(t)
	id, code := create(t, pool, codes, owner, "amount:50000")
	var invalid otp.InvalidError
	if err := codes.Verify(context.Background(), pool, id, code, []byte("amount:50001")); !errors.As(err, &invalid) {
		t.Fatalf("same code, another amount: %v, want InvalidError", err)
	}
}

func TestSingleUse(t *testing.T) {
	pool, codes, _, owner := setup(t)
	id, code := create(t, pool, codes, owner, "device:7")
	if err := codes.Verify(context.Background(), pool, id, code, []byte("device:7")); err != nil {
		t.Fatal(err)
	}
	if err := codes.Verify(context.Background(), pool, id, code, []byte("device:7")); !errors.Is(err, otp.ErrUsed) {
		t.Fatalf("second use: %v, want ErrUsed", err)
	}
	if err := codes.Verify(context.Background(), pool, "0b9e2a3c-6f0d-4c1e-9a55-2f3d1c7e8b10", code, nil); !errors.Is(err, otp.ErrExpired) {
		t.Fatalf("unknown challenge: %v, want ErrExpired", err)
	}
}

// Subject tells which account a challenge belongs to (the takeover step only knows the challenge ID).
func TestSubject(t *testing.T) {
	pool, codes, _, owner := setup(t)
	id, _ := create(t, pool, codes, owner, "device:7")
	if got, err := codes.Subject(context.Background(), pool, id, otp.DeviceTakeover); err != nil || got != owner {
		t.Fatalf("Subject = %d, %v; want %d", got, err, owner)
	}
	if _, err := codes.Subject(context.Background(), pool, id, otp.SignupMobile); !errors.Is(err, otp.ErrExpired) {
		t.Fatalf("Subject for another purpose: %v, want ErrExpired", err)
	}
	if _, err := codes.Subject(context.Background(), pool, "not-a-uuid", otp.DeviceTakeover); !errors.Is(err, otp.ErrExpired) {
		t.Fatalf("Subject of a malformed ID: %v, want ErrExpired", err)
	}
}

func TestResendCooldown(t *testing.T) {
	pool, codes, c, owner := setup(t)
	create(t, pool, codes, owner, "device:7")
	c.now = c.now.Add(59 * time.Second)
	err := db.WithTx(context.Background(), pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		_, _, err := codes.Create(context.Background(), tx, otp.DeviceTakeover, owner, []byte("device:7"), 5*time.Minute)
		return err
	})
	var cooldown otp.CooldownError
	if !errors.As(err, &cooldown) || cooldown.RetryAfter != time.Second {
		t.Fatalf("resend after 59 s: %v, want CooldownError{1s}", err)
	}
	c.now = c.now.Add(time.Second)
	create(t, pool, codes, owner, "device:7")
}
