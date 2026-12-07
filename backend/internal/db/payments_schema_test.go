//go:build integration

package db_test

import (
	"bytes"
	"context"
	"testing"

	"soussabet/backend/internal/db/dbtest"
)

// TestPaymentsSchema (plan Task 9.2): a payment's reference, method and status fit its direction; a withdrawal
// points at its hold and a settled payment at its money; a provider's reference and a verified event's ID are each
// stored once, while unverified deliveries hold no event ID (a forged one can't take a real event's place) and keep at
// most 4 KiB. The app adds events but never changes them, and changes only a payment's progress, never its amount.
func TestPaymentsSchema(t *testing.T) {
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
	yassine := id(`INSERT INTO accounts (public_id, role, parent_id, ancestors, display_name) VALUES ('P-100001', 'player', $3, ARRAY[$1, $2, $3]::bigint[], 'Yassine Mansouri') RETURNING id`, owner, sa, counter)
	txn := func(ref, kind string) int64 {
		return id(`INSERT INTO ledger_txns (ref, kind, created_at) VALUES ($1, $2, now()) RETURNING id`, ref, kind)
	}
	hold, credit, paidOut := txn("WD-1", "withdrawal"), txn("DP-2", "deposit"), txn("WD-3", "withdrawal_paid")

	insert := `INSERT INTO payments (ref, player_id, direction, method, provider, provider_ref, amount, status, hold_txn_id, settle_txn_id)
		VALUES ($1, $2, $3, $4, 'fake', $5, $6, $7, $8, $9)`
	type row struct {
		ref, direction, method string
		providerRef            any
		amount                 int64
		status                 string
		hold, settle           any
	}
	add := func(r row) error {
		_, err := app.Exec(ctx, insert, r.ref, yassine, r.direction, r.method, r.providerRef, r.amount, r.status, r.hold, r.settle)
		return err
	}
	for _, ok := range []row{
		{"DP-2", "deposit", "eWallet", "fake-DP-2", 50_000, "succeeded", nil, credit},
		{"DP-4", "deposit", "voucher", nil, 10_000, "pending", nil, nil},
		{"WD-1", "withdrawal", "bank", nil, 40_000, "unsent", hold, nil},
	} {
		if err := add(ok); err != nil {
			t.Fatalf("%s as app: %v", ok.ref, err)
		}
	}
	for _, bad := range []struct {
		name string
		r    row
	}{
		{"a deposit under WD-", row{"WD-9", "deposit", "card", nil, 1_000, "pending", nil, nil}},
		{"a withdrawal under DP-", row{"DP-9", "withdrawal", "card", nil, 1_000, "unsent", hold, nil}},
		{"a withdrawal to an e-wallet", row{"WD-9", "withdrawal", "eWallet", nil, 1_000, "unsent", hold, nil}},
		{"an unknown method", row{"DP-9", "deposit", "cash", nil, 1_000, "pending", nil, nil}},
		{"a deposit in the owner's queue", row{"DP-9", "deposit", "card", nil, 1_000, "manual", nil, nil}},
		{"a withdrawal with no hold", row{"WD-9", "withdrawal", "card", nil, 1_000, "unsent", nil, nil}},
		{"a deposit with a hold", row{"DP-9", "deposit", "card", nil, 1_000, "pending", hold, nil}},
		{"a deposit credited with no credit", row{"DP-9", "deposit", "card", nil, 1_000, "succeeded", nil, nil}},
		{"a withdrawal paid out with no payout", row{"WD-9", "withdrawal", "card", nil, 1_000, "succeeded", hold, nil}},
		{"a pending payment already settled", row{"WD-9", "withdrawal", "card", nil, 1_000, "pending", hold, paidOut}},
		{"no amount", row{"DP-9", "deposit", "card", nil, 0, "pending", nil, nil}},
	} {
		if err := add(bad.r); !isCode(err, "23514") {
			t.Errorf("%s: err = %v, want a check violation", bad.name, err)
		}
	}
	if err := add(row{"DP-5", "deposit", "card", "fake-DP-2", 1_000, "pending", nil, nil}); !isCode(err, "23505") {
		t.Errorf("a provider reference twice: err = %v, want a unique violation", err)
	}
	if err := add(row{"WD-6", "withdrawal", "card", nil, 1_000, "unsent", hold, nil}); !isCode(err, "23505") {
		t.Errorf("a hold behind two withdrawals: err = %v, want a unique violation", err)
	}

	// The app moves a payment along, never its amount, owner or reference, and never deletes one.
	if _, err := app.Exec(ctx, `UPDATE payments SET status = 'pending', provider_ref = 'fake-WD-1', updated_at = now() WHERE ref = 'WD-1'`); err != nil {
		t.Fatalf("move a withdrawal along as app: %v", err)
	}
	for _, sql := range []string{
		`UPDATE payments SET amount = 1 WHERE ref = 'WD-1'`,
		`UPDATE payments SET player_id = player_id WHERE ref = 'WD-1'`,
		`UPDATE payments SET ref = 'WD-99' WHERE ref = 'WD-1'`,
		`DELETE FROM payments WHERE ref = 'DP-4'`,
	} {
		if _, err := app.Exec(ctx, sql); !isCode(err, "42501") {
			t.Errorf("%s: err = %v, want permission denied", sql, err)
		}
	}

	event := `INSERT INTO payment_events (provider, event_id, verified, payload, payment_id, outcome) VALUES ('fake', $1, $2, $3, $4, $5)`
	payment := id(`SELECT id FROM payments WHERE ref = 'DP-2'`)
	if _, err := app.Exec(ctx, event, "evt-1", true, []byte(`{"id":"evt-1"}`), payment, "applied"); err != nil {
		t.Fatalf("a verified event as app: %v", err)
	}
	if _, err := app.Exec(ctx, event, "evt-1", true, []byte(`{"id":"evt-1"}`), payment, "ignored"); !isCode(err, "23505") {
		t.Errorf("the same event twice: err = %v, want a unique violation", err)
	}
	for range 2 { // unverified deliveries, even claiming evt-1, take no event ID
		if _, err := app.Exec(ctx, event, nil, false, []byte(`{"id":"evt-1"}`), nil, "rejected"); err != nil {
			t.Fatalf("an unverified delivery as app: %v", err)
		}
	}
	for _, bad := range []struct {
		name     string
		eventID  any
		verified bool
		payload  []byte
		outcome  string
	}{
		{"an unverified delivery holding an event ID", "evt-2", false, []byte("x"), "rejected"},
		{"a verified event with no ID", nil, true, []byte("x"), "applied"},
		{"an unverified delivery applied", nil, false, []byte("x"), "applied"},
		{"a verified event rejected", "evt-3", true, []byte("x"), "rejected"},
		{"an unverified delivery over 4 KiB", nil, false, bytes.Repeat([]byte("x"), 4097), "rejected"},
		{"an unknown outcome", "evt-4", true, []byte("x"), "maybe"},
	} {
		if _, err := app.Exec(ctx, event, bad.eventID, bad.verified, bad.payload, nil, bad.outcome); !isCode(err, "23514") {
			t.Errorf("%s: err = %v, want a check violation", bad.name, err)
		}
	}
	for _, sql := range []string{`UPDATE payment_events SET outcome = 'ignored'`, `DELETE FROM payment_events`} {
		if _, err := app.Exec(ctx, sql); !isCode(err, "42501") {
			t.Errorf("%s: err = %v, want permission denied", sql, err)
		}
	}
}
