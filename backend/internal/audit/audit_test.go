//go:build integration

package audit_test

import (
	"context"
	"net/netip"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/audit"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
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

func rows(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_log`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestRecordInSameTx: the audit row lives and dies with the change it describes.
func TestRecordInSameTx(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	ctx := context.Background()
	o := owner(t, pool)
	entry := audit.Entry{ActorID: o, Action: "settings.update", TargetID: &o, After: map[string]any{"oneIp": false},
		IP: netip.MustParseAddr("196.203.1.14")}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := audit.Record(ctx, tx, entry); err != nil {
		t.Fatal(err)
	}
	_ = tx.Rollback(ctx)
	if n := rows(t, pool); n != 0 {
		t.Fatalf("%d audit rows after a rollback, want 0", n)
	}

	if err := db.WithTx(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error { return audit.Record(ctx, tx, entry) }); err != nil {
		t.Fatal(err)
	}
	var action, ip string
	if err := pool.QueryRow(ctx, `SELECT action, host(ip) FROM audit_log`).Scan(&action, &ip); err != nil ||
		action != "settings.update" || ip != "196.203.1.14" {
		t.Fatalf("stored %q from %q, %v", action, ip, err)
	}
}

// TestNoSecretsInAudit: passwords, codes, secrets and tokens never reach the audit log, at any depth.
func TestNoSecretsInAudit(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	ctx := context.Background()
	o := owner(t, pool)
	type reset struct {
		NewPassword string `json:"newPassword"`
		MustChange  bool   `json:"mustChange"`
		Name        string `json:"name"`
	}
	err := db.WithTx(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		return audit.Record(ctx, tx, audit.Entry{ActorID: o, Action: "password.reset", TargetID: &o,
			Before: map[string]any{"password": "old-Secret-1", "sms": map[string]any{"otpCode": "482913"}},
			After:  reset{NewPassword: "Kennel-2651-Ari", MustChange: true, Name: "Yassine Mansouri"}})
	})
	if err != nil {
		t.Fatal(err)
	}
	var before, after string
	if err := pool.QueryRow(ctx, `SELECT before::text, after::text FROM audit_log`).Scan(&before, &after); err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"old-Secret-1", "482913", "Kennel-2651-Ari"} {
		if strings.Contains(before+after, secret) {
			t.Errorf("audit row keeps %q: before %s after %s", secret, before, after)
		}
	}
	if !strings.Contains(after, `"mustChange": true`) || !strings.Contains(after, "Yassine Mansouri") {
		t.Errorf("the rest of the change is gone: %s", after)
	}
}
