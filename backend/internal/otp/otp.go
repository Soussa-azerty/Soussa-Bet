// Package otp is the one-time SMS codes (spec §10.3): 6 digits from crypto/rand, stored only as an HMAC bound to
// what they confirm, short-lived, 3 attempts, single use, a 60-second resend cooldown.
package otp

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/crypto"
)

// Purpose says what a code confirms.
type Purpose string

const (
	SignupMobile   Purpose = "signup_mobile"
	DeviceTakeover Purpose = "device_takeover"
)

const (
	maxAttempts = 3
	cooldown    = 60 * time.Second
)

var (
	ErrExpired = errors.New("otp: the code has expired") // also an unknown challenge: 410 CODE_EXPIRED
	ErrLocked  = errors.New("otp: too many wrong codes") // 423 CODE_LOCKED
	ErrUsed    = errors.New("otp: the code was already used")
)

// InvalidError: a wrong code; AttemptsLeft before the challenge locks (400 CODE_INVALID details.attemptsLeft).
type InvalidError struct{ AttemptsLeft int }

func (e InvalidError) Error() string {
	return fmt.Sprintf("otp: wrong code, %d attempts left", e.AttemptsLeft)
}

// CooldownError: a new code for the same purpose and account was asked for too soon (429 with Retry-After).
type CooldownError struct{ RetryAfter time.Duration }

func (e CooldownError) Error() string { return fmt.Sprintf("otp: ask again in %s", e.RetryAfter) }

// DevCode passes any code check when Codes.Dev is set (ENV=dev only).
const DevCode = "000000"

// Codes makes and checks codes; Now is the clock (time.Now in production).
type Codes struct {
	Keys *crypto.Keyring
	Now  func() time.Time
	Dev  bool // shortcut: DevCode passes every SMS code, and package auth skips staff TOTP entirely; remove once a real SMS provider and enrolled authenticators are in use
}

// DevBypass reports whether code is DevCode with the dev bypass on; false on a nil Codes.
func (c *Codes) DevBypass(code string) bool { return c != nil && c.Dev && code == DevCode }

// Create makes a code for purpose, bound to binding (an amount, a device), valid for ttl; the caller sends it by
// SMS in the same transaction. subjectID is the account (0 for a sign-up, which has no account and no cooldown).
func (c *Codes) Create(ctx context.Context, tx pgx.Tx, purpose Purpose, subjectID int64, binding []byte, ttl time.Duration) (challengeID, code string, err error) {
	now, q := c.Now(), New(tx)
	var subject *int64
	if subjectID != 0 {
		subject = &subjectID
		last, lastErr := q.LastCreated(ctx, LastCreatedParams{Purpose: string(purpose), SubjectID: subject})
		switch {
		case lastErr == nil && now.Sub(last) < cooldown:
			return "", "", CooldownError{RetryAfter: cooldown - now.Sub(last)}
		case lastErr != nil && !errors.Is(lastErr, pgx.ErrNoRows):
			return "", "", fmt.Errorf("otp: %w", lastErr)
		}
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", "", err
	}
	code = fmt.Sprintf("%06d", n.Int64())
	id, err := q.Insert(ctx, InsertParams{Purpose: string(purpose), SubjectID: subject, CodeHmac: c.Keys.CodeHMAC(code, binding),
		CreatedAt: now, ExpiresAt: now.Add(ttl)})
	if err != nil {
		return "", "", fmt.Errorf("otp: %w", err)
	}
	return id.String(), code, nil
}

// Subject is the account a challenge of this purpose was made for; ErrExpired when there is none.
func (c *Codes) Subject(ctx context.Context, q DBTX, challengeID string, purpose Purpose) (int64, error) {
	id, err := uuid.Parse(challengeID)
	if err != nil {
		return 0, ErrExpired
	}
	subject, err := New(q).SubjectOf(ctx, SubjectOfParams{ID: id, Purpose: string(purpose)})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && subject == nil) {
		return 0, ErrExpired
	}
	if err != nil {
		return 0, fmt.Errorf("otp: %w", err)
	}
	return *subject, nil
}

// Verify checks code against the challenge and binding. It commits on its own: a wrong code counts even when the
// caller then rolls back, and a right one is used up.
func (c *Codes) Verify(ctx context.Context, pool *pgxpool.Pool, challengeID, code string, binding []byte) error {
	id, err := uuid.Parse(challengeID)
	if err != nil {
		return ErrExpired
	}
	var result error
	err = pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		q := New(tx)
		ch, lockErr := q.Lock(ctx, id)
		if errors.Is(lockErr, pgx.ErrNoRows) {
			result = ErrExpired
			return nil
		}
		if lockErr != nil {
			return lockErr
		}
		switch {
		case ch.UsedAt != nil:
			result = ErrUsed
		case ch.Attempts >= maxAttempts:
			result = ErrLocked
		case !c.Now().Before(ch.ExpiresAt):
			result = ErrExpired
		case !hmac.Equal(c.Keys.CodeHMAC(code, binding), ch.CodeHmac) && !c.DevBypass(code):
			if countErr := q.CountAttempt(ctx, id); countErr != nil {
				return countErr
			}
			if left := maxAttempts - int(ch.Attempts) - 1; left > 0 {
				result = InvalidError{AttemptsLeft: left}
			} else {
				result = ErrLocked
			}
		default:
			now := c.Now()
			return q.MarkUsed(ctx, MarkUsedParams{ID: id, UsedAt: &now})
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("otp: %w", err)
	}
	return result
}
