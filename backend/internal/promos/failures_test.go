//go:build integration

package promos_test

import (
	"context"
	"net/http"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/promos"
	"soussabet/backend/internal/settings"
)

// TestEveryFailureIsReported: whichever query fails in a grant, a stake's count and conversion, a payback or reversal,
// an uncount or a code grant, the call says so and the books are as they were; the routes answer an error and record
// nothing.
func TestEveryFailureIsReported(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	w.exec(`INSERT INTO promotions (key, area, kind, code, rank) VALUES ('reload', 'casino', 'code', 'RELOAD50', 9)`)
	w.tx(func(ctx context.Context, tx pgx.Tx) error {
		// A match so large it overflows: the bonus is the maximum.
		w.setTerms(ctx, tx, map[string]settings.BonusTerms{"welcome": terms, "reload": {MatchBP: 1 << 62, MaxMillimes: 20_000, WageringX: 1}})
		return nil
	})
	reload := w.num(`SELECT id FROM promotions WHERE key = 'reload'`)
	w.fund(20_000)
	pool, fault := dbtest.Faulty(t, w.pool)
	books := func() string {
		var s string
		if err := w.super.QueryRow(ctx, `SELECT (SELECT string_agg(id || ':' || balance, ',' ORDER BY id) FROM wallets)
			|| '|' || (SELECT coalesce(string_agg(status, ',' ORDER BY id), '') FROM bonus_grants)
			|| '|' || (SELECT count(*) FROM bonus_wagering) || '|' || (SELECT count(*) FROM ledger_txns)
			|| '|' || (SELECT count(*) FROM promo_opt_ins)`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	run := func(name string, op func(context.Context, pgx.Tx) error) {
		t.Helper()
		for n := 1; ; n++ {
			before := books()
			fault.FailAt(n)
			err := db.WithTx(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error { return op(ctx, tx) })
			if !fault.Fired() {
				fault.FailAt(0)
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				return
			}
			fault.FailAt(0)
			if err == nil {
				t.Errorf("%s with query %d failing: no error", name, n)
			}
			if after := books(); after != before {
				t.Errorf("%s with query %d failing changed the books:\n%s\n%s", name, n, before, after)
			}
		}
	}
	pay := func(stake int64, paid, due money.Millimes) func(context.Context, pgx.Tx) error {
		return func(ctx context.Context, tx pgx.Tx) error {
			pw, err := ledger.PlayerWalletsOf(ctx, tx, w.player.ID)
			if err != nil {
				return err
			}
			legs, err := promos.PaybackLegs(ctx, tx, w.player.ID, pw, []int64{stake}, paid, due)
			if err != nil {
				return err
			}
			_, err = ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindWin, Prefix: ledger.PrefixBT,
				Legs: append(legs, ledger.Leg{WalletID: w.house, Amount: paid - due})})
			return err
		}
	}

	run("the welcome grant", func(ctx context.Context, tx pgx.Tx) error { return promos.Deposited(ctx, tx, w.player.ID, nil, 30_000) })
	s := w.stake(25_000) // 20.000 cash, 5.000 bonus
	run("a payback", pay(s, 0, 50_000))
	run("its reversal", pay(s, 50_000, 0))
	other := w.stake(1_000)
	run("an uncount", func(ctx context.Context, tx pgx.Tx) error { return promos.Uncount(ctx, tx, other) })
	w.owe(5_000)
	w.exec(`UPDATE bonus_grants SET wagering_required = 30000`)
	run("a stake meeting the wagering", func(ctx context.Context, tx pgx.Tx) error {
		pw, err := ledger.PlayerWalletsOf(ctx, tx, w.player.ID)
		if err != nil {
			return err
		}
		legs, err := ledger.StakeLegs(ctx, tx, pw, 5_000)
		if err != nil {
			return err
		}
		txn, err := ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindStake, Prefix: ledger.PrefixBT, Legs: append(legs, ledger.Leg{WalletID: w.house, Amount: 5_000})})
		if err != nil {
			return err
		}
		return promos.CountStake(ctx, tx, w.player.ID, txn.ID, 5_000)
	})
	w.want("converted: 19.000 of bonus, 5.000 to the debt", 14_000, 0, 0)
	w.exec(`WITH t AS (INSERT INTO ledger_txns (ref, kind, created_at) VALUES ('DP-1', 'deposit', now()) RETURNING id)
		INSERT INTO payments (ref, player_id, direction, method, provider, amount, status, settle_txn_id) SELECT 'DP-1', $1, 'deposit', 'card', 'fake', 30000, 'succeeded', id FROM t`, w.player.ID)
	run("a code grant", func(ctx context.Context, tx pgx.Tx) error {
		return promos.Deposited(ctx, tx, w.player.ID, &reload, 30_000)
	})
	w.want("the code's maximum", 14_000, 20_000, 0)

	// The routes: a failing query is an error, never a half-recorded opt-in.
	srv := w.serveOn(pool)
	b := w.as(srv, w.player)
	acca := strconv.FormatInt(w.num(`SELECT id FROM promotions WHERE key = 'acca'`), 10)
	fault.FailAt(1)
	if r := b.Do(http.MethodGet, "/api/promotions", nil, ""); r.Status != http.StatusInternalServerError {
		t.Errorf("the list with its query failing: %d, want 500", r.Status)
	}
	for n := 1; ; n++ {
		fault.FailAt(n)
		r := b.Do(http.MethodPost, "/api/promotions/"+acca+"/opt-in", nil, key())
		if !fault.Fired() {
			fault.FailAt(0)
			if r.Status != http.StatusOK {
				t.Fatalf("opt in: %d %s", r.Status, r.Raw)
			}
			break
		}
		if r.Status != http.StatusInternalServerError || w.num(`SELECT count(*) FROM promo_opt_ins`) != 0 {
			t.Errorf("opt in with query %d failing: %d, %d opt-ins", n, r.Status, w.num(`SELECT count(*) FROM promo_opt_ins`))
		}
	}
	if r := b.Do(http.MethodPost, "/api/promotions/x/opt-in", nil, key()); r.Status != http.StatusNotFound {
		t.Errorf("opt in to a non-number: %d, want 404", r.Status)
	}
}
