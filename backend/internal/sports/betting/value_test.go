package betting

import (
	"testing"

	"soussabet/backend/internal/money"
)

func TestCashOutValueFormula(t *testing.T) {
	open := func(placed, now money.OddsCenti) cashLeg { return cashLeg{placed: placed, current: now, open: true} }
	done := func(placed money.OddsCenti, result string) cashLeg { return cashLeg{placed: placed, result: result} }
	cases := []struct {
		name   string
		stake  money.Millimes
		legs   []cashLeg
		margin int
		want   money.Millimes // 0: not offered
	}{
		// 20000 × 24940 ÷ 22360 × 9500 ÷ 10000 = 21192.307…, floored once (flooring after the odds gives 21191).
		{"the plan's double", 20_000, []cashLeg{open(145, 130), open(172, 172)}, 500, 21_192},
		{"a won leg is at 1.00 now", 20_000, []cashLeg{done(145, "won"), open(172, 172)}, 0, 29_000},
		{"a void leg is 1.00 on both sides", 20_000, []cashLeg{done(145, "void"), open(172, 150)}, 500, 21_786},
		{"no margin, no change", 10_000, []cashLeg{open(210, 210)}, 0, 10_000},
		{"a lost leg", 20_000, []cashLeg{done(145, "lost"), open(172, 172)}, 0, 0},
		{"a leg's market closed", 20_000, []cashLeg{open(145, 130), {placed: 172, current: 172}}, 0, 0},
		{"a margin that takes everything", 10_000, []cashLeg{open(210, 210)}, 10_000, 0},
	}
	for _, c := range cases {
		got, ok := cashOutValue(c.stake, c.legs, c.margin)
		if ok != (c.want != 0) || got != c.want {
			t.Errorf("%s: %d (offered %v), want %d", c.name, got, ok, c.want)
		}
	}
}
