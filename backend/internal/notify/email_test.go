//go:build integration

package notify

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
)

var emails = Emails{Keys: outbox.Keys, Site: "https://example.tn"}

type mailFake struct {
	sent []string // to|subject|body
	err  error
}

func (m *mailFake) SendEmail(_ context.Context, to, subject, text, _ string) (string, error) {
	if m.err != nil {
		return "", m.err
	}
	m.sent = append(m.sent, to+"|"+subject+"|"+text)
	return "re_" + strconv.Itoa(len(m.sent)), nil
}

// counters is each test database's admin (shop counter) the test players hang under.
var counters = map[*pgxpool.Pool]int64{}

// player makes a player under the database's owner → super admin → admin, with email (sealed as office.SealDetails does)
// unless it's empty.
func player(t *testing.T, pool *pgxpool.Pool, email string) int64 {
	t.Helper()
	ctx := context.Background()
	var id int64
	err := db.WithTx(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		parent, ok := counters[pool]
		roles := []accounts.Role{accounts.Player}
		if !ok { // the owner is unique: one owner → super admin → admin per database, every test player under it
			roles = []accounts.Role{accounts.Owner, accounts.SuperAdmin, accounts.Admin, accounts.Player}
		}
		for _, role := range roles {
			a, err := accounts.Create(ctx, tx, accounts.CreateInput{ParentID: parent, Role: role, DisplayName: string(role), CreatedBy: parent})
			if err != nil {
				return err
			}
			if role == accounts.Admin {
				counters[pool] = a.ID
			}
			parent = a.ID
		}
		id = parent
		mobile := "+2162" + strconv.FormatInt(1000000+id, 10)[1:]
		mobEnc, keyID, err := outbox.Keys.Seal([]byte(mobile), []byte("x"))
		if err != nil {
			return err
		}
		var emailEnc []byte
		if email != "" {
			if emailEnc, _, err = outbox.Keys.Seal([]byte(email), emailAAD(id)); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `INSERT INTO contacts (account_id, mobile_enc, mobile_bidx, email_enc, key_id) VALUES ($1, $2, $3, $4, $5)`,
			id, mobEnc, outbox.Keys.MobileIndex(mobile), emailEnc, keyID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func notify(t *testing.T, pool *pgxpool.Pool, playerID int64, topic, template, data string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `INSERT INTO notifications (player_id, topic, template, data) VALUES ($1, $2, $3, $4)`,
		playerID, topic, template, data); err != nil {
		t.Fatal(err)
	}
}

func statuses(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT n.template || ':' || e.status FROM notification_emails e
		JOIN notifications n ON n.id = e.notification_id ORDER BY e.notification_id`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(got, " ")
}

func TestPlanFollowsPreferences(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	ctx := context.Background()
	withEmail, noEmail := player(t, pool, "amira@example.com"), player(t, pool, "")
	if _, err := pool.Exec(ctx, `INSERT INTO notification_prefs (player_id, topic, channel, enabled) VALUES ($1, 'cashback', 'email', true)`, withEmail); err != nil {
		t.Fatal(err)
	}
	notify(t, pool, withEmail, "money", "jackpot_won", `{"tier":"gold","amountMillimes":5000}`) // money: on by default
	notify(t, pool, withEmail, "bets", "bet_won", `{}`)                                          // bets: off by default
	notify(t, pool, withEmail, "cashback", "cashback_paid", `{}`)                                // turned on by the player
	notify(t, pool, withEmail, "security", "verification_rejected", `{"reason":"blurry"}`)       // always
	notify(t, pool, noEmail, "security", "verification_rejected", `{"reason":"blurry"}`)         // no address
	n, err := emails.Plan(ctx, pool, time.Now())
	if err != nil || n != 5 {
		t.Fatalf("Plan = %d, %v; want 5 rows", n, err)
	}
	if got, want := statuses(t, pool), "jackpot_won:queued bet_won:skipped cashback_paid:queued verification_rejected:queued verification_rejected:skipped"; got != want {
		t.Fatalf("statuses = %q, want %q", got, want)
	}
	if n, err := emails.Plan(ctx, pool, time.Now()); n != 0 || err != nil {
		t.Fatalf("second Plan = %d, %v; want nothing new", n, err)
	}
}

func TestDispatchSendsInPlayersLanguage(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	ctx := context.Background()
	p := player(t, pool, "amira@example.com")
	if _, err := pool.Exec(ctx, `UPDATE players SET language = 'en' WHERE account_id = $1`, p); err != nil {
		t.Fatal(err)
	}
	notify(t, pool, p, "money", "jackpot_won", `{"tier":"gold","amountMillimes":1250500}`)
	if _, err := emails.Plan(ctx, pool, time.Now()); err != nil {
		t.Fatal(err)
	}
	fake := &mailFake{}
	if n, err := emails.Dispatch(ctx, pool, fake); n != 1 || err != nil {
		t.Fatalf("Dispatch = %d, %v; want 1", n, err)
	}
	if len(fake.sent) != 1 || !strings.HasPrefix(fake.sent[0], "amira@example.com|") || !strings.Contains(fake.sent[0], "1,250.500 TND") {
		t.Fatalf("sent %q", fake.sent)
	}
	if got := statuses(t, pool); got != "jackpot_won:sent" {
		t.Fatalf("status %q, want sent", got)
	}
	if n, _ := emails.Dispatch(ctx, pool, fake); n != 0 || len(fake.sent) != 1 {
		t.Fatal("sent twice")
	}
}

func TestDispatchRetriesThenGivesUp(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	ctx := context.Background()
	p := player(t, pool, "amira@example.com")
	notify(t, pool, p, "security", "verification_rejected", `{"reason":"blurry"}`)
	notify(t, pool, p, "money", "jackpot_won", `{"tier":"gold","amountMillimes":1}`)
	if _, err := emails.Plan(ctx, pool, time.Now()); err != nil {
		t.Fatal(err)
	}
	clock := time.Now()
	down := &mailFake{err: errors.New("resend 500")}
	for range maxAttempts {
		if _, err := emails.dispatch(ctx, pool, down, func() time.Time { return clock }); err != nil {
			t.Fatal(err)
		}
		clock = clock.Add(10 * time.Minute)
	}
	if got := statuses(t, pool); got != "verification_rejected:dead jackpot_won:dead" {
		t.Fatalf("after %d failures: %q, want dead", maxAttempts, got)
	}
	// A refusal (bad address, unverified domain) is permanent: no retries.
	notify(t, pool, p, "money", "jackpot_won", `{"tier":"gold","amountMillimes":1}`)
	if _, err := emails.Plan(ctx, pool, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := emails.Dispatch(ctx, pool, &mailFake{err: ErrPermanent}); err != nil {
		t.Fatal(err)
	}
	var attempts int
	if err := pool.QueryRow(ctx, `SELECT attempts FROM notification_emails WHERE status = 'dead' ORDER BY notification_id DESC LIMIT 1`).Scan(&attempts); err != nil || attempts != 1 {
		t.Fatalf("permanent failure: attempts %d, %v; want dead after 1", attempts, err)
	}
}
