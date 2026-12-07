//go:build integration

package db_test

import (
	"context"
	"testing"

	"soussabet/backend/internal/db/dbtest"
)

// TestOneWaitingCodePerPlayer (plan Task 6.1): a player has one waiting cash-out code at a time, a counter's
// waiting codes don't repeat, and once a code is closed a new one can be asked for. The app never deletes codes.
func TestOneWaitingCodePerPlayer(t *testing.T) {
	super := dbtest.New(t)
	app := dbtest.AsApp(t, super)
	ctx := context.Background()
	id := func(sql string, args ...any) int64 {
		t.Helper()
		var v int64
		if err := super.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	owner := id(`INSERT INTO accounts (public_id, role, display_name) VALUES ('OWNER', 'owner', 'Owner') RETURNING id`)
	sa := id(`INSERT INTO accounts (public_id, role, parent_id, ancestors, display_name) VALUES ('SA-01', 'super_admin', $1, ARRAY[$1]::bigint[], 'Tunis North') RETURNING id`, owner)
	counter := id(`INSERT INTO accounts (public_id, role, parent_id, ancestors, display_name) VALUES ('0142', 'admin', $2, ARRAY[$1, $2]::bigint[], 'Ariana Soghra') RETURNING id`, owner, sa)
	player := func(publicID string) int64 {
		return id(`INSERT INTO accounts (public_id, role, parent_id, ancestors, display_name) VALUES ($4, 'player', $3, ARRAY[$1, $2, $3]::bigint[], 'Yassine Mansouri') RETURNING id`, owner, sa, counter, publicID)
	}
	yassine, nour := player("P-100001"), player("P-100002")
	hold := id(`INSERT INTO ledger_txns (ref, kind, created_at) VALUES ('CC-' || nextval('ref_cc'), 'code_request', now()) RETURNING id`)

	code := `INSERT INTO cashout_codes (ref, player_id, counter_id, code_hmac, amount, expires_at, hold_txn_id)
		VALUES ('CC-' || nextval('ref_cc'), $1, $2, $3, 200000, now() + interval '24 hours', $4)`
	if _, err := app.Exec(ctx, code, yassine, counter, []byte("hmac-1"), hold); err != nil {
		t.Fatalf("first waiting code: %v", err)
	}
	if _, err := app.Exec(ctx, code, yassine, counter, []byte("hmac-2"), hold); !isCode(err, "23505") {
		t.Fatalf("a second waiting code for the same player: err = %v, want a unique violation", err)
	}
	if _, err := app.Exec(ctx, code, nour, counter, []byte("hmac-1"), hold); !isCode(err, "23505") {
		t.Fatalf("the same code waiting twice at one counter: err = %v, want a unique violation", err)
	}
	if _, err := app.Exec(ctx, `UPDATE cashout_codes SET status = 'paid' WHERE player_id = $1`, yassine); !isCode(err, "23514") {
		t.Fatalf("paid without closed_at: err = %v, want a check violation", err)
	}
	if _, err := app.Exec(ctx, `UPDATE cashout_codes SET status = 'cancelled', closed_at = now(), closed_by = $1 WHERE player_id = $1`, yassine); err != nil {
		t.Fatalf("cancelling: %v", err)
	}
	if _, err := app.Exec(ctx, code, yassine, counter, []byte("hmac-1"), hold); err != nil {
		t.Fatalf("a new code after the cancel (same HMAC is free again): %v", err)
	}
	if _, err := app.Exec(ctx, `DELETE FROM cashout_codes`); !isCode(err, "42501") {
		t.Fatalf("delete as app: err = %v, want 42501", err)
	}

	if _, err := app.Exec(ctx, `INSERT INTO drawer_days (counter_id, business_date, taken) VALUES ($1, '2026-10-18', 160000)
		ON CONFLICT (counter_id, business_date) DO UPDATE SET taken = drawer_days.taken + EXCLUDED.taken`, counter); err != nil {
		t.Fatalf("drawer upsert as app: %v", err)
	}
	if _, err := app.Exec(ctx, `UPDATE drawer_days SET paid = -1 WHERE counter_id = $1`, counter); !isCode(err, "23514") {
		t.Fatalf("negative paid: err = %v, want a check violation", err)
	}

	device := id(`INSERT INTO devices (account_id, token_hash, kind, label) VALUES ($1, 'd', 'desktop', 'Windows · Chrome') RETURNING id`, counter)
	session := id(`INSERT INTO sessions (account_id, device_id, token_hash, ip, remember, expires_at) VALUES ($1, $2, 's', '196.203.1.14', false, now() + interval '1 hour') RETURNING id`, counter, device)
	if _, err := app.Exec(ctx, `WITH c AS (INSERT INTO otp_challenges (purpose, subject_id, code_hmac, expires_at)
			VALUES ('counter_cashout', $1, 'h', now() + interval '5 minutes') RETURNING id)
		INSERT INTO counter_cashout_challenges (challenge_id, counter_id, player_id, amount, session_id)
		SELECT id, $2, $1, 96000, $3 FROM c`, yassine, counter, session); err != nil {
		t.Fatalf("counter cash-out challenge as app: %v", err)
	}
}
