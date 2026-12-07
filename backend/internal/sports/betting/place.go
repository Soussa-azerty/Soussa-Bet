// Package betting places sports bets (spec §5.12): at the price the player saw, after the in-play delay, within the
// owner's limits and the player's safer-gambling rules, the stake taken once per Idempotency-Key.
package betting

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/idem"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/maxwin"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/office"
	"soussabet/backend/internal/realtime"
	"soussabet/backend/internal/safer"
	"soussabet/backend/internal/settings"
	"soussabet/backend/internal/sports"
)

// defaultLiveDelay is the spec's Recommended in-play delay, while the owner's setting is a placeholder (O13).
const defaultLiveDelay = 5 * time.Second

// Service places bets. Prices is this instance's price cache (prices.Cache). Wait is the in-play delay; nil waits
// on a timer, ending early when the request does.
type Service struct {
	Pool   *pgxpool.Pool
	Prices sports.Prices
	Now    func() time.Time
	Wait   func(ctx context.Context, d time.Duration) error
}

// Routes registers the bet routes on mux, the shared API mux.
func (s *Service) Routes(mux *http.ServeMux) {
	player := auth.RequireRole(accounts.Player)
	mux.Handle("POST /api/bets", player(idem.Require(http.HandlerFunc(s.place))))
	mux.Handle("GET /api/bets", player(http.HandlerFunc(s.list)))
	mux.Handle("POST /api/bets/{ref}/cash-out", player(idem.Require(http.HandlerFunc(s.cashOut))))
}

type bet struct {
	Ref                     string         `json:"ref"`
	Mode                    string         `json:"mode"` // single | multiple
	Status                  string         `json:"status"`
	StakeMillimes           money.Millimes `json:"stakeMillimes"`
	PotentialReturnMillimes money.Millimes `json:"potentialReturnMillimes"`
	PlacedAt                time.Time      `json:"placedAt"`
	Selections              []selection    `json:"selections"`
}

// place answers POST /api/bets. The checks run once before the in-play delay (a refusal comes at once) and again in
// the transaction; the delay holds no connection, key or lock.
func (s *Service) place(w http.ResponseWriter, r *http.Request) {
	var in slip
	if !office.ReadJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	req, _ := idem.FromContext(ctx)
	// A retry of a placed bet gets its answer at once, whatever the prices are now.
	if status, body, ok, err := idem.Answered(ctx, s.Pool, actor.AccountID, req.Key, req.Hash); ok || err != nil {
		office.Reply(w, status, body, err)
		return
	}
	set, err := settings.Get(ctx, s.Pool)
	if err != nil {
		office.Reply(w, 0, nil, err)
		return
	}
	_, live, err := s.plan(ctx, New(s.Pool), in, set.Betting)
	if err != nil {
		office.Reply(w, 0, nil, err)
		return
	}
	if live {
		if err := s.wait(ctx, liveDelay(set.Betting)); err != nil {
			return // the player has gone; nothing was taken
		}
	}
	office.InTx(w, r, s.Pool, func(tx pgx.Tx) (int, any, error) {
		return s.placeIn(ctx, tx, actor.AccountID, in, set.Betting)
	})
}

// placeIn takes the stakes and stores the bets: markets, then the player's row, then wallets (the lock order every
// money path for a player keeps).
func (s *Service) placeIn(ctx context.Context, tx pgx.Tx, player int64, in slip, limits settings.Betting) (int, any, error) {
	q := New(tx)
	bets, _, err := s.plan(ctx, q, in, limits)
	if err != nil {
		return 0, nil, err
	}
	if err = q.LockPlayer(ctx, player); err != nil {
		return 0, nil, err
	}
	if err = safer.CheckAt(ctx, tx, player, safer.Bet, in.StakeMillimes*money.Millimes(len(bets)), s.Now()); err != nil {
		return 0, nil, err
	}
	// Each bet's possible return within what's left of the month's maximum winnings (spec 2026-12-05 § C); settlement
	// cuts what several bets together win past it.
	left, err := maxwin.Left(ctx, tx, player, s.Now())
	if err != nil {
		return 0, nil, err
	}
	for _, b := range bets {
		if b.ret > left {
			return 0, nil, maxwin.Over(left)
		}
	}
	pw, err := ledger.PlayerWalletsOf(ctx, tx, player)
	if err != nil {
		return 0, nil, err
	}
	house, err := q.HouseWallet(ctx)
	if err != nil {
		return 0, nil, err
	}
	mode := "single"
	if in.Mode == modeMultiple {
		mode = modeMultiple
	}
	out := make([]bet, len(bets))
	for i, b := range bets {
		legs, err := ledger.StakeLegs(ctx, tx, pw, b.stake)
		if _, short := errors.AsType[ledger.InsufficientFundsError](err); short {
			return 0, nil, errInsufficient
		}
		if err != nil {
			return 0, nil, err
		}
		txn, err := ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindStake, Prefix: ledger.PrefixBT, InitiatorID: player,
			Meta: map[string]any{"product": "sports"}, Legs: append(legs, ledger.Leg{WalletID: house, Amount: b.stake})})
		if err != nil {
			return 0, nil, err
		}
		row, err := q.InsertBet(ctx, InsertBetParams{Ref: txn.Ref, PlayerID: player, Mode: mode, Stake: int64(b.stake),
			PotentialReturn: int64(b.ret), StakeTxnID: txn.ID})
		if err != nil {
			return 0, nil, err
		}
		p := InsertLegsParams{BetID: row.ID}
		for _, l := range b.legs {
			p.OutcomeIds, p.Odds, p.Versions = append(p.OutcomeIds, l.OutcomeID), append(p.Odds, int32(l.OddsCenti)), append(p.Versions, l.PriceVersion)
		}
		if err = q.InsertLegs(ctx, p); err != nil {
			return 0, nil, err
		}
		if err = betEvent(ctx, tx, player, txn.Ref, "open"); err != nil {
			return 0, nil, err
		}
		out[i] = bet{Ref: txn.Ref, Mode: mode, Status: "open", StakeMillimes: b.stake, PotentialReturnMillimes: b.ret,
			PlacedAt: row.CreatedAt, Selections: b.legs}
	}
	return http.StatusCreated, map[string]any{"bets": out}, nil
}

// betEvent tells the player's live streams their bet is now status, once tx commits (realtime's "bet" event).
func betEvent(ctx context.Context, tx pgx.Tx, player int64, ref, status string) error {
	return realtime.Notify(ctx, tx, realtime.BetsTopic(player), realtime.Event{Name: "bet",
		Data: map[string]string{"ref": ref, "status": status}})
}

func liveDelay(b settings.Betting) time.Duration {
	if b.LiveDelaySeconds == nil {
		return defaultLiveDelay
	}
	return time.Duration(*b.LiveDelaySeconds) * time.Second
}

func (s *Service) wait(ctx context.Context, d time.Duration) error {
	if s.Wait != nil {
		return s.Wait(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
