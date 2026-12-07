// Package feed is the odds feed (spec §5.12): fixtures, markets with live prices, bet stops and official results
// (corrections included) from a data provider. Feeds sit behind Feed; until O3 picks one, only the fake (package
// fake) exists. Every real adapter must pass contract.RunFeedContract (spec §12).
package feed

import (
	"context"
	"time"
)

// Feed is an odds feed connection. Run sends messages to out until ctx ends, then returns ctx.Err(); it never
// closes out (the caller owns it). It reconnects on its own after a disconnect, and sends a Snapshot first after each
// (re)connect, the first connect included, before any other message.
type Feed interface {
	Run(ctx context.Context, out chan<- Message) error
}

// Message is one of Fixture, MarketUpdate, BetStop, Result, Snapshot or Alive.
type Message interface{ isMessage() }

// Alive is the provider's keepalive, passed on as it arrives: a connected feed is never silent, even when no price
// moves (half-time), so ingestion can tell a quiet feed from a dead one.
type Alive struct{}

// Event statuses: the brief's three live states, the same everywhere (spec §5.12).
const (
	NotStarted = "not_started"
	Live       = "live"
	Finished   = "finished"
)

// Market statuses. A suspended market takes no bets and offers no cash-out.
const (
	Open      = "open"
	Suspended = "suspended"
)

// Fixture is an event as it stands: it's sent when the event is announced and again whenever its status or score
// changes. Sport is one of the frontend's sport keys (football, basketball, tennis…); Category is the competition's
// country or region ("Tunisia"; empty for an international one). Score is home then away (nil before kick-off).
type Fixture struct {
	EventID                                     string
	Sport, Category, CompetitionID, Competition string
	Home, Away                                  string
	Start                                       time.Time
	Status                                      string
	Score                                       []int
}

// MarketUpdate is a market's status and prices as they stand now; it replaces the last one for the market.
// MarketID is unique across the feed, since a Result names only its market (an adapter whose provider numbers
// markets per event joins the event's ID in); outcome IDs are unique within their market. Type and Specifiers name
// the market (1x2 with no specifiers; total with "2.5"); a price's Name is the outcome's.
type MarketUpdate struct {
	EventID, MarketID, Type, Specifiers string
	Status                              string
	Prices                              []Price
}

// Price is one outcome's decimal odds exactly as the provider sent them ("1.459"); ingestion rounds them down to
// hundredths (money.RoundDownOdds).
type Price struct {
	OutcomeID, Name, Decimal string
}

// BetStop suspends every market of the event at once (a goal, a penalty, a red card).
type BetStop struct {
	EventID string
}

// Outcome is how a market's outcome settled.
type Outcome string

// Outcomes of a settled market. A void outcome counts as odds 1.00 (spec §5.12).
const (
	Won  Outcome = "won"
	Lost Outcome = "lost"
	Void Outcome = "void"
)

// Result is a market's official result. Version starts at 1 and only goes up: a correction carries a higher
// version than the result it replaces, and the same version is never sent with other outcomes (settlement is
// idempotent per market and version, and ignores a version older than the one it applied).
type Result struct {
	MarketID string
	Outcomes map[string]Outcome // outcome ID → won, lost or void
	Version  int64
}

// Snapshot is the whole state the feed covers when it (re)connects: every fixture, every market's current status
// and prices, and every market's latest result. It is authoritative: a market the receiver knew that isn't in it is
// suspended, and a result in it may repeat one already applied (same version).
type Snapshot struct {
	Fixtures []Fixture
	Markets  []MarketUpdate
	Results  []Result
}

func (Fixture) isMessage()      {}
func (MarketUpdate) isMessage() {}
func (BetStop) isMessage()      {}
func (Result) isMessage()       {}
func (Snapshot) isMessage()     {}
func (Alive) isMessage()        {}
