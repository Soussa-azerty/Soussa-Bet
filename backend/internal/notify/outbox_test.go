//go:build integration

package notify

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/settings"
)

var outbox = Outbox{Keys: crypto.DevKeyring(crypto.Argon2{MemoryKiB: 1024, Time: 1, Threads: 1})}

func otp(to string) SMS {
	return SMS{To: to, Template: "otp", Lang: "en", Data: map[string]string{"code": "482913", "minutes": "5"}}
}

func enqueue(pool *pgxpool.Pool, m SMS) error {
	return db.WithTx(context.Background(), pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		return outbox.Enqueue(context.Background(), tx, m)
	})
}

type failing struct{ calls int }

func (f *failing) Send(context.Context, string, string, string) (string, error) {
	f.calls++
	return "", errors.New("provider down")
}

func TestEnqueueRefusesForeignNumbers(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	for _, to := range []string{"+33612345678", "12345678"} {
		if err := enqueue(pool, otp(to)); !errors.Is(err, ErrNotTunisianMobile) {
			t.Errorf("SMS to %s: err = %v, want ErrNotTunisianMobile", to, err)
		}
	}
}

func TestDispatchSendsAndWipes(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	if err := enqueue(pool, otp("20 123 456")); err != nil {
		t.Fatal(err)
	}
	var stored []byte
	if err := pool.QueryRow(context.Background(), `SELECT body_enc FROM sms_messages`).Scan(&stored); err != nil || strings.Contains(string(stored), "482913") {
		t.Fatalf("the queued text isn't sealed: %q, %v", stored, err)
	}
	fake := &FakeSender{}
	if n, err := outbox.Dispatch(context.Background(), pool, fake); n != 1 || err != nil {
		t.Fatalf("Dispatch = %d, %v; want 1 sent", n, err)
	}
	sent := fake.Messages()
	if len(sent) != 1 || sent[0].To != "+21620123456" || !strings.Contains(sent[0].Text, "482913") {
		t.Fatalf("fake got %+v", sent)
	}
	var status, provider string
	var body []byte
	if err := pool.QueryRow(context.Background(), `SELECT status, provider_id, body_enc FROM sms_messages`).Scan(&status, &provider, &body); err != nil ||
		status != "sent" || provider == "" || body != nil {
		t.Fatalf("after sending: status %q provider %q body %v, %v; want sent, an ID and the text wiped", status, provider, body, err)
	}
	if n, _ := outbox.Dispatch(context.Background(), pool, fake); n != 0 || len(fake.Messages()) != 1 {
		t.Fatal("a sent SMS went out again")
	}
}

func TestDispatchRetriesThenDeadLetters(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	if err := enqueue(pool, otp("+21698334120")); err != nil {
		t.Fatal(err)
	}
	f := &failing{}
	clock := time.Now()
	for range 8 {
		if _, err := outbox.dispatch(context.Background(), pool, f, func() time.Time { return clock }); err != nil {
			t.Fatal(err)
		}
		clock = clock.Add(10 * time.Minute) // past the longest backoff
	}
	var status string
	var attempts int
	var body []byte
	if err := pool.QueryRow(context.Background(), `SELECT status, attempts, body_enc FROM sms_messages`).Scan(&status, &attempts, &body); err != nil ||
		status != "dead" || attempts != 8 || body != nil || f.calls != 8 {
		t.Fatalf("after 8 failures: %s, %d attempts, %d sends, body %v, %v; want dead, 8, 8, wiped", status, attempts, f.calls, body, err)
	}
	// Plan: 1 s → 5 min across the 8 attempts: ×3 each time, capped.
	for attempt, want := range map[int]time.Duration{1: time.Second, 2: 3 * time.Second, 6: 243 * time.Second, 7: 5 * time.Minute, 30: 5 * time.Minute} {
		if got := backoff(attempt); got != want {
			t.Errorf("backoff(%d) = %v, want %v", attempt, got, want)
		}
	}
}

func TestEnqueueRolledBackSendsNothing(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := outbox.Enqueue(ctx, tx, otp("20 123 456")); err != nil {
		t.Fatal(err)
	}
	_ = tx.Rollback(ctx)
	fake := &FakeSender{}
	if n, err := outbox.Dispatch(ctx, pool, fake); n != 0 || err != nil || len(fake.Messages()) != 0 {
		t.Fatalf("Dispatch after a rollback = %d, %v; want nothing sent", n, err)
	}
}

func TestDailyCapPerMobile(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	ctx := context.Background()
	err := db.WithTx(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		owner, err := accounts.Create(ctx, tx, accounts.CreateInput{Role: accounts.Owner, DisplayName: "Owner"})
		if err != nil {
			return err
		}
		s, two := settings.Defaults(), 2
		s.SMS.PerMobilePerDay = &two
		_, err = settings.Update(ctx, tx, owner.ID, netip.Addr{}, s)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		if err := enqueue(pool, otp("20 123 456")); err != nil {
			t.Fatalf("SMS %d: %v", i+1, err)
		}
	}
	if err := enqueue(pool, otp("+216 20123456")); !errors.Is(err, ErrSMSCap) {
		t.Fatalf("3rd SMS of the day: err = %v, want ErrSMSCap", err)
	}
	if err := enqueue(pool, otp("22 456 781")); err != nil {
		t.Fatalf("another mobile is capped too: %v", err)
	}
}

// TestDownAfterThreeFailures (plan Task 6.4, spec §11.6): the provider counts as down while a queued SMS has failed
// three times, and up again once the queue drains.
func TestDownAfterThreeFailures(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	ctx := context.Background()
	if err := enqueue(pool, otp("+21698334120")); err != nil {
		t.Fatal(err)
	}
	f, clock := &failing{}, time.Now()
	for attempt := 1; attempt <= 3; attempt++ {
		if down, err := Down(ctx, pool); err != nil || down {
			t.Fatalf("before failure %d: down = %v, %v; want up", attempt, down, err)
		}
		if _, err := outbox.dispatch(ctx, pool, f, func() time.Time { return clock }); err != nil {
			t.Fatal(err)
		}
		clock = clock.Add(10 * time.Minute)
	}
	if down, err := Down(ctx, pool); err != nil || !down {
		t.Fatalf("after 3 failures: down = %v, %v; want down", down, err)
	}
	if _, err := outbox.dispatch(ctx, pool, &FakeSender{}, func() time.Time { return clock }); err != nil {
		t.Fatal(err)
	}
	if down, err := Down(ctx, pool); err != nil || down {
		t.Fatalf("after the queue drained: down = %v, %v; want up", down, err)
	}
}

// TestDispatchDespiteClockSkew: a message is queued at the database's now(); a sender whose clock runs behind it (a
// Docker VM ahead of its host, an api and a worker on different machines) still sends it at once.
func TestDispatchDespiteClockSkew(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	if err := enqueue(pool, otp("20 123 456")); err != nil {
		t.Fatal(err)
	}
	behind := func() time.Time { return time.Now().Add(-2 * time.Second) }
	if n, err := outbox.dispatch(context.Background(), pool, &FakeSender{}, behind); n != 1 || err != nil {
		t.Fatalf("dispatch with a clock 2 s behind = %d, %v; want 1 sent", n, err)
	}
}
