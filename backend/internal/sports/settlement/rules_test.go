package settlement_test

import (
	"slices"
	"testing"

	"soussabet/backend/internal/money"
	"soussabet/backend/internal/sports/settlement"
)

func TestBetOutcome(t *testing.T) {
	leg := func(odds money.OddsCenti, result string) settlement.Leg {
		return settlement.Leg{Odds: odds, Result: result}
	}
	for _, c := range []struct {
		name   string
		legs   []settlement.Leg
		status string
		odds   []money.OddsCenti
	}{
		{"a single won", []settlement.Leg{leg(172, "won")}, "won", []money.OddsCenti{172}},
		{"a single lost", []settlement.Leg{leg(172, "lost")}, "lost", nil},
		{"a single void", []settlement.Leg{leg(172, "void")}, "void", nil},
		{"a single unsettled", []settlement.Leg{leg(172, "")}, "open", nil},
		{"a multiple won", []settlement.Leg{leg(145, "won"), leg(172, "won")}, "won", []money.OddsCenti{145, 172}},
		{"a void leg counts 1.00", []settlement.Leg{leg(145, "won"), leg(172, "void")}, "won", []money.OddsCenti{145, 100}},
		{"every leg void", []settlement.Leg{leg(145, "void"), leg(172, "void")}, "void", nil},
		{"a lost leg loses it, even with one open", []settlement.Leg{leg(145, ""), leg(172, "lost")}, "lost", nil},
		{"won so far, one open", []settlement.Leg{leg(145, "won"), leg(172, "")}, "open", nil},
		{"void so far, one open", []settlement.Leg{leg(145, "void"), leg(172, "")}, "open", nil},
	} {
		status, odds := settlement.BetOutcome(c.legs)
		if status != c.status || !slices.Equal(odds, c.odds) {
			t.Errorf("%s: %s %v, want %s %v", c.name, status, odds, c.status, c.odds)
		}
	}
}

func TestDue(t *testing.T) {
	for _, c := range []struct {
		name   string
		legs   []settlement.Leg
		status string
		due    money.Millimes
	}{
		{"won pays the return", []settlement.Leg{{Odds: 145, Result: "won"}, {Odds: 172, Result: "won"}}, "won", 49_880},
		{"a void leg drops to the rest", []settlement.Leg{{Odds: 145, Result: "won"}, {Odds: 172, Result: "void"}}, "won", 29_000},
		{"void gives the stake back", []settlement.Leg{{Odds: 145, Result: "void"}}, "void", 20_000},
		{"lost pays nothing", []settlement.Leg{{Odds: 145, Result: "lost"}}, "lost", 0},
		{"open pays nothing", []settlement.Leg{{Odds: 145, Result: ""}}, "open", 0},
	} {
		status, due, err := settlement.Due(20_000, c.legs)
		if err != nil || status != c.status || due != c.due {
			t.Errorf("%s: %s %d %v, want %s %d", c.name, status, due, err, c.status, c.due)
		}
	}
}
