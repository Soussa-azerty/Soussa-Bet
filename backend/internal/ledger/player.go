package ledger

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/money"
)

// PlayerWallets are a player's four wallet IDs.
type PlayerWallets struct {
	Cash, Bonus, Hold, Debt int64
}

var errNotPositive = errors.New("ledger: the amount must be positive")

// PlayerWalletsOf finds a player's wallets; ErrWalletNotFound when the account isn't a player.
func PlayerWalletsOf(ctx context.Context, q DBTX, playerID int64) (PlayerWallets, error) {
	rows, err := New(q).PlayerWallets(ctx, playerID)
	if err != nil {
		return PlayerWallets{}, fmt.Errorf("ledger: player wallets: %w", err)
	}
	var pw PlayerWallets
	kinds := map[string]*int64{"cash": &pw.Cash, "bonus": &pw.Bonus, "hold": &pw.Hold, "debt": &pw.Debt}
	for _, r := range rows {
		*kinds[r.Kind] = r.ID
	}
	if pw.Cash == 0 || pw.Bonus == 0 || pw.Hold == 0 || pw.Debt == 0 {
		return PlayerWallets{}, fmt.Errorf("%w: account %d has no player wallets", ErrWalletNotFound, playerID)
	}
	return pw, nil
}

// CreditPlayerLegs returns the player side of a credit (spec §5.12): owed debt is repaid first, the rest goes to
// cash. The caller adds the paying leg and posts. The debt wallet stays locked until tx ends, so two credits can't
// repay the same debt; a deadlock with another posting is retried by db.WithTx.
func CreditPlayerLegs(ctx context.Context, tx pgx.Tx, pw PlayerWallets, amount money.Millimes) ([]Leg, error) {
	if amount <= 0 {
		return nil, errNotPositive
	}
	debt, err := lockedBalance(ctx, tx, pw.Debt)
	if err != nil {
		return nil, err
	}
	repay := min(amount, -debt)
	var legs []Leg
	if repay > 0 {
		legs = append(legs, Leg{WalletID: pw.Debt, Amount: repay})
	}
	if rest := amount - repay; rest > 0 {
		legs = append(legs, Leg{WalletID: pw.Cash, Amount: rest})
	}
	return legs, nil
}

// DebitWithDebtLegs returns the player side of a debit that may exceed the cash (resettlement, chargebacks only):
// cash goes to 0 and the rest is booked as debt, never as negative cash.
func DebitWithDebtLegs(ctx context.Context, tx pgx.Tx, pw PlayerWallets, amount money.Millimes) ([]Leg, error) {
	if amount <= 0 {
		return nil, errNotPositive
	}
	cash, err := lockedBalance(ctx, tx, pw.Cash)
	if err != nil {
		return nil, err
	}
	fromCash := min(amount, max(cash, 0))
	var legs []Leg
	if fromCash > 0 {
		legs = append(legs, Leg{WalletID: pw.Cash, Amount: -fromCash})
	}
	if rest := amount - fromCash; rest > 0 {
		legs = append(legs, Leg{WalletID: pw.Debt, Amount: -rest})
	}
	return legs, nil
}

// ReturnLegs returns the player side of money a stake brings back, already split by the wallets it came from (M12,
// the user's ruling): the cash part repays debt first, then cash; the bonus part goes to bonus. Negative parts are a
// reversal (resettlement): its bonus part comes from bonus down to 0 and the rest, with its cash part, from cash, then
// as debt. Both parts have the same sign.
func ReturnLegs(ctx context.Context, tx pgx.Tx, pw PlayerWallets, cash, bonus money.Millimes) ([]Leg, error) {
	switch {
	case cash+bonus == 0 || (cash > 0 && bonus < 0) || (cash < 0 && bonus > 0):
		return nil, errNotPositive
	case cash+bonus < 0:
		return reverseLegs(ctx, tx, pw, -cash, -bonus)
	}
	var legs []Leg
	if cash > 0 {
		credit, err := CreditPlayerLegs(ctx, tx, pw, cash)
		if err != nil {
			return nil, err
		}
		legs = credit
	}
	if bonus > 0 {
		legs = append(legs, Leg{WalletID: pw.Bonus, Amount: bonus})
	}
	return legs, nil
}

func reverseLegs(ctx context.Context, tx pgx.Tx, pw PlayerWallets, cash, bonus money.Millimes) ([]Leg, error) {
	if bonus > 0 {
		// Cash and bonus together, in id order, as a stake locks them.
		locked, err := New(tx).LockWallets(ctx, []int64{pw.Cash, pw.Bonus})
		if err != nil {
			return nil, fmt.Errorf("ledger: lock cash and bonus: %w", err)
		}
		for _, w := range locked {
			if w.ID == pw.Bonus {
				fromBonus := min(bonus, max(money.Millimes(w.Balance), 0))
				cash, bonus = cash+bonus-fromBonus, fromBonus
			}
		}
	}
	var legs []Leg
	if cash > 0 {
		debit, err := DebitWithDebtLegs(ctx, tx, pw, cash)
		if err != nil {
			return nil, err
		}
		legs = debit
	}
	if bonus > 0 {
		legs = append(legs, Leg{WalletID: pw.Bonus, Amount: -bonus})
	}
	return legs, nil
}

// StakeLegs returns the player side of a stake (spec §5.13): cash first, then bonus; InsufficientFundsError (cash)
// when both together fall short. Both wallets stay locked, in id order, until tx ends.
func StakeLegs(ctx context.Context, tx pgx.Tx, pw PlayerWallets, amount money.Millimes) ([]Leg, error) {
	if amount <= 0 {
		return nil, errNotPositive
	}
	locked, err := New(tx).LockWallets(ctx, []int64{pw.Cash, pw.Bonus})
	if err != nil {
		return nil, fmt.Errorf("ledger: lock cash and bonus: %w", err)
	}
	var cash, bonus money.Millimes
	for _, w := range locked {
		if w.ID == pw.Cash {
			cash = money.Millimes(w.Balance)
		} else {
			bonus = money.Millimes(w.Balance)
		}
	}
	fromCash := min(amount, max(cash, 0))
	fromBonus := amount - fromCash
	if fromBonus > max(bonus, 0) {
		return nil, InsufficientFundsError{WalletID: pw.Cash, Kind: "cash"}
	}
	var legs []Leg
	if fromCash > 0 {
		legs = append(legs, Leg{WalletID: pw.Cash, Amount: -fromCash})
	}
	if fromBonus > 0 {
		legs = append(legs, Leg{WalletID: pw.Bonus, Amount: -fromBonus})
	}
	return legs, nil
}

func lockedBalance(ctx context.Context, tx pgx.Tx, wallet int64) (money.Millimes, error) {
	b, err := New(tx).LockBalance(ctx, wallet)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("%w: %d", ErrWalletNotFound, wallet)
	}
	if err != nil {
		return 0, fmt.Errorf("ledger: lock wallet %d: %w", wallet, err)
	}
	return money.Millimes(b), nil
}
