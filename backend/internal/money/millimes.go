// Package money is integer money for TND: millimes, odds in hundredths and rounding that never pays more
// than owed. No floating point anywhere (golangci forbidigo enforces it).
package money

import (
	"errors"
	"math/big"
)

// Millimes is an amount in millimes (1 TND = 1000 millimes).
type Millimes int64

var (
	ErrOverflow = errors.New("money: amount overflows int64")
	ErrNoOdds   = errors.New("money: a return needs at least one price")
	ErrNegative = errors.New("money: negative stake")
)

// Return is what a stake pays at these odds: ⌊stake × Π odds ÷ 100ⁿ⌋, rounded down to the millime.
func Return(stake Millimes, odds []OddsCenti) (Millimes, error) {
	if len(odds) == 0 {
		return 0, ErrNoOdds
	}
	if stake < 0 {
		return 0, ErrNegative
	}
	num, den, hundred := big.NewInt(int64(stake)), big.NewInt(1), big.NewInt(100)
	for _, o := range odds {
		num.Mul(num, big.NewInt(int64(o)))
		den.Mul(den, hundred)
	}
	num.Quo(num, den) // both non-negative, so this is the floor
	if !num.IsInt64() {
		return 0, ErrOverflow
	}
	return Millimes(num.Int64()), nil
}

// BasisPoints is ⌊amount × bp ÷ 10000⌋ (1 % = 100 bp), for bp between 0 and 10000.
func BasisPoints(amount Millimes, bp int) Millimes {
	r := new(big.Int).Mul(big.NewInt(int64(amount)), big.NewInt(int64(bp)))
	r.Div(r, big.NewInt(10000)) // Euclidean division: the floor, also for negative amounts
	return Millimes(r.Int64())
}
