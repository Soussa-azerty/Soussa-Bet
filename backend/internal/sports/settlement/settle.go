// Package settlement settles sports bets from the feed's results (spec §5.12): won, lost or void, void legs at 1.00.
// A correction posts the difference from what a bet has paid; a reversal larger than the player's cash takes it to 0
// and books the rest as debt, never negative cash.
package settlement

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/db"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/maxwin"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/promos"
	"soussabet/backend/internal/realtime"
	"soussabet/backend/internal/sports/feed"
)

// Apply settles the provider's market from r, once per (market, version): a version no newer than the one applied
// changes nothing, nor does a market we don't have. Every bet with a leg in the market (settled ones too, but not
// cashed-out ones) is settled again from all its legs' latest results, and the difference from what it has paid is
// posted. The ingestion leader calls it, one result at a time.
// shortcut: one transaction per market, however many bets, run inside the ingestion loop (no price, suspension or
// keepalive goes out while it runs, and it waits for its players' locks); batch the bets or move settlement to its
// own worker if a market's fan-out gets slow.
func Apply(ctx context.Context, pool *pgxpool.Pool, provider string, r feed.Result) error {
	return db.WithTx(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error { return apply(ctx, tx, provider, r) })
}

func apply(ctx context.Context, tx pgx.Tx, provider string, r feed.Result) error {
	q := New(tx)
	market, err := q.MarkSettled(ctx, MarkSettledParams{Version: r.Version, Provider: provider, Market: r.MarketID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("settlement: market %s: %w", r.MarketID, err)
	}
	outcomes, err := json.Marshal(r.Outcomes)
	if err != nil {
		return err
	}
	if err = q.RecordResult(ctx, RecordResultParams{MarketID: market, Version: r.Version, Outcomes: outcomes}); err != nil {
		return err
	}
	set := SetResultsParams{MarketID: market}
	for pid, result := range r.Outcomes {
		set.ProviderIds, set.Results = append(set.ProviderIds, pid), append(set.Results, string(result))
	}
	if err = q.SetResults(ctx, set); err != nil {
		return err
	}
	// The market, then its players in id order, then wallets: the order bets and casino calls keep too.
	players, err := q.PlayersToSettle(ctx, market)
	if err != nil || len(players) == 0 {
		return err
	}
	if err = q.LockPlayers(ctx, players); err != nil {
		return err
	}
	bets, err := q.BetsToSettle(ctx, market)
	if err != nil {
		return err
	}
	ids := make([]int64, len(bets))
	for i, b := range bets {
		ids[i] = b.ID
	}
	rows, err := q.Legs(ctx, ids)
	if err != nil {
		return err
	}
	legs := map[int64][]Leg{}
	for _, l := range rows {
		leg := Leg{Odds: money.OddsCenti(l.OddsCenti)}
		if l.Result != nil {
			leg.Result = *l.Result
		}
		legs[l.BetID] = append(legs[l.BetID], leg)
	}
	house, err := q.HouseWallet(ctx)
	if err != nil {
		return err
	}
	now := time.Now()
	wallets := map[int64]ledger.PlayerWallets{}
	for _, b := range bets {
		status, due, err := Due(money.Millimes(b.Stake), legs[b.ID])
		if err != nil {
			return fmt.Errorf("settlement: bet %s: %w", b.Ref, err)
		}
		paid, unpaid, month, err := capped(ctx, tx, b, status, due, now)
		if err != nil {
			return fmt.Errorf("settlement: bet %s: %w", b.Ref, err)
		}
		delta := paid - money.Millimes(b.Paid)
		if delta == 0 && status == b.Status && int64(unpaid) == b.Unpaid {
			continue
		}
		if delta != 0 {
			pw, ok := wallets[b.PlayerID]
			if !ok {
				if pw, err = ledger.PlayerWalletsOf(ctx, tx, b.PlayerID); err != nil {
					return err
				}
				wallets[b.PlayerID] = pw
			}
			meta := map[string]any{"product": "sports", "bet": b.Ref, "market": market, "version": r.Version}
			if err = pay(ctx, tx, b, pw, house, paid, meta); err != nil {
				return fmt.Errorf("settlement: bet %s: %w", b.Ref, err)
			}
		}
		// A sports stake counts toward a bonus's wagering once its bet settles won or lost, after its payout (so a
		// conversion sweeps a win's bonus share); a void or reopened bet stops counting. Counting at placement let a
		// bet that met the requirement be cashed out with its bonus share as cash (the user's M12 rulings).
		if status != b.Status {
			if status == "won" || status == "lost" {
				err = promos.CountStake(ctx, tx, b.PlayerID, b.StakeTxnID, money.Millimes(b.Stake))
			} else {
				err = promos.Uncount(ctx, tx, b.StakeTxnID)
			}
			if err != nil {
				return err
			}
		}
		if err = q.SettleBet(ctx, SettleBetParams{Status: status, Paid: int64(paid), Unpaid: int64(unpaid), PaidMonth: month, ID: b.ID}); err != nil {
			return err
		}
		// The player's live streams hear of it once this commits (realtime's "bet" event).
		if err = realtime.Notify(ctx, tx, realtime.BetsTopic(b.PlayerID), realtime.Event{Name: "bet",
			Data: map[string]string{"ref": b.Ref, "status": status}}); err != nil {
			return err
		}
	}
	return nil
}

// capped is what a bet now status with due pays under the monthly maximum winnings (spec 2026-12-05 § C), what of its
// return goes unpaid, and the month its win counts in. Only a won bet's return counts: a higher one pays the rise up to
// what's left this month, what the cap kept back stays unpaid (a resettlement never pays it later), and one lower than
// what was paid takes the difference back from the month it was paid in. A void
// stake or nothing counts nothing, so what the bet had counted is taken back. A bet won before 0019 has no month and
// counted nothing.
// shortcut: a bet raised in one month and taken back in a later one lowers only its last month (floored at 0); fine
// unless results flip across months often.
func capped(ctx context.Context, tx pgx.Tx, b BetsToSettleRow, status string, due money.Millimes, now time.Time) (paid, unpaid money.Millimes, month *time.Time, err error) {
	var was, kept money.Millimes
	if b.Status == "won" {
		was, kept = money.Millimes(b.Paid), money.Millimes(b.Unpaid)
	}
	month = b.PaidMonth
	switch {
	case status != "won":
		if was > 0 && month != nil {
			err = maxwin.Unpay(ctx, tx, b.PlayerID, *month, was)
		}
		return due, 0, nil, err
	case due < was:
		if month != nil {
			err = maxwin.Unpay(ctx, tx, b.PlayerID, *month, was-due)
		}
		return due, 0, month, err
	case due <= was+kept:
		return was, due - was, month, nil
	}
	added, err := maxwin.Pay(ctx, tx, b.PlayerID, due-was-kept, now)
	if added > 0 {
		m := maxwin.Month(now)
		month = &m
	}
	return was + added, due - was - added, month, err
}

// pay posts a bet's difference from what it has paid to due, house to player, split by what its stake took from cash
// and from bonus (promos.PaybackLegs): a credit's cash part repays debt first, then cash; a reversal takes each part
// back, cash down to 0 and the rest as debt. Both are kind win, so the loss limit, cashback and the reports net them
// out.
func pay(ctx context.Context, tx pgx.Tx, b BetsToSettleRow, pw ledger.PlayerWallets, house int64, due money.Millimes, meta map[string]any) error {
	legs, err := promos.PaybackLegs(ctx, tx, b.PlayerID, pw, []int64{b.StakeTxnID}, money.Millimes(b.Paid), due)
	if err != nil {
		return err
	}
	_, err = ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindWin, Prefix: ledger.PrefixBT, Meta: meta,
		Legs: append(legs, ledger.Leg{WalletID: house, Amount: money.Millimes(b.Paid) - due})})
	return err
}
