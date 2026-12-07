//go:build integration

package ledger_test

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"pgregory.net/rapid"

	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
)

// TestRandomPostingsKeepInvariants: whatever valid postings are tried, in whatever order, the books stay
// balanced — all balances sum to 0, each wallet's balance is the sum of its entries, every transaction sums to 0
// and no floor is broken. Refused postings (insufficient funds, a debt above 0) leave no trace.
func TestRandomPostingsKeepInvariants(t *testing.T) {
	super := dbtest.New(t)
	pool := dbtest.AsApp(t, super)
	n := newNet(t, pool)
	var wallets []int64
	for _, kind := range []string{"mint", "house", "promotions"} {
		wallets = append(wallets, wallet(t, pool, 0, kind))
	}
	wallets = append(wallets, wallet(t, pool, n.owner.ID, "reserve"), wallet(t, pool, n.sa1.ID, "balance"),
		wallet(t, pool, n.admin.ID, "balance"))
	for _, kind := range []string{"cash", "bonus", "hold", "debt"} {
		wallets = append(wallets, wallet(t, pool, n.player.ID, kind))
	}

	rapid.Check(t, func(rt *rapid.T) {
		legs := rapid.IntRange(2, 4).Draw(rt, "legs")
		p := ledger.Posting{Kind: ledger.KindTransfer, Prefix: ledger.PrefixTX}
		var sum money.Millimes
		for range legs - 1 {
			amount := money.Millimes(rapid.Int64Range(-50_000, 50_000).Filter(func(v int64) bool { return v != 0 }).Draw(rt, "amount"))
			p.Legs = append(p.Legs, ledger.Leg{WalletID: rapid.SampledFrom(wallets).Draw(rt, "wallet"), Amount: amount})
			sum += amount
		}
		if sum == 0 {
			rt.Skip("the balancing leg would be 0")
		}
		p.Legs = append(p.Legs, ledger.Leg{WalletID: rapid.SampledFrom(wallets).Draw(rt, "wallet"), Amount: -sum})

		_, err := post(pool, p)
		var insufficient ledger.InsufficientFundsError
		var pgErr *pgconn.PgError
		refused := errors.As(err, &insufficient) || errors.As(err, &pgErr) && pgErr.ConstraintName == "wallets_debt_not_positive"
		if err != nil && !refused {
			rt.Fatalf("post %+v: %v", p, err)
		}

		for _, check := range []struct{ name, sql string }{
			{"balances sum to 0", `SELECT coalesce(sum(balance), 0) FROM wallets`},
			{"wallets off their entries", `SELECT count(*) FROM wallets w WHERE balance <>
				coalesce((SELECT sum(amount) FROM ledger_entries e WHERE e.wallet_id = w.id), 0)`},
			{"unbalanced transactions", `SELECT count(*) FROM (SELECT txn_id FROM ledger_entries GROUP BY txn_id
				HAVING sum(amount) <> 0) x`},
			{"floors broken", `SELECT count(*) FROM wallets WHERE floor IS NOT NULL AND balance < floor`},
		} {
			if got := count(t, super, check.sql); got != 0 {
				rt.Fatalf("%s: %d after %+v", check.name, got, p)
			}
		}
	})
}
