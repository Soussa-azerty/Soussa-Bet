//go:build integration

package wallet_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/casino/casinotest"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
)

// grantBonus gives p amount of bonus under an active grant of the sports welcome offer, to be staked wagering.
func grantBonus(w *casinotest.World, p accounts.Account, amount, wagering money.Millimes) {
	w.T.Helper()
	if err := db.WithTx(context.Background(), w.Pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		ctx := context.Background()
		txn, err := ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindBonusGrant, Prefix: ledger.PrefixBN,
			Legs: []ledger.Leg{{WalletID: walletID(w, 0, "promotions"), Amount: -amount}, {WalletID: walletID(w, p.ID, "bonus"), Amount: amount}}})
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO bonus_grants (player_id, promotion_id, amount, wagering_required, txn_id)
			SELECT $1, id, $2, $3, $4 FROM promotions WHERE key = 'welcome'`, p.ID, amount, wagering, txn.ID)
		return err
	}); err != nil {
		w.T.Fatal(err)
	}
}

// TestBonusStakeComesBackSplit (the user's M12 ruling): a casino stake counts toward the player's bonus wagering once;
// a win is split by what the round's stakes took from cash and from bonus (cash part debt first); a rollback gives
// each part back the same way and takes the stake off the wagering.
func TestBonusStakeComesBackSplit(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 10_000)
	grantBonus(w, w.Yassine, 30_000, 1_000_000)
	s := sit(w, w.Yassine, "bulldog-bonanza")
	wantBalance(t, "a stake of 10.000 from cash", s.debit("d-1", "r-1", 10_000), 30_000)
	s.debit("d-1b", "r-1", 10_000) // the round's second stake: from bonus
	wantBalance(t, "a win of 50.000 on 10.000 cash and 10.000 bonus", s.credit("c-1", "r-1", 50_000), 70_000)
	if c, b := balance(w, w.Yassine.ID, "cash"), balance(w, w.Yassine.ID, "bonus"); c != 25_000 || b != 45_000 {
		t.Fatalf("after the win: cash %d, bonus %d; want 25000, 45000 (split half and half)", c, b)
	}
	counted := `SELECT count(*) FROM bonus_wagering bw JOIN casino_wallet_txns c ON c.ledger_txn_id = bw.stake_txn_id WHERE c.provider_txn_id = $1`
	if w.Count(counted, "d-1") != 1 || w.Count(counted, "d-1b") != 1 {
		t.Fatal("the round's stakes don't count toward the wagering")
	}

	s.debit("d-2", "r-2", 30_000) // cash 25.000, bonus 5.000
	post(w, walletID(w, w.Yassine.ID, "debt"), walletID(w, 0, "house"), 4_000)
	wantBalance(t, "the rollback, owing 4.000", s.rollback("rb-2", "d-2"), 66_000)
	if c, b, d := balance(w, w.Yassine.ID, "cash"), balance(w, w.Yassine.ID, "bonus"), balance(w, w.Yassine.ID, "debt"); c != 21_000 || b != 45_000 || d != 0 {
		t.Errorf("after the rollback: cash %d, bonus %d, debt %d; want 21000, 45000, 0 (debt repaid from the cash part)", c, b, d)
	}
	if w.Count(counted, "d-2") != 0 {
		t.Error("a stake given back still counts toward the wagering")
	}
}
