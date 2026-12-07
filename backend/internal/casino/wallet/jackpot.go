package wallet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/casino"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/maxwin"
	"soussabet/backend/internal/realtime"
)

// jackpot pays the player whose real-money stake this is the earliest jackpot tier due and unwon, if there is one
// (casino extras, piece 3; spec 2026-11-28 §3): claimed once, house → the player (debt first, then cash), with the
// winner's notification and live event, all in the stake's transaction. The caller holds the player's lock.
func (s *Service) jackpot(ctx context.Context, tx pgx.Tx, player, game int64, now time.Time) error {
	q := New(tx)
	d, err := q.ClaimJackpot(ctx, ClaimJackpotParams{PlayerID: player, GameID: game, Now: now})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("jackpot: %w", err)
	}
	pw, err := ledger.PlayerWalletsOf(ctx, tx, player)
	if err != nil {
		return err
	}
	// The prize grows with its share of the stakes in its week up to this one (piece B; spec 2026-12-05 § B).
	amount, err := casino.AmountNow(ctx, casino.New(tx), d.Amount, d.StakeSharePpm, d.StartsAt, d.EndsAt, now)
	if err != nil {
		return err
	}
	// It pays at most what's left of the month's maximum winnings (spec 2026-12-05 § C); the debit that drew it passed
	// safer.CheckAt, so something is left.
	won, err := maxwin.Pay(ctx, tx, player, amount, now)
	if err != nil {
		return err
	}
	legs, err := ledger.CreditPlayerLegs(ctx, tx, pw, won)
	if err != nil {
		return err
	}
	house, err := q.HouseWallet(ctx)
	if err != nil {
		return err
	}
	txn, err := ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindJackpotWin, Prefix: ledger.PrefixGR,
		Meta: map[string]any{"product": "jackpot", "tier": d.Tier, "drop": d.ID}, Legs: append(legs, ledger.Leg{WalletID: house, Amount: -won})})
	if err != nil {
		return err
	}
	if err = q.SetJackpotPaid(ctx, SetJackpotPaidParams{LedgerTxnID: txn.ID, Paid: int64(won), ID: d.ID}); err != nil {
		return err
	}
	note := map[string]any{"tier": d.Tier, "amountMillimes": won}
	if won < amount {
		note["unpaidMillimes"] = amount - won
	}
	data, err := json.Marshal(note)
	if err != nil {
		return err
	}
	if err = q.InsertJackpotNotification(ctx, InsertJackpotNotificationParams{PlayerID: player, Data: data}); err != nil {
		return err
	}
	event := map[string]any{"type": "jackpot"}
	maps.Copy(event, note)
	return realtime.Notify(ctx, tx, realtime.NotificationsTopic(player), realtime.Event{Name: "notification", Data: event})
}
