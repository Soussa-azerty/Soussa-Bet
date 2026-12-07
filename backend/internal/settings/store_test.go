//go:build integration

package settings_test

import (
	"context"
	"encoding/json"
	"net/netip"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/settings"
)

func owner(t *testing.T, pool *pgxpool.Pool) int64 {
	t.Helper()
	var id int64
	err := db.WithTx(context.Background(), pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		a, err := accounts.Create(context.Background(), tx, accounts.CreateInput{Role: accounts.Owner, DisplayName: "Owner"})
		id = a.ID
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func update(t *testing.T, pool *pgxpool.Pool, actor int64, s settings.Settings) {
	t.Helper()
	err := db.WithTx(context.Background(), pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		_, err := settings.Update(context.Background(), tx, actor, netip.MustParseAddr("196.203.1.14"), s)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestGetIsDefaultsOnAFreshDatabase(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	s, err := settings.Get(context.Background(), pool)
	if err != nil || !s.SignIn.OneDevice || s.SignIn.OneIP || s.Cashback.RateBP == nil || s.Cashback.PayoutAt != nil {
		t.Fatalf("Get = %+v, %v; want the defaults", s, err)
	}
}

// TestUpdateWritesHistoryAndAudit: a change is versioned, its previous value kept, the owner's action audited, and
// Get returns it; an unchanged section writes nothing.
func TestUpdateWritesHistoryAndAudit(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	ctx := context.Background()
	o := owner(t, pool)
	next := settings.Defaults()
	next.SignIn.OneIP = true
	rate := 500
	next.Cashback.RateBP = &rate
	update(t, pool, o, next)
	next.SignIn.SecondDevice = "refuse"
	update(t, pool, o, next)

	s, err := settings.Get(ctx, pool)
	if err != nil || !s.SignIn.OneIP || s.SignIn.SecondDevice != "refuse" || s.Cashback.RateBP == nil || *s.Cashback.RateBP != 500 {
		t.Fatalf("Get after updates = %+v, %v", s, err)
	}
	var signInVersion, history, audits int
	if err := pool.QueryRow(ctx, `SELECT version FROM settings WHERE key = 'signIn'`).Scan(&signInVersion); err != nil || signInVersion != 2 {
		t.Fatalf("signIn version = %d, %v; want 2", signInVersion, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM settings_history`).Scan(&history); err != nil || history != 3 {
		t.Fatalf("history rows = %d, %v; want 3 (signIn ×2, cashback ×1)", history, err)
	}
	var previous string
	if err := pool.QueryRow(ctx, `SELECT previous::text FROM settings_history WHERE key = 'signIn' AND version = 2`).Scan(&previous); err != nil ||
		!strings.Contains(previous, `"secondDevice": "kick"`) {
		t.Fatalf("previous signIn = %s, %v; want the kick setting", previous, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action = 'settings.update' AND actor_id = $1`, o).Scan(&audits); err != nil || audits != 3 {
		t.Fatalf("audit rows = %d, %v; want 3", audits, err)
	}
}

func TestReadyzFailsInProdWithPlaceholders(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	ctx := context.Background()
	check := settings.ReadyCheck(pool)
	if err := check(ctx); err == nil || !strings.Contains(err.Error(), "cashback.payoutAt") {
		t.Fatalf("fresh settings: %v, want an error naming cashback.payoutAt", err)
	}
	update(t, pool, owner(t, pool), complete())
	if err := check(ctx); err != nil {
		t.Fatalf("every setting decided: %v, want ready", err)
	}
}

// TestOldVerificationSectionIgnored (spec 2026-11-28 §1a, Review Focus 3): a verification deadline saved before it was
// dropped neither breaks loading the settings nor holds production back.
func TestOldVerificationSectionIgnored(t *testing.T) {
	super := dbtest.New(t)
	pool := dbtest.AsApp(t, super)
	o := owner(t, pool)
	if _, err := super.Exec(context.Background(), `INSERT INTO settings (key, value, version, updated_by)
		VALUES ('verification', '{"deadline": "2026-01-01T00:00:00Z"}', 1, $1)`, o); err != nil {
		t.Fatal(err)
	}
	s, err := settings.Get(context.Background(), pool)
	if err != nil {
		t.Fatalf("Get with an old verification row: %v", err)
	}
	if raw, _ := json.Marshal(s); strings.Contains(string(raw), `"verification"`) {
		t.Fatalf("settings still carry a verification section: %s", raw)
	}
	for _, p := range settings.Placeholders(settings.Defaults()) {
		if strings.HasPrefix(p, "verification.") {
			t.Fatalf("placeholders still list %s", p)
		}
	}
}
