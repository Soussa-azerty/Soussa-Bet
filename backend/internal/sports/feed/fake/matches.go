package fake

import (
	"time"

	"soussabet/backend/internal/sports/feed"
)

// Event IDs of the default script: two matches that kick off at start (football, tennis) and one that stays pre-match.
const (
	Derby = "fake-tn-est-ca"
	Final = "fake-atp-sinner-alcaraz"
	Later = "fake-ucl-inter-barca"
)

// Matches is the default script, the frontend's sample matches from start on: pre-match prices that move, kick-off,
// goals behind bet stops, a suspension, a disconnect that misses a reopening and price moves, results, and a result
// correction after them (a late goal given on review turns the derby's total from under to over).
func Matches(start time.Time) []Step {
	derby := func(status string, score ...int) feed.Fixture {
		return fixture(Derby, "football", "Tunisia", "fake-tn-ligue-1", "Ligue 1", "Espérance de Tunis", "Club Africain", start, status, score)
	}
	final := func(status string, score ...int) feed.Fixture {
		return fixture(Final, "tennis", "ATP", "fake-atp-shanghai", "Shanghai", "J. Sinner", "C. Alcaraz", start, status, score)
	}
	later := fixture(Later, "football", "", "fake-ucl", "UEFA Champions League", "Inter", "Barcelona", start.Add(3*time.Hour), feed.NotStarted, nil)
	derby1x2 := func(status, home, draw, away string) feed.MarketUpdate {
		return market(Derby, "1x2", "", status, price("1", "1", home), price("x", "X", draw), price("2", "2", away))
	}
	derbyTotal := func(status, over, under string) feed.MarketUpdate {
		return market(Derby, "total", "2.5", status, price("over", "Over 2.5", over), price("under", "Under 2.5", under))
	}
	finalWinner := func(status, home, away string) feed.MarketUpdate {
		return market(Final, "winner", "", status, price("1", "1", home), price("2", "2", away))
	}
	return []Step{
		{Msgs: []feed.Message{ // pre-match
			derby(feed.NotStarted), final(feed.NotStarted), later,
			derby1x2(feed.Open, "1.459", "3.90", "7.25"), derbyTotal(feed.Open, "2.10", "1.72"),
			finalWinner(feed.Open, "1.55", "2.40"),
			market(Later, "1x2", "", feed.Open, price("1", "1", "2.70"), price("x", "X", "3.30"), price("2", "2", "2.55")),
		}},
		{Msgs: []feed.Message{derby1x2(feed.Open, "1.40", "4.10", "7.80")}},
		{Msgs: []feed.Message{derby(feed.Live, 0, 0), final(feed.Live, 0, 0), feed.Alive{}}},
		{Msgs: []feed.Message{ // a goal
			feed.BetStop{EventID: Derby}, derby(feed.Live, 1, 0),
			derby1x2(feed.Open, "1.15", "6.25", "19.5"), derbyTotal(feed.Open, "1.85", "1.95"),
		}},
		{Msgs: []feed.Message{finalWinner(feed.Suspended, "1.55", "2.40")}}, // a medical time-out
		{Disconnect: true, Missed: []feed.Message{
			final(feed.Live, 1, 0), finalWinner(feed.Open, "1.30", "3.40"), derbyTotal(feed.Open, "1.70", "2.10"),
		}},
		{Msgs: []feed.Message{ // a second goal
			feed.BetStop{EventID: Derby}, derby(feed.Live, 2, 0),
			derby1x2(feed.Open, "1.03", "15.0", "41.0"), derbyTotal(feed.Open, "1.36", "3.05"),
		}},
		{Msgs: []feed.Message{ // full time
			derby(feed.Finished, 2, 0), feed.BetStop{EventID: Derby},
			result(Derby+"/1x2", 1, map[string]feed.Outcome{"1": feed.Won, "x": feed.Lost, "2": feed.Lost}),
			result(Derby+"/total/2.5", 1, map[string]feed.Outcome{"over": feed.Lost, "under": feed.Won}),
		}},
		{Msgs: []feed.Message{
			final(feed.Finished, 2, 1), finalWinner(feed.Suspended, "1.30", "3.40"),
			result(Final+"/winner", 1, map[string]feed.Outcome{"1": feed.Won, "2": feed.Lost}),
		}},
		{Msgs: []feed.Message{ // the correction: a late goal given on review
			derby(feed.Finished, 2, 1),
			result(Derby+"/total/2.5", 2, map[string]feed.Outcome{"over": feed.Won, "under": feed.Lost}),
		}},
	}
}

func fixture(id, sport, category, competitionID, competition, home, away string, start time.Time, status string, score []int) feed.Fixture {
	if len(score) == 0 {
		score = nil
	}
	return feed.Fixture{EventID: id, Sport: sport, Category: category, CompetitionID: competitionID, Competition: competition,
		Home: home, Away: away, Start: start, Status: status, Score: score}
}

// market is one of the event's markets; its ID is the event's, its type and specifiers, so it's unique across the
// feed. Outcome IDs are the prices' own, prefixed the same way.
func market(event, typ, specifiers, status string, prices ...feed.Price) feed.MarketUpdate {
	id := event + "/" + typ
	if specifiers != "" {
		id += "/" + specifiers
	}
	return feed.MarketUpdate{EventID: event, MarketID: id, Type: typ, Specifiers: specifiers, Status: status, Prices: prices}
}

func price(outcome, name, decimal string) feed.Price {
	return feed.Price{OutcomeID: outcome, Name: name, Decimal: decimal}
}

func result(market string, version int64, outcomes map[string]feed.Outcome) feed.Result {
	return feed.Result{MarketID: market, Outcomes: outcomes, Version: version}
}
