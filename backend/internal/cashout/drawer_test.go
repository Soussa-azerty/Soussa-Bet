//go:build integration

package cashout_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/cashout"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
)

// net is a fresh database (as the app role) with owner → SA-01 → counter 0142 → player.
type net struct {
	pool            *pgxpool.Pool
	super           *pgxpool.Pool
	counter, player accounts.Account
	counter2        accounts.Account // another counter under SA-01
}

func newNet(t *testing.T) net {
	t.Helper()
	super := dbtest.New(t)
	n := net{pool: dbtest.AsApp(t, super), super: super}
	ctx := context.Background()
	err := db.WithTx(ctx, n.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		mk := func(parent accounts.Account, role accounts.Role, name string) (accounts.Account, error) {
			return accounts.Create(ctx, tx, accounts.CreateInput{ParentID: parent.ID, Role: role, DisplayName: name, CreatedBy: parent.ID})
		}
		owner, err := mk(accounts.Account{}, accounts.Owner, "Owner")
		if err != nil {
			return err
		}
		sa, err := mk(owner, accounts.SuperAdmin, "Tunis North")
		if err != nil {
			return err
		}
		if n.counter, err = mk(sa, accounts.Admin, "Ariana Soghra"); err != nil {
			return err
		}
		if n.counter2, err = mk(sa, accounts.Admin, "La Marsa"); err != nil {
			return err
		}
		n.player, err = mk(n.counter, accounts.Player, "Yassine Mansouri")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func (n net) tx(t *testing.T, fn func(pgx.Tx) error) {
	t.Helper()
	if err := db.WithTx(context.Background(), n.pool, pgx.TxOptions{}, fn); err != nil {
		t.Fatal(err)
	}
}

// TestDrawerDayIsTunisDay (plan Task 6.3, Review Focus #3): cash taken at 23:30 UTC counts in the next Tunis day's
// drawer (Tunis is UTC+1), not the UTC day's.
func TestDrawerDayIsTunisDay(t *testing.T) {
	n := newNet(t)
	ctx := context.Background()
	late := time.Date(2026, time.October, 17, 23, 30, 0, 0, time.UTC) // 00:30 on 18 October in Tunis
	n.tx(t, func(tx pgx.Tx) error { return cashout.AddTaken(ctx, tx, n.counter.ID, late, 160_000) })
	for at, want := range map[time.Time]int64{
		time.Date(2026, time.October, 18, 10, 0, 0, 0, time.UTC): 160_000, // the Tunis day it was taken
		time.Date(2026, time.October, 17, 12, 0, 0, 0, time.UTC): 0,       // the UTC date it was taken
	} {
		d, err := cashout.DrawerOn(ctx, n.pool, n.counter.ID, at)
		if err != nil || int64(d.Taken) != want {
			t.Fatalf("drawer on %s = %+v, %v; want taken %d", at, d, err, want)
		}
	}
	var date string
	if err := n.pool.QueryRow(ctx, `SELECT business_date::text FROM drawer_days WHERE counter_id = $1`, n.counter.ID).Scan(&date); err != nil || date != "2026-10-18" {
		t.Fatalf("business_date = %q, %v; want 2026-10-18", date, err)
	}
}
