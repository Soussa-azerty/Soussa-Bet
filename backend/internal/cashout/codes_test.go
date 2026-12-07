//go:build integration

package cashout_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/cashout"
	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/notify"
	"soussabet/backend/internal/otp"
	"soussabet/backend/internal/settings"
)

var staffIP = netip.MustParseAddr("196.203.1.14")

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time      { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *clock) add(d time.Duration) { c.mu.Lock(); defer c.mu.Unlock(); c.now = c.now.Add(d) }

// desk is the network with Yassine's mobile, 200 TND of his cash, and the codes service on a test clock.
type desk struct {
	net
	codes *cashout.Codes
	clock *clock
	phone *notify.FakeSender
}

func newDesk(t *testing.T) desk {
	t.Helper()
	n := newNet(t)
	keys := crypto.DevKeyring(crypto.Argon2{MemoryKiB: 1024, Time: 1, Threads: 1})
	n.tx(t, func(tx pgx.Tx) error {
		return (&auth.Service{Pool: n.pool, Keys: keys}).SetLogin(context.Background(), tx, n.player.ID, "+216 20 123 456", "password-123", false)
	})
	n.post(t, "win", ledger.PrefixBT, n.system(t, "house"), n.wallet(t, n.player.ID, "cash"), 200_000, nil)
	c := &clock{now: time.Now()}
	return desk{net: n, clock: c, phone: &notify.FakeSender{},
		codes: &cashout.Codes{Keys: keys, SMS: notify.Outbox{Keys: keys}, Now: c.Now}}
}

func (d desk) balance(t *testing.T, kind string) money.Millimes {
	t.Helper()
	var b int64
	if err := d.pool.QueryRow(context.Background(), `SELECT balance FROM wallets WHERE account_id = $1 AND kind = $2`, d.player.ID, kind).Scan(&b); err != nil {
		t.Fatal(err)
	}
	return money.Millimes(b)
}

func (d desk) request(t *testing.T, amount money.Millimes) (cashout.Code, string, error) {
	t.Helper()
	var code cashout.Code
	var plain string
	err := pgx.BeginFunc(context.Background(), d.pool, func(tx pgx.Tx) error {
		var err error
		code, plain, err = d.codes.Request(context.Background(), tx, d.player.ID, amount, "en")
		return err
	})
	return code, plain, err
}

func (d desk) mustRequest(t *testing.T, amount money.Millimes) (cashout.Code, string) {
	t.Helper()
	code, plain, err := d.request(t, amount)
	if err != nil {
		t.Fatalf("request %d: %v", amount, err)
	}
	return code, plain
}

func (d desk) check(t *testing.T, counterID, session int64, plain string) (cashout.Code, error) {
	t.Helper()
	return d.codes.Check(context.Background(), d.pool, counterID, session, staffIP, plain)
}

func (d desk) pay(t *testing.T, session int64, ref, plain string) (ledger.Txn, error) {
	t.Helper()
	var txn ledger.Txn
	err := pgx.BeginFunc(context.Background(), d.pool, func(tx pgx.Tx) error {
		var err error
		txn, _, err = d.codes.Pay(context.Background(), tx, d.pool, d.counter.ID, session, staffIP, ref, plain)
		return err
	})
	return txn, err
}

func (d desk) status(t *testing.T, ref string) string {
	t.Helper()
	var s string
	if err := d.pool.QueryRow(context.Background(), `SELECT status FROM cashout_codes WHERE ref = $1`, ref).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func (d desk) setCounters(t *testing.T, change func(*settings.Counters)) {
	t.Helper()
	d.tx(t, func(tx pgx.Tx) error {
		s, err := settings.Get(context.Background(), tx)
		if err != nil {
			return err
		}
		change(&s.Counters)
		_, err = settings.Update(context.Background(), tx, d.counter.ID, netip.Addr{}, s)
		return err
	})
}

// TestRequestHoldsAmount (plan Task 6.5, spec §5.7): asking for a code moves the amount from cash to hold as CC-,
// texts the code, and returns it once; only its HMAC is stored.
func TestRequestHoldsAmount(t *testing.T) {
	d := newDesk(t)
	code, plain := d.mustRequest(t, 100_000)
	if !regexp.MustCompile(`^CC-\d+$`).MatchString(code.Ref) || !regexp.MustCompile(`^\d{6}$`).MatchString(plain) || code.Amount != 100_000 ||
		code.CounterID != d.counter.PublicID || code.CounterName != "Ariana Soghra" {
		t.Fatalf("code = %+v, %q; want CC-…, 6 digits, 100000 at 0142", code, plain)
	}
	if d.balance(t, "cash") != 100_000 || d.balance(t, "hold") != 100_000 {
		t.Fatal("the amount isn't on hold")
	}
	if want := d.clock.Now().Add(24 * time.Hour); code.ExpiresAt.Sub(want).Abs() > time.Second {
		t.Fatalf("expires %s, want 24 h from now while the owner hasn't set [N] hours", code.ExpiresAt)
	}
	if n := countRows(t, d.net, `SELECT count(*) FROM ledger_txns WHERE ref = $1 AND kind = 'code_request'`, code.Ref); n != 1 {
		t.Fatal("no code_request transaction with the code's ref")
	}
	if n := countRows(t, d.net, `SELECT count(*) FROM cashout_codes WHERE ref = $1 AND code_hmac <> convert_to($2, 'UTF8')`, code.Ref, plain); n != 1 {
		t.Fatal("the code is stored in the clear")
	}
	if _, err := d.codes.SMS.Dispatch(context.Background(), d.pool, d.phone); err != nil {
		t.Fatal(err)
	}
	// In the player's own language (French, the default), not the requesting browser's (plan Task 7.3).
	if sent := d.phone.Messages(); len(sent) != 1 || !strings.Contains(sent[0].Text, plain) || !strings.Contains(sent[0].Text, money.Format(100_000, "fr")) {
		t.Fatalf("SMS = %+v, want the code and the amount", sent)
	}
	current, err := d.codes.Current(context.Background(), d.pool, d.player.ID)
	if err != nil || current.Ref != code.Ref || current.Amount != 100_000 {
		t.Fatalf("current = %+v, %v", current, err)
	}
}

// TestOneActiveCode (plan Task 6.5): one waiting code at a time; once it's cancelled a new one can be asked for.
func TestOneActiveCode(t *testing.T) {
	d := newDesk(t)
	code, _ := d.mustRequest(t, 50_000)
	_, _, err := d.request(t, 20_000)
	if r := refusal(t, err, "CONFLICT"); r["reason"] != "CODE_ACTIVE" {
		t.Fatalf("details = %v, want reason CODE_ACTIVE", r)
	}
	if err := d.cancel(t, code.Ref); err != nil {
		t.Fatal(err)
	}
	d.mustRequest(t, 20_000)
}

func (d desk) cancel(t *testing.T, ref string) error {
	t.Helper()
	return pgx.BeginFunc(context.Background(), d.pool, func(tx pgx.Tx) error {
		_, _, err := d.codes.Cancel(context.Background(), tx, d.player.ID, ref)
		return err
	})
}

// TestResendCooldown (plan Task 6.5): a resend waits 60 s after the last SMS, then texts a new code for the same
// reference and hold; the old code stops working.
func TestResendCooldown(t *testing.T) {
	d := newDesk(t)
	code, old := d.mustRequest(t, 50_000)
	resend := func() (string, error) {
		var plain string
		err := pgx.BeginFunc(context.Background(), d.pool, func(tx pgx.Tx) error {
			var err error
			_, plain, err = d.codes.Resend(context.Background(), tx, d.player.ID, code.Ref, "fr")
			return err
		})
		return plain, err
	}
	var wait otp.CooldownError
	if _, err := resend(); !errors.As(err, &wait) || wait.RetryAfter <= 0 || wait.RetryAfter > 60*time.Second {
		t.Fatalf("resend at once: %v, want a cooldown of up to 60 s", err)
	}
	d.clock.add(61 * time.Second)
	fresh, err := resend()
	if err != nil {
		t.Fatal(err)
	}
	if fresh != old {
		if _, err := d.check(t, d.counter.ID, 1, old); err == nil {
			t.Fatal("the old code still checks after a resend")
		}
	}
	if got, err := d.check(t, d.counter.ID, 1, fresh); err != nil || got.Ref != code.Ref {
		t.Fatalf("the new code: %+v, %v; want the same reference", got, err)
	}
	if d.balance(t, "hold") != 50_000 {
		t.Fatal("a resend changed the hold")
	}
}

// TestCancelReleasesHold (plan Task 6.5): cancelling gives the amount back to cash; a cancelled code can't be
// cancelled or paid again.
func TestCancelReleasesHold(t *testing.T) {
	d := newDesk(t)
	code, plain := d.mustRequest(t, 80_000)
	if err := d.cancel(t, code.Ref); err != nil {
		t.Fatal(err)
	}
	if d.balance(t, "cash") != 200_000 || d.balance(t, "hold") != 0 || d.status(t, code.Ref) != "cancelled" {
		t.Fatal("the hold didn't go back to cash")
	}
	if r := refusal(t, d.cancel(t, code.Ref), "CONFLICT"); r["reason"] != "CANCELLED" {
		t.Fatalf("cancel twice: %v", r)
	}
	if _, err := d.pay(t, 1, code.Ref, plain); err == nil {
		t.Fatal("a cancelled code was paid")
	}
	refusal(t, d.cancel(t, "CC-999999"), "NOT_FOUND")
}

// TestExpiryJobReleasesHold (plan Task 6.5): after the owner's [N] hours the expiry job gives the hold back.
func TestExpiryJobReleasesHold(t *testing.T) {
	d := newDesk(t)
	hours := 2
	d.setCounters(t, func(c *settings.Counters) { c.CodeValidHours = &hours })
	code, plain := d.mustRequest(t, 60_000)
	if n, err := cashout.Expire(context.Background(), d.pool, d.clock.Now().Add(time.Hour)); err != nil || n != 0 {
		t.Fatalf("after 1 h: %d expired, %v; want none", n, err)
	}
	if _, err := d.check(t, d.counter.ID, 1, plain); err != nil {
		t.Fatalf("still valid after 1 h: %v", err)
	}
	d.clock.add(2*time.Hour + time.Second)
	_, err := d.check(t, d.counter.ID, 2, plain) // expired, before the job has run
	refusal(t, err, "CODE_EXPIRED")
	if n, err := cashout.Expire(context.Background(), d.pool, d.clock.Now()); err != nil || n != 1 {
		t.Fatalf("after 2 h: %d expired, %v; want 1", n, err)
	}
	if d.balance(t, "cash") != 200_000 || d.balance(t, "hold") != 0 || d.status(t, code.Ref) != "expired" {
		t.Fatal("the expired code's hold didn't go back to cash")
	}
	if n := countRows(t, d.net, `SELECT count(*) FROM ledger_txns WHERE kind = 'code_release' AND meta->>'code' = $1 AND meta->>'reason' = 'expired'`, code.Ref); n != 1 {
		t.Fatal("no code_release for the expiry")
	}
}

// TestCheckOnlyAtOwnCounter (plan Task 6.5): a code is collected only at the player's own counter; anywhere else it
// reads as a wrong code and counts as a failure. The right counter sees amount, player and reference.
func TestCheckOnlyAtOwnCounter(t *testing.T) {
	d := newDesk(t)
	code, plain := d.mustRequest(t, 70_000)
	_, err := d.check(t, d.counter2.ID, 7, plain)
	if r := refusal(t, err, "CODE_INVALID"); r["attemptsLeft"] == nil {
		t.Fatalf("details = %v, want attemptsLeft", r)
	}
	got, err := d.check(t, d.counter.ID, 8, plain)
	if err != nil || got.Ref != code.Ref || got.Amount != 70_000 || got.PlayerID != d.player.PublicID || got.PlayerName != "Yassine Mansouri" {
		t.Fatalf("check at 0142: %+v, %v", got, err)
	}
	if n := countRows(t, d.net, `SELECT count(*) FROM audit_log WHERE action = 'counter.code_check' AND actor_id = $1 AND after->>'ref' = $2`, d.counter.ID, code.Ref); n != 1 {
		t.Fatal("the code check isn't audited")
	}
}

// TestCodeBruteForceLocks (plan Task 6.5, spec §5.7): 5 wrong codes in 10 minutes lock that staff session's code
// checks for 15 minutes — even the right code — audit it and count a lockout (which pages the owner).
func TestCodeBruteForceLocks(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	d := newDesk(t)
	code, plain := d.mustRequest(t, 70_000)
	wrong := "000000"
	if plain == wrong {
		wrong = "111111"
	}
	for left := 4; left >= 1; left-- {
		_, err := d.check(t, d.counter.ID, 42, wrong)
		if r := refusal(t, err, "CODE_INVALID"); r["attemptsLeft"] != jsonInt(left) {
			t.Fatalf("details = %v, want attemptsLeft %d", r, left)
		}
	}
	_, err := d.check(t, d.counter.ID, 42, wrong)
	until, _ := time.Parse(time.RFC3339, refusal(t, err, "CODE_LOCKED")["until"].(string))
	if want := d.clock.Now().Add(15 * time.Minute); until.Sub(want).Abs() > 2*time.Second {
		t.Fatalf("locked until %s, want 15 min from now", until)
	}
	_, err = d.check(t, d.counter.ID, 42, plain) // the right code while locked
	refusal(t, err, "CODE_LOCKED")
	_, err = d.pay(t, 42, code.Ref, plain)
	refusal(t, err, "CODE_LOCKED")
	if _, err := d.check(t, d.counter.ID, 43, plain); err != nil {
		t.Fatalf("another staff session isn't locked: %v", err)
	}
	if n := countRows(t, d.net, `SELECT count(*) FROM audit_log WHERE action = 'counter.code_lock' AND actor_id = $1`, d.counter.ID); n != 1 {
		t.Fatal("the lock isn't audited")
	}
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatal(err)
	}
	var lockouts int64
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if sum, ok := m.Data.(metricdata.Sum[int64]); ok && m.Name == "cashout.code.lockouts" {
				for _, dp := range sum.DataPoints {
					lockouts += dp.Value
				}
			}
		}
	}
	if lockouts != 1 {
		t.Fatalf("cashout.code.lockouts = %d, want 1", lockouts)
	}
}

// TestPayMovesHoldToFloat (plan Task 6.5): paying a code moves the hold to the counter's float as CC- and adds to
// today's drawer paid.
func TestPayMovesHoldToFloat(t *testing.T) {
	d := newDesk(t)
	d.tx(t, func(tx pgx.Tx) error {
		return cashout.AddTaken(context.Background(), tx, d.counter.ID, time.Now(), 150_000)
	})
	code, plain := d.mustRequest(t, 100_000)
	txn, err := d.pay(t, 9, code.Ref, plain)
	if err != nil || !regexp.MustCompile(`^CC-\d+$`).MatchString(txn.Ref) || txn.Ref == code.Ref {
		t.Fatalf("pay: %+v, %v; want a new CC- reference", txn, err)
	}
	var float int64
	if err = d.pool.QueryRow(context.Background(), `SELECT balance FROM wallets WHERE account_id = $1 AND kind = 'balance'`, d.counter.ID).Scan(&float); err != nil || float != 100_000 {
		t.Fatalf("float = %d, %v; want 100000", float, err)
	}
	if d.balance(t, "hold") != 0 || d.status(t, code.Ref) != "paid" {
		t.Fatal("the hold wasn't paid out")
	}
	dr, err := cashout.DrawerOn(context.Background(), d.pool, d.counter.ID, time.Now())
	if err != nil || dr.Paid != 100_000 {
		t.Fatalf("drawer = %+v, %v; want paid 100000", dr, err)
	}
	if n := countRows(t, d.net, `SELECT count(*) FROM audit_log WHERE action = 'counter.code_pay' AND after->>'ref' = $1`, txn.Ref); n != 1 {
		t.Fatal("the payout isn't audited")
	}
	if _, err = d.pay(t, 9, code.Ref, plain); refusal(t, err, "CONFLICT")["reason"] != "PAID" {
		t.Fatal("a paid code was paid again")
	}
	_, err = d.pay(t, 9, "CC-424242", plain)
	refusal(t, err, "NOT_FOUND")
}

// TestPayLimitedByDrawer (plan Task 6.5): the drawer must hold the code's amount; nothing moves otherwise.
func TestPayLimitedByDrawer(t *testing.T) {
	d := newDesk(t)
	d.tx(t, func(tx pgx.Tx) error {
		return cashout.AddTaken(context.Background(), tx, d.counter.ID, time.Now(), 50_000)
	})
	code, plain := d.mustRequest(t, 100_000)
	if _, err := d.pay(t, 9, code.Ref, plain); !errors.Is(err, cashout.ErrDrawerShort) {
		t.Fatalf("pay 100000 from 50000: %v, want ErrDrawerShort", err)
	}
	if d.balance(t, "hold") != 100_000 || d.status(t, code.Ref) != "waiting" {
		t.Fatal("a refused payout moved money")
	}
}

// TestCodeRequestUsesSharedLimits (plan Task 6.5): a code request goes through CheckWithdrawable (debt,
// verification, the daily limit with counter cash-outs).
func TestCodeRequestUsesSharedLimits(t *testing.T) {
	d := newDesk(t)
	limit := money.Millimes(100_000)
	d.setCounters(t, func(c *settings.Counters) { c.DailyCashOutLimit = &limit })
	d.post(t, "withdrawal", ledger.PrefixWD, d.wallet(t, d.player.ID, "cash"), d.wallet(t, d.counter.ID, "balance"), 60_000, map[string]any{"channel": "counter"})
	_, _, err := d.request(t, 50_000)
	if r := refusal(t, err, "LIMIT_REACHED"); r["limit"] != "DAILY_CASHOUT" {
		t.Fatalf("over the daily limit: %v", r)
	}
	d.mustRequest(t, 40_000)
	_, _, err = d.request(t, 0)
	refusal(t, err, "VALIDATION")
}

func countRows(t *testing.T, n net, sql string, args ...any) int {
	t.Helper()
	var c int
	if err := n.pool.QueryRow(context.Background(), sql, args...).Scan(&c); err != nil {
		t.Fatal(err)
	}
	return c
}

// jsonInt is n as refusal's details hold numbers.
func jsonInt(n int) json.Number { return json.Number(strconv.Itoa(n)) }
