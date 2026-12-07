//go:build integration

package ledger_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/tunis"
)

// TestFailuresAreReported: a lost database, a missing wallet or meta that can't be stored are errors, never a
// silent success or a "clean" report.
func TestFailuresAreReported(t *testing.T) {
	super := dbtest.New(t)
	pool := dbtest.AsApp(t, super)
	n := newNet(t, pool)
	ctx := context.Background()
	mint, house := wallet(t, pool, 0, "mint"), wallet(t, pool, 0, "house")

	p := move(mint, house, 1000)
	p.Meta = map[string]any{"bad": func() {}}
	if _, err := post(pool, p); err == nil {
		t.Error("meta that can't be JSON was accepted")
	}

	bogus := ledger.PlayerWallets{Cash: 999998, Debt: 999999}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ledger.CreditPlayerLegs(ctx, tx, bogus, 1000); !errors.Is(err, ledger.ErrWalletNotFound) {
		t.Errorf("credit to missing wallets: %v, want ErrWalletNotFound", err)
	}
	_ = tx.Rollback(ctx)

	// A closed transaction stands in for a database that went away mid-request.
	pw, err := ledger.PlayerWalletsOf(ctx, pool, n.player.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.Post(ctx, tx, move(mint, house, 1000)); err == nil {
		t.Error("Post on a closed transaction succeeded")
	}
	if _, err := ledger.PlayerWalletsOf(ctx, tx, n.player.ID); err == nil {
		t.Error("PlayerWalletsOf on a closed transaction succeeded")
	}
	if _, err := ledger.CreditPlayerLegs(ctx, tx, pw, 1000); err == nil {
		t.Error("CreditPlayerLegs on a closed transaction succeeded")
	}
	if _, err := ledger.DebitWithDebtLegs(ctx, tx, pw, 1000); err == nil {
		t.Error("DebitWithDebtLegs on a closed transaction succeeded")
	}

	closed := dbtest.AsApp(t, super)
	closed.Close()
	if rep, err := ledger.Reconcile(ctx, closed, tunis.DayOf(time.Now())); err == nil || rep.Clean {
		t.Errorf("Reconcile without a database = %+v, %v; want an error, not clean", rep, err)
	}
}
