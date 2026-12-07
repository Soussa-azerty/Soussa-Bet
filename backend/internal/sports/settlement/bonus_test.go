//go:build integration

package settlement_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
)

// bonusBet places a single on outcome at odds staking cash first, then bonus (the player has cash and an active grant
// of bonus), as package betting does (nothing counts toward the wagering until the bet settles).
func (w *world) bonusBet(p accounts.Account, cash, bonus, stake money.Millimes, outcome string, odds money.OddsCenti) string {
	w.t.Helper()
	ctx := context.Background()
	w.move(w.walletID(0, "mint"), w.walletID(p.ID, "cash"), cash)
	var ref string
	if err := db.WithTx(ctx, w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		grant, err := ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindBonusGrant, Prefix: ledger.PrefixBN,
			Legs: []ledger.Leg{{WalletID: w.walletID(0, "promotions"), Amount: -bonus}, {WalletID: w.walletID(p.ID, "bonus"), Amount: bonus}}})
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO bonus_grants (player_id, promotion_id, amount, wagering_required, txn_id)
			SELECT $1, id, $2, 1000000000, $3 FROM promotions WHERE key = 'welcome'`, p.ID, bonus, grant.ID); err != nil {
			return err
		}
		pw, err := ledger.PlayerWalletsOf(ctx, tx, p.ID)
		if err != nil {
			return err
		}
		legs, err := ledger.StakeLegs(ctx, tx, pw, stake)
		if err != nil {
			return err
		}
		txn, err := ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindStake, Prefix: ledger.PrefixBT, Meta: map[string]any{"product": "sports"},
			Legs: append(legs, ledger.Leg{WalletID: w.walletID(0, "house"), Amount: stake})})
		if err != nil {
			return err
		}
		ret, err := money.Return(stake, []money.OddsCenti{odds})
		if err != nil {
			return err
		}
		var id int64
		if err = tx.QueryRow(ctx, `INSERT INTO bets (ref, player_id, mode, stake, potential_return, stake_txn_id) VALUES ($1, $2, 'single', $3, $4, $5) RETURNING id`,
			txn.Ref, p.ID, stake, ret, txn.ID).Scan(&id); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO bet_legs (bet_id, outcome_id, odds_centi, price_version) VALUES ($1, $2, $3, 1)`, id, w.outcomes[outcome], odds); err != nil {
			return err
		}
		ref = txn.Ref
		return nil
	}); err != nil {
		w.t.Fatal(err)
	}
	return ref
}

func (w *world) wantSplit(step string, p accounts.Account, cash, bonus int64) {
	w.t.Helper()
	if c, b, d := w.balance(p.ID, "cash"), w.balance(p.ID, "bonus"), w.balance(p.ID, "debt"); c != cash || b != bonus || d != 0 {
		w.t.Fatalf("%s: cash %d, bonus %d, debt %d; want %d, %d, 0", step, c, b, d, cash, bonus)
	}
}

// TestBonusStakeSettlesSplit (the user's M12 rulings): a win on a stake of 10.000 cash and 10.000 bonus pays half to
// cash and half to bonus, and the settled bet counts toward the wagering; a correction to lost takes each part back from
// its wallet; a void gives the stake back to the wallets it came from and takes it off the wagering; a correction from
// void counts it again.
func TestBonusStakeSettlesSplit(t *testing.T) {
	w := newWorld(t)
	ref := w.bonusBet(w.yassine, 10_000, 30_000, 20_000, "m1/1", 300)
	w.wantSplit("placed", w.yassine, 0, 20_000)
	counted := func() int64 {
		return w.count(`SELECT count(*) FROM bonus_wagering bw JOIN bets b ON b.stake_txn_id = bw.stake_txn_id WHERE b.ref = $1`, ref)
	}
	w.apply(result("m1", 1, "1"))
	w.wantBet(ref, "won", 60_000)
	w.wantSplit("won 60.000", w.yassine, 30_000, 50_000)
	if counted() != 1 {
		t.Fatal("a settled bet doesn't count toward the wagering")
	}
	w.apply(result("m1", 2, "2"))
	w.wantBet(ref, "lost", 0)
	w.wantSplit("corrected to lost", w.yassine, 0, 20_000)
	w.apply(result("m1", 3, ""))
	w.wantBet(ref, "void", 20_000)
	w.wantSplit("voided", w.yassine, 10_000, 30_000)
	if counted() != 0 {
		t.Error("a void stake still counts toward the wagering")
	}
	w.apply(result("m1", 4, "2"))
	w.wantBet(ref, "lost", 0)
	if counted() != 1 {
		t.Error("a stake corrected from void doesn't count toward the wagering again")
	}
}

// TestSettledWinMeetsWagering: a bet whose settlement meets the requirement converts after its payout lands, so the
// win's bonus share is swept into cash with the rest of the bonus.
func TestSettledWinMeetsWagering(t *testing.T) {
	w := newWorld(t)
	ref := w.bonusBet(w.yassine, 10_000, 30_000, 20_000, "m1/1", 300)
	w.exec(`UPDATE bonus_grants SET wagering_required = 20000`)
	w.apply(result("m1", 1, "1"))
	w.wantBet(ref, "won", 60_000)
	w.wantSplit("won, wagering met", w.yassine, 30_000+50_000, 0)
	if n := w.count(`SELECT count(*) FROM bonus_grants WHERE status = 'converted'`); n != 1 {
		t.Errorf("converted grants = %d, want 1", n)
	}
}
