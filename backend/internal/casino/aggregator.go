// Package casino is the casino and live casino (spec §5.13; virtuals were dropped in M10): the games run on an aggregator, the backend
// holds the money through a seamless wallet the aggregator calls. Aggregators sit behind Aggregator; until O4 picks
// one, only the fake (package fake) exists.
package casino

import (
	"context"
	"errors"
	"net/http"
	"time"

	"soussabet/backend/internal/money"
)

// Aggregator is a game aggregator. Every real adapter must pass contract.RunAggregatorContract (spec §12).
type Aggregator interface {
	// Catalog is every game the aggregator offers us now.
	Catalog(ctx context.Context) ([]Game, error)
	// Launch opens a game: the player's browser loads url in the game frame.
	Launch(ctx context.Context, in LaunchRequest) (url string, err error)
	// SetRTP chooses one of a game's certified RTP variants (basis points). ErrUnsupported: the aggregator has no
	// API for it, so the owner can't change that game's RTP here.
	SetRTP(ctx context.Context, gameID string, rtpBP int) error
	// ParseCallback verifies a wallet callback's signature over its raw body and timestamp (ErrBadSignature, also
	// when it was signed more than 60 s away from now, spec §10.5) and reads it.
	ParseCallback(r *http.Request, body []byte) (Callback, error)
}

// Game kinds, as the lobby filters on them.
const (
	KindSlots   = "slots"
	KindCrash   = "crash"
	KindTable   = "table"
	KindJackpot = "jackpot"
	KindLive    = "live"
)

// Kinds is every game kind.
var Kinds = []string{KindSlots, KindCrash, KindTable, KindJackpot, KindLive}

// Game is one game as the aggregator lists it. ID is the aggregator's; Slug is the stable URL name (unique);
// Category narrows a kind (live: roulette, blackjack, baccarat, gameShows, poker). RTPVariants are the certified
// variants in basis points, RTPBP the one in force. Live tables carry their stake limits. Badge (hot, new, jackpot
// or none) and Featured are the aggregator's own tags; the lobby shows them.
type Game struct {
	ID, Slug, Title, Provider string
	Kind, Category, Badge     string
	Featured                  bool
	RTPVariants               []int
	RTPBP                     int
	MinMillimes, MaxMillimes  money.Millimes
}

// LaunchRequest is a game opened for a player. Token is the launch token the aggregator authenticates with. Launches
// on play money go out in real mode too (0015): the wallet tells their sessions apart.
type LaunchRequest struct {
	Token, GameID, Mode, Language, ReturnURL string
}

// Launch modes.
const (
	ModeReal = "real"
	ModeDemo = "demo"
)

// Callback is one wallet call from the aggregator. TxnID is the aggregator's transaction ID (a retry repeats it);
// a rollback's RefTxnID is the debit it cancels. Token is the player's game session token. A crash game's credit
// may carry the multiplier the player cashed out at or the one the round crashed at (×100; 0 when not sent).
type Callback struct {
	Op                              string
	Token, TxnID, RefTxnID, RoundID string
	GameID                          string
	Amount                          money.Millimes
	CashedOutCenti, CrashedCenti    int
	At                              time.Time
}

// Callback operations (the seamless wallet's verbs, spec §5.13).
const (
	OpAuthenticate = "authenticate"
	OpBalance      = "balance"
	OpDebit        = "debit"
	OpCredit       = "credit"
	OpRollback     = "rollback"
)

var (
	ErrUnsupported  = errors.New("casino: the aggregator can't change this game's RTP")
	ErrBadSignature = errors.New("casino: the callback's signature doesn't verify")
)
