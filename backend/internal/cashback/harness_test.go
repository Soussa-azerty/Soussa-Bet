//go:build integration

package cashback_test

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/settings"
	"soussabet/backend/internal/tunis"
)

// world: owner → SA-01 → counter 0142 → players, each with 1 000 TND of cash. pool is the app role; super moves
// ledger rows in time (the ledger is append-only for the app).
type world struct {
	t                   *testing.T
	pool, super         *pgxpool.Pool
	owner, counter      accounts.Account
	mint, house, promos int64
}

func newWorld(t *testing.T) *world {
	t.Helper()
	super := dbtest.New(t)
	w := &world{t: t, super: super, pool: dbtest.AsApp(t, super)}
	w.tx(func(tx pgx.Tx) error {
		ctx := context.Background()
		var err error
		w.owner, err = accounts.Create(ctx, tx, accounts.CreateInput{Role: accounts.Owner, DisplayName: "Owner"})
		if err != nil {
			return err
		}
		sa, err := accounts.Create(ctx, tx, accounts.CreateInput{ParentID: w.owner.ID, Role: accounts.SuperAdmin, DisplayName: "Tunis North", CreatedBy: w.owner.ID})
		if err != nil {
			return err
		}
		w.counter, err = accounts.Create(ctx, tx, accounts.CreateInput{ParentID: sa.ID, Role: accounts.Admin, DisplayName: "Ariana Soghra", CreatedBy: sa.ID})
		return err
	})
	w.mint, w.house, w.promos = w.system("mint"), w.system("house"), w.system("promotions")
	return w
}

func (w *world) tx(fn func(pgx.Tx) error) {
	w.t.Helper()
	if err := db.WithTx(context.Background(), w.pool, pgx.TxOptions{}, fn); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) system(kind string) int64 {
	w.t.Helper()
	var id int64
	if err := w.super.QueryRow(context.Background(), `SELECT id FROM wallets WHERE account_id IS NULL AND kind = $1`, kind).Scan(&id); err != nil {
		w.t.Fatal(err)
	}
	return id
}

// player opens a player at the counter with 1 000 TND of cash.
func (w *world) player(name string) (accounts.Account, ledger.PlayerWallets) {
	w.t.Helper()
	var p accounts.Account
	w.tx(func(tx pgx.Tx) error {
		var err error
		p, err = accounts.Create(context.Background(), tx, accounts.CreateInput{ParentID: w.counter.ID, Role: accounts.Player, DisplayName: name, CreatedBy: w.counter.ID})
		return err
	})
	pw, err := ledger.PlayerWalletsOf(context.Background(), w.pool, p.ID)
	if err != nil {
		w.t.Fatal(err)
	}
	w.post(ledger.KindTopUp, ledger.PrefixTP, nil, w.mint, pw.Cash, 1_000_000)
	return p, pw
}

// post writes one two-leg transaction as the app and returns its reference.
func (w *world) post(kind ledger.Kind, prefix string, meta map[string]any, from, to int64, amount money.Millimes) string {
	w.t.Helper()
	var ref string
	w.tx(func(tx pgx.Tx) error {
		txn, err := ledger.Post(context.Background(), tx, ledger.Posting{Kind: kind, Prefix: prefix, Meta: meta,
			Legs: []ledger.Leg{{WalletID: from, Amount: -amount}, {WalletID: to, Amount: amount}}})
		ref = txn.Ref
		return err
	})
	return ref
}

// moveTo puts a transaction at another instant.
func (w *world) moveTo(ref string, at time.Time) {
	w.t.Helper()
	for _, sql := range []string{
		`UPDATE ledger_entries SET created_at = $2 WHERE txn_id = (SELECT id FROM ledger_txns WHERE ref = $1)`,
		`UPDATE ledger_txn_scopes SET created_at = $2 WHERE txn_id = (SELECT id FROM ledger_txns WHERE ref = $1)`,
		`UPDATE ledger_txns SET created_at = $2 WHERE ref = $1`,
	} {
		if _, err := w.super.Exec(context.Background(), sql, ref, at); err != nil {
			w.t.Fatal(err)
		}
	}
}

// stake and win post a bet on product at the instant at.
func (w *world) stake(pw ledger.PlayerWallets, product string, amount money.Millimes, at time.Time) {
	w.moveTo(w.post(ledger.KindStake, ledger.PrefixBT, map[string]any{"product": product}, pw.Cash, w.house, amount), at)
}

func (w *world) win(pw ledger.PlayerWallets, product string, amount money.Millimes, at time.Time) {
	w.moveTo(w.post(ledger.KindWin, ledger.PrefixBT, map[string]any{"product": product}, w.house, pw.Cash, amount), at)
}

// setCashback is the owner saving the cashback settings (rate in basis points, payout time HH:MM in Tunis).
func (w *world) setCashback(rateBP int, at string, products ...string) {
	w.t.Helper()
	w.tx(func(tx pgx.Tx) error {
		s, err := settings.Get(context.Background(), tx)
		if err != nil {
			return err
		}
		s.Cashback = settings.Cashback{RateBP: &rateBP, PayoutAt: &at, Products: products}
		_, err = settings.Update(context.Background(), tx, w.owner.ID, netip.MustParseAddr("196.203.1.14"), s)
		return err
	})
}

// pastDay is a closed Tunis day two days back: its ledger partition exists (the current month and the one before).
func pastDay() tunis.Day {
	today, _ := tunis.Bounds(tunis.DayOf(time.Now()))
	return tunis.DayOf(today.Add(-36 * time.Hour))
}
