//go:build integration

package db_test

import (
	"context"
	"testing"

	"soussabet/backend/internal/db/dbtest"
)

// TestIdentitySchemaGrants (plan Task 4.1): the app writes the audit log and sign-in events but can never change
// or remove them; sessions, its working table, it can revoke.
func TestIdentitySchemaGrants(t *testing.T) {
	super := dbtest.New(t)
	app := dbtest.AsApp(t, super)
	ctx := context.Background()
	var owner int64
	if err := super.QueryRow(ctx, `INSERT INTO accounts (public_id, role, display_name) VALUES ('OWNER', 'owner', 'Owner')
		RETURNING id`).Scan(&owner); err != nil {
		t.Fatal(err)
	}

	for _, sql := range []string{
		`INSERT INTO audit_log (actor_id, action, target_id, ip) VALUES ($1, 'settings.update', $1, '196.203.1.14')`,
		`INSERT INTO sign_in_events (ref, account_id, ip, result) VALUES ('SI-' || nextval('ref_si'), $1, '196.203.1.14', 'ok')`,
		`INSERT INTO devices (account_id, token_hash, kind, label) VALUES ($1, '\x01', 'desktop', 'Windows · Chrome')`,
		`INSERT INTO sessions (account_id, device_id, token_hash, ip, remember, expires_at)
			SELECT $1, id, '\x02', '196.203.1.14', false, now() + interval '12 hours' FROM devices WHERE account_id = $1`,
		`UPDATE sessions SET revoked_at = now(), revoke_reason = 'IP_CHANGED' WHERE account_id = $1`,
	} {
		if _, err := app.Exec(ctx, sql, owner); err != nil {
			t.Fatalf("as app: %s: %v", sql, err)
		}
	}
	for _, sql := range []string{
		`UPDATE audit_log SET action = 'x'`, `DELETE FROM audit_log`,
		`UPDATE sign_in_events SET result = 'x'`, `DELETE FROM sign_in_events`,
	} {
		if _, err := app.Exec(ctx, sql); !isCode(err, "42501") {
			t.Errorf("%s as app: err = %v, want 42501 permission denied", sql, err)
		}
	}
	if _, err := app.Exec(ctx, `UPDATE sessions SET stage = 'half-signed-in'`); !isCode(err, "23514") {
		t.Errorf("unknown session stage: err = %v, want a check violation", err)
	}
}
