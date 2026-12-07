//go:build integration

package ledger_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
)

// playerMove posts a credit or a debt-aware debit's player legs plus the house's balancing leg, as a win or a
// resettlement would.
func playerMove(t *testing.T, pool *pgxpool.Pool, playerID int64, amount money.Millimes, credit bool) []ledger.Leg {
	t.Helper()
	legs, err := tryPlayerMove(pool, playerID, amount, credit)
	if err != nil {
		t.Fatalf("player move %d (credit %v): %v", amount, credit, err)
	}
	return legs
}

func tryPlayerMove(pool *pgxpool.Pool, playerID int64, amount money.Millimes, credit bool) ([]ledger.Leg, error) {
	var legs []ledger.Leg
	err := db.WithTx(context.Background(), pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		ctx := context.Background()
		pw, err := ledger.PlayerWalletsOf(ctx, tx, playerID)
		if err != nil {
			return err
		}
		house := -amount
		if credit {
			legs, err = ledger.CreditPlayerLegs(ctx, tx, pw, amount)
		} else {
			legs, err = ledger.DebitWithDebtLegs(ctx, tx, pw, amount)
			house = amount
		}
		if err != nil {
			return err
		}
		var houseID int64
		if err = tx.QueryRow(ctx, `SELECT id FROM wallets WHERE kind = 'house'`).Scan(&houseID); err != nil {
			return err
		}
		_, err = ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindTransfer, Prefix: ledger.PrefixTX,
			Legs: append(legs, ledger.Leg{WalletID: houseID, Amount: house})})
		return err
	})
	return legs, err
}

func balances(t *testing.T, pool *pgxpool.Pool, playerID int64) (cash, debt money.Millimes) {
	t.Helper()
	return balance(t, pool, wallet(t, pool, playerID, "cash")), balance(t, pool, wallet(t, pool, playerID, "debt"))
}

// TestCreditRepaysDebtFirst is Review Focus #5: money owed after a result correction comes back before anything
// reaches the withdrawable balance.
func TestCreditRepaysDebtFirst(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	player := newNet(t, pool).player.ID
	playerMove(t, pool, player, 30_000, false) // no cash: the whole 30.000 becomes debt
	if cash, debt := balances(t, pool, player); cash != 0 || debt != -30_000 {
		t.Fatalf("after the debit: cash %d, debt %d; want 0, -30000", cash, debt)
	}
	playerMove(t, pool, player, 10_000, true) // smaller than the debt: all of it repays
	if cash, debt := balances(t, pool, player); cash != 0 || debt != -20_000 {
		t.Fatalf("after crediting 10.000: cash %d, debt %d; want 0, -20000", cash, debt)
	}
	playerMove(t, pool, player, 50_000, true)
	if cash, debt := balances(t, pool, player); cash != 30_000 || debt != 0 {
		t.Fatalf("after crediting 50.000: cash %d, debt %d; want 30000, 0", cash, debt)
	}
}

// TestConcurrentCreditsRepayDebtOnce: credits racing over one debt each see the debt the one before left, so the
// debt is repaid exactly once and the rest reaches cash.
func TestConcurrentCreditsRepayDebtOnce(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	player := newNet(t, pool).player.ID
	playerMove(t, pool, player, 30_000, false)
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if _, err := tryPlayerMove(pool, player, 5_000, true); err != nil {
				t.Errorf("credit 5.000: %v", err)
			}
		})
	}
	wg.Wait()
	if cash, debt := balances(t, pool, player); cash != 20_000 || debt != 0 {
		t.Fatalf("after 10 × 5.000 over a 30.000 debt: cash %d, debt %d; want 20000, 0", cash, debt)
	}
}

func TestCreditWithoutDebt(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	player := newNet(t, pool).player.ID
	legs := playerMove(t, pool, player, 50_000, true)
	if len(legs) != 1 || legs[0].WalletID != wallet(t, pool, player, "cash") || legs[0].Amount != 50_000 {
		t.Fatalf("legs = %+v, want one cash +50000", legs)
	}
	if cash, debt := balances(t, pool, player); cash != 50_000 || debt != 0 {
		t.Fatalf("cash %d, debt %d; want 50000, 0", cash, debt)
	}
}

func TestDebitWithDebtNeverNegativeCash(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	player := newNet(t, pool).player.ID
	playerMove(t, pool, player, 10_000, true)
	playerMove(t, pool, player, 25_000, false)
	if cash, debt := balances(t, pool, player); cash != 0 || debt != -15_000 {
		t.Fatalf("cash %d, debt %d; want 0, -15000", cash, debt)
	}
	legs := playerMove(t, pool, player, 5_000, true)
	if len(legs) != 1 || legs[0].WalletID != wallet(t, pool, player, "debt") {
		t.Fatalf("credit while in debt: legs = %+v, want debt only", legs)
	}
}

func TestPlayerLegsRefuseNonPositive(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	player := newNet(t, pool).player.ID
	err := db.WithTx(context.Background(), pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		pw, err := ledger.PlayerWalletsOf(context.Background(), tx, player)
		if err != nil {
			return err
		}
		if _, err := ledger.CreditPlayerLegs(context.Background(), tx, pw, 0); err == nil {
			t.Error("credit of 0 accepted")
		}
		if _, err := ledger.DebitWithDebtLegs(context.Background(), tx, pw, -1); err == nil {
			t.Error("debit of -1 accepted")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.PlayerWalletsOf(context.Background(), pool, ownerID(t, pool)); !errors.Is(err, ledger.ErrWalletNotFound) {
		t.Fatalf("wallets of a non-player: err = %v, want ErrWalletNotFound", err)
	}
}

// ownerID returns the owner account, which has no player wallets.
func ownerID(t *testing.T, pool *pgxpool.Pool) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(), `SELECT id FROM accounts WHERE role = 'owner'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// TestStakeLegsCashThenBonus: a stake takes the player's cash first, then bonus (spec §5.13), and is refused, with
// nothing taken, when both together fall short.
func TestStakeLegsCashThenBonus(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	player := newNet(t, pool).player.ID
	playerMove(t, pool, player, 30_000, true)
	stake := func(amount money.Millimes, bonus money.Millimes) ([]ledger.Leg, error) {
		var legs []ledger.Leg
		err := db.WithTx(context.Background(), pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
			ctx := context.Background()
			pw, err := ledger.PlayerWalletsOf(ctx, tx, player)
			if err != nil {
				return err
			}
			var house int64
			if err = tx.QueryRow(ctx, `SELECT id FROM wallets WHERE kind = 'house'`).Scan(&house); err != nil {
				return err
			}
			if bonus > 0 {
				if _, err = ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindTransfer, Prefix: ledger.PrefixTX,
					Legs: []ledger.Leg{{WalletID: house, Amount: -bonus}, {WalletID: pw.Bonus, Amount: bonus}}}); err != nil {
					return err
				}
				return nil
			}
			legs, err = ledger.StakeLegs(ctx, tx, pw, amount)
			return err
		})
		return legs, err
	}
	if _, err := stake(0, 20_000); err != nil { // 20.000 of bonus
		t.Fatal(err)
	}
	legs, err := stake(40_000, 0)
	if err != nil || len(legs) != 2 || legs[0].Amount != -30_000 || legs[1].Amount != -10_000 {
		t.Fatalf("a stake of 40.000 on 30.000 cash and 20.000 bonus: %+v, %v; want cash −30.000 then bonus −10.000", legs, err)
	}
	if legs, err := stake(10_000, 0); err != nil || len(legs) != 1 || legs[0].Amount != -10_000 {
		t.Errorf("a stake within the cash: %+v, %v; want one cash leg", legs, err)
	}
	var short ledger.InsufficientFundsError
	if _, err := stake(50_001, 0); !errors.As(err, &short) {
		t.Errorf("a stake past cash and bonus: %v, want InsufficientFundsError", err)
	}
	if _, err := stake(0, 0); err == nil {
		t.Error("a stake of 0 accepted")
	}
}

// TestReturnLegsSplitByWallet (M12, the user's ruling): money a stake brings back goes to the wallets it came from:
// the cash part repays debt first, then cash; the bonus part goes to bonus. A reversal takes its bonus part from bonus
// down to 0 and the rest, with its cash part, from cash, then as debt; never negative cash or bonus.
func TestReturnLegsSplitByWallet(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	player := newNet(t, pool).player.ID
	playerMove(t, pool, player, 3_000, false) // owes 3.000
	move := func(cash, bonus money.Millimes) error {
		return db.WithTx(context.Background(), pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
			ctx := context.Background()
			pw, err := ledger.PlayerWalletsOf(ctx, tx, player)
			if err != nil {
				return err
			}
			legs, err := ledger.ReturnLegs(ctx, tx, pw, cash, bonus)
			if err != nil {
				return err
			}
			var house int64
			if err = tx.QueryRow(ctx, `SELECT id FROM wallets WHERE kind = 'house'`).Scan(&house); err != nil {
				return err
			}
			_, err = ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindWin, Prefix: ledger.PrefixBT,
				Legs: append(legs, ledger.Leg{WalletID: house, Amount: -(cash + bonus)})})
			return err
		})
	}
	bonusWallet := wallet(t, pool, player, "bonus")
	check := func(step string, wantCash, wantBonus, wantDebt money.Millimes) {
		t.Helper()
		cash, debt := balances(t, pool, player)
		if bonus := balance(t, pool, bonusWallet); cash != wantCash || bonus != wantBonus || debt != wantDebt {
			t.Fatalf("%s: cash %d, bonus %d, debt %d; want %d, %d, %d", step, cash, bonus, debt, wantCash, wantBonus, wantDebt)
		}
	}
	if err := move(5_000, 2_000); err != nil {
		t.Fatal(err)
	}
	check("a return of 5.000 cash and 2.000 bonus while owing 3.000", 2_000, 2_000, 0)
	if err := move(-1_000, -3_000); err != nil {
		t.Fatal(err)
	}
	check("a reversal of 1.000 cash and 3.000 bonus on 2.000 bonus", 0, 0, 0)
	if err := move(-500, 0); err != nil {
		t.Fatal(err)
	}
	check("a reversal past the cash", 0, 0, -500)
	if err := move(1_000, -1_000); err == nil {
		t.Error("a return with parts of opposite signs accepted")
	}
	if err := move(0, 0); err == nil {
		t.Error("a return of nothing accepted")
	}
}
