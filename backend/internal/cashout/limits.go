package cashout

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/settings"
	"soussabet/backend/internal/tunis"
)

// The channels a withdrawal goes through. The owner's daily cash-out limit covers the counter and codes (spec §5.6).
const (
	ChannelCounter = "counter"
	ChannelCode    = "code"
	ChannelOnline  = "online"
)

var (
	errDailyLimit = httpx.Problem{Status: http.StatusConflict, Code: "LIMIT_REACHED", Message: "This is over today's cash-out limit.", Details: limit{"DAILY_CASHOUT"}}
)

// CheckWithdrawable says whether a player may take amount out through channel now: never while they owe money
// (spec §5.12), never more than their cash, and at the counter or by code
// within the owner's daily limit (today's counter cash-outs and codes still waiting or paid, Tunis day; unset, it
// limits nothing). It locks the player's cash wallet, so two withdrawals at once take turns. Refusals are
// httpx.Problem (spec §8.2).
func CheckWithdrawable(ctx context.Context, tx pgx.Tx, playerID int64, amount money.Millimes, channel string) error {
	pw, err := ledger.PlayerWalletsOf(ctx, tx, playerID)
	if err != nil {
		return err
	}
	cash, err := ledger.New(tx).LockBalance(ctx, pw.Cash)
	if err != nil {
		return err
	}
	q := New(tx)
	p, err := q.PlayerState(ctx, playerID)
	if err != nil {
		return err
	}
	switch {
	case p.Debt < 0:
		return httpx.Problem{Status: http.StatusConflict, Code: "DEBT_OUTSTANDING", Message: "The player owes money; it must be repaid first.",
			Details: map[string]any{"debtMillimes": -p.Debt}}
	case cash < int64(amount):
		return httpx.Problem{Status: http.StatusConflict, Code: "INSUFFICIENT_FUNDS", Message: "There isn't enough money on this balance.",
			Details: map[string]any{"wallet": p.PublicID}}
	}
	if channel == ChannelOnline {
		return nil
	}
	s, err := settings.Get(ctx, tx)
	if err != nil || s.Counters.DailyCashOutLimit == nil {
		return err
	}
	start, end := tunis.Bounds(tunis.DayOf(time.Now()))
	out, err := q.CashedOut(ctx, CashedOutParams{CashWallet: pw.Cash, PlayerID: playerID, StartAt: start, EndAt: end})
	if err != nil {
		return err
	}
	if out+int64(amount) > int64(*s.Counters.DailyCashOutLimit) {
		return errDailyLimit
	}
	return nil
}
