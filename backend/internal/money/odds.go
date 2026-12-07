package money

import (
	"errors"
	"strings"
)

// OddsCenti is decimal odds in hundredths: 145 = 1.45.
type OddsCenti int32

const (
	minOdds OddsCenti = 101    // 1.01
	maxOdds OddsCenti = 100000 // 1000.00
)

var ErrOdds = errors.New("money: invalid odds")

// ParseOdds reads odds as the API sends them ("1.45", "2"): at most 2 decimals, from 1.01 to 1000.00.
func ParseOdds(s string) (OddsCenti, error) {
	whole, frac, dot := strings.Cut(s, ".")
	if dot && (frac == "" || len(frac) > 2) {
		return 0, ErrOdds
	}
	return centi(whole, frac)
}

// RoundDownOdds reads a feed price with any number of decimals and keeps two, rounding down, so a bet never
// pays more than the price shown.
func RoundDownOdds(s string) (OddsCenti, error) {
	whole, frac, dot := strings.Cut(s, ".")
	if dot && (frac == "" || !digits(frac)) {
		return 0, ErrOdds
	}
	if len(frac) > 2 {
		frac = frac[:2]
	}
	return centi(whole, frac)
}

func centi(whole, frac string) (OddsCenti, error) {
	if !digits(whole) || (frac != "" && !digits(frac)) || len(whole) > 4 {
		return 0, ErrOdds
	}
	frac += strings.Repeat("0", 2-len(frac))
	v := 0
	for _, c := range whole + frac {
		v = v*10 + int(c-'0')
	}
	if o := OddsCenti(v); o >= minOdds && o <= maxOdds {
		return o, nil
	}
	return 0, ErrOdds
}

func digits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
