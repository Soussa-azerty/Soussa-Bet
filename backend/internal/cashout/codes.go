package cashout

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"

	"soussabet/backend/internal/audit"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/notify"
	"soussabet/backend/internal/otp"
	"soussabet/backend/internal/ratelimit"
	"soussabet/backend/internal/settings"
	"soussabet/backend/internal/tunis"
)

// Codes makes and settles cash-out codes (spec §5.7): a 6-digit code for a fixed amount, held from the player's
// cash, collected only at the player's own counter, kept only as an HMAC keyed to that counter. Now is the clock.
type Codes struct {
	Keys *crypto.Keyring
	SMS  notify.Outbox
	Now  func() time.Time
}

// Code is a cash-out code as the player and the counter see it, never with its digits. IDs are public IDs.
type Code struct {
	Ref                    string
	Amount                 money.Millimes
	CreatedAt, ExpiresAt   time.Time
	PlayerID, PlayerName   string
	CounterID, CounterName string
}

const (
	resendCooldown = 60 * time.Second
	// shortcut: [N] hours is the owner's to set (counters.codeValidHours); production isn't ready while it's unset,
	// so this only serves dev and staging.
	defaultValidHours = 24
	checkFailures     = 5 // wrong codes per staff session in checkWindow lock its checks for checkLock (spec §5.7)
	checkWindow       = 10 * time.Minute
	checkLock         = 15 * time.Minute
	freshTries        = 5
)

var (
	errNotFound    = httpx.Problem{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Not found."}
	errCodeExpired = httpx.Problem{Status: http.StatusGone, Code: "CODE_EXPIRED", Message: "That code has expired."}
	errActive      = httpx.Problem{Status: http.StatusConflict, Code: "CONFLICT", Message: "There's already a cash-out code waiting.", Details: map[string]string{"reason": "CODE_ACTIVE"}}
	errSMSCap      = httpx.Problem{Status: http.StatusConflict, Code: "LIMIT_REACHED", Message: "This mobile has had too many messages today.", Details: limit{"SMS_CAP"}}
)

func closed(status string) error {
	return httpx.Problem{Status: http.StatusConflict, Code: "CONFLICT", Message: "This code is no longer waiting.", Details: map[string]string{"reason": strings.ToUpper(status)}}
}

func locked(until time.Time) error {
	return httpx.Problem{Status: http.StatusLocked, Code: "CODE_LOCKED", Message: "Too many wrong codes: code checks are paused for a while.",
		Details: map[string]string{"until": until.UTC().Format(time.RFC3339)}}
}

func (c *Codes) hmac(code string, counterID int64) []byte {
	return c.Keys.CodeHMAC(code, []byte("cashout_code:counter:"+strconv.FormatInt(counterID, 10)))
}

// fresh draws a code no waiting code at the counter uses (two at once drawing the same one fail on the index).
func (c *Codes) fresh(ctx context.Context, q *Queries, counterID int64) (string, []byte, error) {
	for range freshTries {
		n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
		if err != nil {
			return "", nil, err
		}
		plain := fmt.Sprintf("%06d", n.Int64())
		sum := c.hmac(plain, counterID)
		taken, err := q.CodeTaken(ctx, CodeTakenParams{CounterID: counterID, CodeHmac: sum})
		if err != nil || !taken {
			return plain, sum, err
		}
	}
	return "", nil, errors.New("cashout: no free code at this counter")
}

// text sends the code to the player's mobile, in their language (lang when they have none).
func (c *Codes) text(ctx context.Context, tx pgx.Tx, playerID int64, plain string, amount money.Millimes, expires time.Time, lang string) error {
	lang, err := notify.Language(ctx, tx, playerID, lang)
	if err != nil {
		return err
	}
	row, err := New(tx).Contact(ctx, playerID)
	if err != nil {
		return err
	}
	to, err := c.Keys.Open(row.MobileEnc, auth.MobileAAD(playerID), row.KeyID)
	if err != nil {
		return err
	}
	err = c.SMS.Enqueue(ctx, tx, notify.SMS{To: string(to), Template: "cashout_code", Lang: lang,
		Data: map[string]string{"code": plain, "amount": money.Format(amount, lang), "until": tunis.In(expires).Format("02/01 15:04")}})
	if errors.Is(err, notify.ErrSMSCap) {
		return errSMSCap
	}
	return err
}

// Request puts amount of the player's cash on hold behind a new code at their counter (CC-), texts the code in lang
// and returns it: the only time its digits leave the server (spec §5.7). It counts as a withdrawal (channel code).
func (c *Codes) Request(ctx context.Context, tx pgx.Tx, playerID int64, amount money.Millimes, lang string) (Code, string, error) {
	if amount <= 0 {
		return Code{}, "", httpx.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Check the highlighted fields.",
			Details: map[string]any{"fields": map[string]string{"amountMillimes": "common.validation.amount"}}}
	}
	if err := CheckWithdrawable(ctx, tx, playerID, amount, ChannelCode); err != nil {
		return Code{}, "", err
	}
	q := New(tx)
	if active, err := q.HasWaitingCode(ctx, playerID); err != nil || active {
		if err == nil {
			err = errActive
		}
		return Code{}, "", err
	}
	counterID, err := q.PlayerCounter(ctx, playerID)
	if err != nil {
		return Code{}, "", err
	}
	plain, sum, err := c.fresh(ctx, q, counterID)
	if err != nil {
		return Code{}, "", err
	}
	pw, err := ledger.PlayerWalletsOf(ctx, tx, playerID)
	if err != nil {
		return Code{}, "", err
	}
	txn, err := ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindCodeRequest, Prefix: ledger.PrefixCC, InitiatorID: playerID,
		Legs: []ledger.Leg{{WalletID: pw.Cash, Amount: -amount}, {WalletID: pw.Hold, Amount: amount}}})
	if err != nil {
		return Code{}, "", err
	}
	s, err := settings.Get(ctx, tx)
	if err != nil {
		return Code{}, "", err
	}
	hours := defaultValidHours
	if s.Counters.CodeValidHours != nil {
		hours = *s.Counters.CodeValidHours
	}
	now := c.Now()
	expires := now.Add(time.Duration(hours) * time.Hour)
	if err = q.InsertCode(ctx, InsertCodeParams{Ref: txn.Ref, PlayerID: playerID, CounterID: counterID, CodeHmac: sum,
		Amount: int64(amount), SentAt: now, ExpiresAt: expires, HoldTxnID: txn.ID}); err != nil {
		return Code{}, "", err
	}
	if err = c.text(ctx, tx, playerID, plain, amount, expires, lang); err != nil {
		return Code{}, "", err
	}
	code, err := c.Current(ctx, tx, playerID)
	return code, plain, err
}

func waitingView(k WaitingCodeRow) Code {
	return Code{Ref: k.Ref, Amount: money.Millimes(k.Amount), CreatedAt: k.CreatedAt, ExpiresAt: k.ExpiresAt,
		PlayerID: k.PlayerPublicID, PlayerName: k.PlayerName, CounterID: k.CounterPublicID, CounterName: k.CounterName}
}

func lockedView(k LockCodeRow) Code {
	return Code{Ref: k.Ref, Amount: money.Millimes(k.Amount), CreatedAt: k.CreatedAt, ExpiresAt: k.ExpiresAt,
		PlayerID: k.PlayerPublicID, PlayerName: k.PlayerName, CounterID: k.CounterPublicID, CounterName: k.CounterName}
}

// Current is the player's waiting code (404 when there is none).
func (c *Codes) Current(ctx context.Context, q DBTX, playerID int64) (Code, error) {
	k, err := New(q).WaitingCode(ctx, WaitingCodeParams{PlayerID: &playerID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Code{}, errNotFound
	}
	return waitingView(k), err
}

// lock is one of the owner's codes by reference, locked, still waiting.
func lock(ctx context.Context, q *Queries, p LockCodeParams) (LockCodeRow, error) {
	k, err := q.LockCode(ctx, p)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return k, errNotFound
	case err != nil:
		return k, err
	case k.Status != "waiting":
		return k, closed(k.Status)
	}
	return k, nil
}

// Resend texts a new code for the player's waiting code (same reference and hold; the old code stops working), at
// most once a minute (otp.CooldownError). Only the HMAC is kept, so the old code can't be sent again.
func (c *Codes) Resend(ctx context.Context, tx pgx.Tx, playerID int64, ref, lang string) (Code, string, error) {
	q := New(tx)
	k, err := lock(ctx, q, LockCodeParams{Ref: ref, PlayerID: &playerID})
	if err != nil {
		return Code{}, "", err
	}
	now := c.Now()
	if !now.Before(k.ExpiresAt) {
		return Code{}, "", errCodeExpired
	}
	if wait := resendCooldown - now.Sub(k.SentAt); wait > 0 {
		return Code{}, "", otp.CooldownError{RetryAfter: wait}
	}
	plain, sum, err := c.fresh(ctx, q, k.CounterID)
	if err != nil {
		return Code{}, "", err
	}
	if err = q.NewCode(ctx, NewCodeParams{ID: k.ID, CodeHmac: sum, SentAt: now}); err != nil {
		return Code{}, "", err
	}
	return lockedView(k), plain, c.text(ctx, tx, playerID, plain, money.Millimes(k.Amount), k.ExpiresAt, lang)
}

// Cancel gives the player's waiting code's amount back to cash (CC-).
// Whether this brings back the day's cashback is open (O8); cashback (M8) decides.
func (c *Codes) Cancel(ctx context.Context, tx pgx.Tx, playerID int64, ref string) (ledger.Txn, Code, error) {
	k, err := lock(ctx, New(tx), LockCodeParams{Ref: ref, PlayerID: &playerID})
	if err != nil {
		return ledger.Txn{}, Code{}, err
	}
	txn, err := release(ctx, tx, k, "cancelled", &playerID, c.Now())
	return txn, lockedView(k), err
}

// release moves a code's hold back to cash and closes it as status (cancelled or expired).
func release(ctx context.Context, tx pgx.Tx, k LockCodeRow, status string, by *int64, at time.Time) (ledger.Txn, error) {
	pw, err := ledger.PlayerWalletsOf(ctx, tx, k.PlayerID)
	if err != nil {
		return ledger.Txn{}, err
	}
	var initiator int64
	if by != nil {
		initiator = *by
	}
	amount := money.Millimes(k.Amount)
	txn, err := ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindCodeRelease, Prefix: ledger.PrefixCC, InitiatorID: initiator,
		Meta: map[string]any{"code": k.Ref, "reason": status},
		Legs: []ledger.Leg{{WalletID: pw.Hold, Amount: -amount}, {WalletID: pw.Cash, Amount: amount}}})
	if err != nil {
		return ledger.Txn{}, err
	}
	return txn, New(tx).CloseCode(ctx, CloseCodeParams{ID: k.ID, Status: status, ClosedAt: &at, ClosedBy: by, ClosedTxnID: &txn.ID})
}

func sessionKey(sessionID int64) string { return "code:staff:" + strconv.FormatInt(sessionID, 10) }

func digits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

// unlocked refuses a staff session whose code checks are locked (a read: Pay passes its own transaction).
func (c *Codes) unlocked(ctx context.Context, q ratelimit.DBTX, sessionID int64) error {
	until, on, err := ratelimit.LockedUntil(ctx, q, sessionKey(sessionID), c.Now())
	if err != nil || !on {
		return err
	}
	return locked(until)
}

// failed counts a wrong code for the staff session, committed on its own (the request itself rolls back). The
// fifth in 10 minutes locks the session's code checks for 15 minutes, is audited and counts a lockout, which pages
// the owner (spec §5.7, §11.5).
func (c *Codes) failed(ctx context.Context, pool *pgxpool.Pool, counterID, sessionID int64, ip netip.Addr) error {
	key := sessionKey(sessionID)
	var refusal error
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		n, err := ratelimit.Hit(ctx, tx, key, checkWindow)
		if err != nil {
			return err
		}
		if n < checkFailures {
			refusal = httpx.Problem{Status: http.StatusBadRequest, Code: "CODE_INVALID", Message: "That code isn't right.",
				Details: map[string]int{"attemptsLeft": checkFailures - n}}
			return nil
		}
		until := c.Now().Add(checkLock)
		if err = ratelimit.Lock(ctx, tx, key, until); err != nil {
			return err
		}
		refusal = locked(until)
		return audit.Record(ctx, tx, audit.Entry{ActorID: counterID, Action: "counter.code_lock", TargetID: &counterID, IP: ip,
			After: map[string]any{"session": sessionID, "until": until.UTC()}})
	})
	if err != nil {
		return err
	}
	var p httpx.Problem
	if errors.As(refusal, &p) && p.Code == "CODE_LOCKED" {
		if lockouts, mErr := otel.Meter("soussabet/backend/internal/cashout").Int64Counter("cashout.code.lockouts",
			metric.WithUnit("{lockout}"), metric.WithDescription("Staff sessions locked out of code checks (each one pages)")); mErr == nil {
			lockouts.Add(ctx, 1)
		}
	}
	return refusal
}

// Check finds the waiting code typed at the counter (spec §5.7): staff see the amount, the player and the
// reference. Another counter's code reads as a wrong code; wrong codes count toward the session's lock.
func (c *Codes) Check(ctx context.Context, pool *pgxpool.Pool, counterID, sessionID int64, ip netip.Addr, plain string) (Code, error) {
	if err := c.unlocked(ctx, pool, sessionID); err != nil {
		return Code{}, err
	}
	k, err := New(pool).WaitingCode(ctx, WaitingCodeParams{CounterID: &counterID, CodeHmac: c.hmac(digits(plain), counterID)})
	if errors.Is(err, pgx.ErrNoRows) {
		return Code{}, c.failed(ctx, pool, counterID, sessionID, ip)
	} else if err != nil {
		return Code{}, err
	}
	if !c.Now().Before(k.ExpiresAt) {
		return Code{}, errCodeExpired
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		return audit.Record(ctx, tx, audit.Entry{ActorID: counterID, Action: "counter.code_check", TargetID: &k.PlayerID, IP: ip,
			After: map[string]any{"ref": k.Ref}})
	})
	return waitingView(k), err
}

// Pay pays out the waiting code ref at its counter: the code is typed again (a reference alone pays nothing),
// the hold goes to the counter's float (CC-) and today's drawer counts the cash paid. side counts a wrong code: a
// pool other than tx's, so the count commits although tx rolls back, without waiting on tx's pool.
func (c *Codes) Pay(ctx context.Context, tx pgx.Tx, side *pgxpool.Pool, counterID, sessionID int64, ip netip.Addr, ref, plain string) (ledger.Txn, Code, error) {
	if err := c.unlocked(ctx, tx, sessionID); err != nil {
		return ledger.Txn{}, Code{}, err
	}
	q := New(tx)
	k, err := lock(ctx, q, LockCodeParams{Ref: ref, CounterID: &counterID})
	if err != nil {
		return ledger.Txn{}, Code{}, err
	}
	if !c.Now().Before(k.ExpiresAt) {
		return ledger.Txn{}, Code{}, errCodeExpired
	}
	if !hmac.Equal(c.hmac(digits(plain), counterID), k.CodeHmac) {
		return ledger.Txn{}, Code{}, c.failed(ctx, side, counterID, sessionID, ip)
	}
	pw, err := ledger.PlayerWalletsOf(ctx, tx, k.PlayerID)
	if err != nil {
		return ledger.Txn{}, Code{}, err
	}
	float, err := q.CounterFloat(ctx, counterID)
	if err != nil {
		return ledger.Txn{}, Code{}, err
	}
	amount := money.Millimes(k.Amount)
	txn, err := ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindCodePayout, Prefix: ledger.PrefixCC, InitiatorID: counterID,
		Meta: map[string]any{"code": k.Ref}, Legs: []ledger.Leg{{WalletID: pw.Hold, Amount: -amount}, {WalletID: float, Amount: amount}}})
	if err != nil {
		return ledger.Txn{}, Code{}, err
	}
	if err = AddPaid(ctx, tx, counterID, txn.CreatedAt, amount); err != nil {
		return ledger.Txn{}, Code{}, err
	}
	if err = q.CloseCode(ctx, CloseCodeParams{ID: k.ID, Status: "paid", ClosedAt: &txn.CreatedAt, ClosedBy: &counterID, ClosedTxnID: &txn.ID}); err != nil {
		return ledger.Txn{}, Code{}, err
	}
	return txn, lockedView(k), audit.Record(ctx, tx, audit.Entry{ActorID: counterID, Action: "counter.code_pay", TargetID: &k.PlayerID, IP: ip,
		After: map[string]any{"ref": txn.Ref, "codeRef": k.Ref, "amountMillimes": amount}})
}
