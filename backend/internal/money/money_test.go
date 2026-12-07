package money

import (
	"errors"
	"math"
	"math/big"
	"testing"

	"pgregory.net/rapid"
)

func TestReturnFloorsToMillime(t *testing.T) {
	cases := []struct {
		stake Millimes
		odds  []OddsCenti
		want  Millimes
	}{
		{20000, []OddsCenti{145, 172}, 49880}, // 20.000 TND × 1.45 × 1.72 = 49.880 TND
		{1, []OddsCenti{199}, 1},              // 1.99 millimes → 1
		{10000, []OddsCenti{100}, 10000},
	}
	for _, c := range cases {
		got, err := Return(c.stake, c.odds)
		if err != nil || got != c.want {
			t.Errorf("Return(%d, %v) = %d, %v; want %d", c.stake, c.odds, got, err, c.want)
		}
	}
}

func TestReturnNeedsOdds(t *testing.T) {
	if _, err := Return(10000, nil); err == nil {
		t.Error("Return without odds: no error")
	}
}

func TestReturnOverflow(t *testing.T) {
	if _, err := Return(math.MaxInt64, []OddsCenti{100000}); !errors.Is(err, ErrOverflow) {
		t.Errorf("err = %v, want ErrOverflow", err)
	}
}

func TestReturnRejectsNegativeStake(t *testing.T) {
	if _, err := Return(-1, []OddsCenti{200}); err == nil {
		t.Error("negative stake: no error")
	}
}

// Return is exactly the floor of stake × Π odds ÷ 100ⁿ.
func TestReturnIsExactFloor(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		stake := Millimes(rapid.Int64Range(0, 1_000_000_000).Draw(t, "stake"))
		odds := rapid.SliceOfN(rapid.Custom(func(t *rapid.T) OddsCenti {
			return OddsCenti(rapid.Int32Range(101, 100000).Draw(t, "odds"))
		}), 1, 6).Draw(t, "legs")
		got, err := Return(stake, odds)
		if errors.Is(err, ErrOverflow) {
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		exact := big.NewInt(int64(stake))
		den := big.NewInt(1)
		for _, o := range odds {
			exact.Mul(exact, big.NewInt(int64(o)))
			den.Mul(den, big.NewInt(100))
		}
		low := new(big.Int).Mul(big.NewInt(int64(got)), den)
		high := new(big.Int).Mul(big.NewInt(int64(got)+1), den)
		if low.Cmp(exact) > 0 || high.Cmp(exact) <= 0 {
			t.Fatalf("Return(%d, %v) = %d is not the floor", stake, odds, got)
		}
	})
}

func TestBasisPointsRoundsDown(t *testing.T) {
	if got := BasisPoints(12345, 1000); got != 1234 { // 10 % of 12.345 TND = 1.234 TND
		t.Errorf("BasisPoints(12345, 1000) = %d, want 1234", got)
	}
	if got := BasisPoints(math.MaxInt64/2, 10000); got != math.MaxInt64/2 {
		t.Errorf("100 %% of a huge amount = %d, want it unchanged (no overflow)", got)
	}
}

func TestParseOdds(t *testing.T) {
	for in, want := range map[string]OddsCenti{"1.45": 145, "2": 200, "1.5": 150, "1000.00": 100000, "1.01": 101} {
		got, err := ParseOdds(in)
		if err != nil || got != want {
			t.Errorf("ParseOdds(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "1.00", "1.459", "1000.01", "-2", "abc", "1,45", "1.", ".5"} {
		if _, err := ParseOdds(bad); err == nil {
			t.Errorf("ParseOdds(%q): no error", bad)
		}
	}
}

func TestRoundDownOdds(t *testing.T) {
	for in, want := range map[string]OddsCenti{"2.999": 299, "1.459": 145, "1.45": 145, "3": 300} {
		got, err := RoundDownOdds(in)
		if err != nil || got != want {
			t.Errorf("RoundDownOdds(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
}

func TestFormatForSMS(t *testing.T) {
	for _, c := range []struct {
		m    Millimes
		lang string
		want string
	}{
		{1250500, "en", "1,250.500 TND"},
		{1250500, "fr", "1 250,500 TND"},
		{1250500, "ar", "1.250,500 د.ت"},
		{500, "en", "0.500 TND"},
		{1234567890, "en", "1,234,567.890 TND"},
		{-1500, "en", "-1.500 TND"},
		{1500, "xx", "1.500 TND"},
	} {
		if got := Format(c.m, c.lang); got != c.want {
			t.Errorf("Format(%d, %q) = %q, want %q", c.m, c.lang, got, c.want)
		}
	}
}
