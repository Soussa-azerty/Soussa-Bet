//go:build integration

package ledger_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/db/dbtest"
)

// chain inserts owner → super admin → admin → player with raw SQL (as the superuser) and returns the player's
// cash and debt wallet IDs. The account service (Task 3.2) does this for real; these tests check the schema alone.
func chain(t *testing.T, super *pgxpool.Pool) (cash, debt int64) {
	t.Helper()
	ctx := context.Background()
	var owner, sa, admin, player int64
	row := func(sql string, out *int64, args ...any) {
		t.Helper()
		if err := super.QueryRow(ctx, sql, args...).Scan(out); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	row(`INSERT INTO accounts (public_id, role, display_name) VALUES ('OWNER', 'owner', 'Owner') RETURNING id`, &owner)
	row(`INSERT INTO accounts (public_id, role, parent_id, ancestors, display_name)
		VALUES ('SA-01', 'super_admin', $1, ARRAY[$1]::bigint[], 'Tunis North') RETURNING id`, &sa, owner)
	row(`INSERT INTO accounts (public_id, role, parent_id, ancestors, display_name)
		VALUES ('0142', 'admin', $2, ARRAY[$1, $2]::bigint[], 'Ariana Soghra') RETURNING id`, &admin, owner, sa)
	row(`INSERT INTO accounts (public_id, role, parent_id, ancestors, display_name)
		VALUES ('P-104233', 'player', $3, ARRAY[$1, $2, $3]::bigint[], 'Yassine Mansouri') RETURNING id`, &player, owner, sa, admin)
	row(`INSERT INTO wallets (account_id, kind, floor) VALUES ($1, 'cash', 0) RETURNING id`, &cash, player)
	row(`INSERT INTO wallets (account_id, kind) VALUES ($1, 'debt') RETURNING id`, &debt, player)
	return cash, debt
}

func pgCode(err error) (code, constraint string) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code, pgErr.ConstraintName
	}
	return "", ""
}

func TestWalletFloorEnforced(t *testing.T) {
	super := dbtest.New(t)
	cash, _ := chain(t, super)
	_, err := dbtest.AsApp(t, super).Exec(context.Background(), `UPDATE wallets SET balance = -1 WHERE id = $1`, cash)
	if code, c := pgCode(err); code != "23514" || c != "wallets_floor" {
		t.Fatalf("cash wallet to -1: err = %v, want check violation wallets_floor", err)
	}
}

func TestDebtWalletCantBePositive(t *testing.T) {
	super := dbtest.New(t)
	_, debt := chain(t, super)
	app := dbtest.AsApp(t, super)
	if _, err := app.Exec(context.Background(), `UPDATE wallets SET balance = -5 WHERE id = $1`, debt); err != nil {
		t.Fatalf("debt wallet to -5: %v", err)
	}
	_, err := app.Exec(context.Background(), `UPDATE wallets SET balance = 1 WHERE id = $1`, debt)
	if code, c := pgCode(err); code != "23514" || c != "wallets_debt_not_positive" {
		t.Fatalf("debt wallet to +1: err = %v, want check violation wallets_debt_not_positive", err)
	}
}

// TestLedgerAppendOnly: the app role writes ledger rows (sequence, identity and partition included) but can never
// change or remove them.
func TestLedgerAppendOnly(t *testing.T) {
	super := dbtest.New(t)
	cash, _ := chain(t, super)
	app := dbtest.AsApp(t, super)
	ctx := context.Background()

	var txn int64
	err := app.QueryRow(ctx, `INSERT INTO ledger_txns (ref, kind, created_at)
		VALUES ('TX-' || nextval('ref_tx'), 'test', clock_timestamp()) RETURNING id`).Scan(&txn)
	if err != nil {
		t.Fatalf("insert ledger_txns as app: %v", err)
	}
	if _, err := app.Exec(ctx, `INSERT INTO ledger_entries (txn_id, wallet_id, amount, balance_after, created_at)
		VALUES ($1, $2, 5000, 5000, clock_timestamp())`, txn, cash); err != nil {
		t.Fatalf("insert ledger_entries as app: %v", err)
	}
	if _, err := app.Exec(ctx, `INSERT INTO ledger_txn_scopes (ancestor_account_id, created_at, txn_id)
		SELECT account_id, clock_timestamp(), $1 FROM wallets WHERE id = $2`, txn, cash); err != nil {
		t.Fatalf("insert ledger_txn_scopes as app: %v", err)
	}
	for _, sql := range []string{
		`UPDATE ledger_entries SET amount = 1`,
		`DELETE FROM ledger_entries`,
		`UPDATE ledger_txns SET kind = 'x'`,
		`DELETE FROM ledger_txns`,
		`UPDATE ledger_txn_scopes SET txn_id = 0`,
		`DELETE FROM ledger_txn_scopes`,
	} {
		_, err := app.Exec(ctx, sql)
		if code, _ := pgCode(err); code != "42501" {
			t.Errorf("%s as app: err = %v, want 42501 permission denied", sql, err)
		}
	}
}

// TestLedgerPartitionsAhead: migrating creates the monthly partitions from last month to 12 months ahead, so a
// posting never finds its month missing between deploys.
func TestLedgerPartitionsAhead(t *testing.T) {
	super := dbtest.New(t)
	now := time.Now().UTC()
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	for i := -1; i <= 12; i++ {
		m := first.AddDate(0, i, 0)
		name := fmt.Sprintf("ledger_entries_%04d_%02d", m.Year(), int(m.Month()))
		var parent string
		err := super.QueryRow(context.Background(), `SELECT inhparent::regclass::text FROM pg_inherits
			WHERE inhrelid = to_regclass($1)`, name).Scan(&parent)
		if err != nil || parent != "ledger_entries" {
			t.Errorf("partition %s: parent %q, err %v", name, parent, err)
		}
	}
}
