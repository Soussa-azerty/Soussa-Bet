package betting

import (
	"context"
	"errors"
	"math"
	"math/big"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/idem"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/maxwin"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/office"
	"soussabet/backend/internal/promos"
	"soussabet/backend/internal/settings"
	"soussabet/backend/internal/sports"
)

// pageSize is how many bets GET /api/bets answers at a time.
const pageSize = 20

var (
	errNotFound = httpx.Problem{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Not found."}
	errSettled  = httpx.Problem{Status: http.StatusConflict, Code: "BET_SETTLED", Message: "This bet is already settled."}
)

type score struct {
	Home int32 `json:"home"`
	Away int32 `json:"away"`
}

type legMarket struct {
	ID         int64  `json:"id"`
	Type       string `json:"type"`
	Specifiers string `json:"specifiers"`
}

type legEvent struct {
	ID        int64     `json:"id"`
	Sport     string    `json:"sport"`
	Home      string    `json:"home"`
	Away      string    `json:"away"`
	StartTime time.Time `json:"startTime"`
	Status    string    `json:"status"`
	Score     *score    `json:"score,omitempty"`
}

// legView is a bet's selection as the player's list shows it.
type legView struct {
	selection
	Name   string    `json:"name"`
	Result string    `json:"result,omitempty"` // won, lost or void, once its market has a result
	Market legMarket `json:"market"`
	Event  legEvent  `json:"event"`
}

// betView is a bet in the player's list: what it paid once settled, its cash-out offer while it stands.
type betView struct {
	Ref                     string          `json:"ref"`
	Mode                    string          `json:"mode"`
	Status                  string          `json:"status"`
	StakeMillimes           money.Millimes  `json:"stakeMillimes"`
	PotentialReturnMillimes money.Millimes  `json:"potentialReturnMillimes"`
	PaidMillimes            money.Millimes  `json:"paidMillimes"`
	UnpaidMillimes          money.Millimes  `json:"unpaidMillimes"` // a won bet's return over the monthly maximum, not paid
	PlacedAt                time.Time       `json:"placedAt"`
	SettledAt               *time.Time      `json:"settledAt,omitempty"`
	CashOutMillimes         *money.Millimes `json:"cashOutMillimes,omitempty"`
	Selections              []legView       `json:"selections"`
}

// list answers GET /api/bets?status=open|settled&cursor (the player): their bets, newest first, 20 at a time.
func (s *Service) list(w http.ResponseWriter, r *http.Request) {
	in := r.URL.Query()
	status := in.Get("status")
	if status != "" && status != "open" && status != "settled" {
		office.Reply(w, 0, nil, office.Invalid("status", "common.validation.range"))
		return
	}
	beforeAt, beforeID := time.Unix(1<<40, 0), int64(math.MaxInt64)
	if c := in.Get("cursor"); c != "" {
		at, id, ok := sports.ParseCursor(c)
		if !ok {
			office.Reply(w, 0, nil, office.Invalid("cursor", "common.validation.cursor"))
			return
		}
		beforeAt, beforeID = at, id
	}
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	q := New(s.Pool)
	rows, err := q.MyBets(ctx, MyBetsParams{PlayerID: actor.AccountID, Status: status, BeforeAt: beforeAt, BeforeID: beforeID,
		PageSize: pageSize + 1})
	if err != nil {
		office.Reply(w, 0, nil, err)
		return
	}
	out := struct {
		Bets       []betView `json:"bets"`
		NextCursor string    `json:"nextCursor,omitempty"`
	}{Bets: []betView{}}
	if len(rows) > pageSize {
		rows = rows[:pageSize]
		out.NextCursor = sports.Cursor(rows[pageSize-1].CreatedAt, rows[pageSize-1].ID)
	}
	ids := make([]int64, len(rows))
	for i, b := range rows {
		ids[i] = b.ID
	}
	legs, err := q.BetLegs(ctx, ids)
	if err != nil {
		office.Reply(w, 0, nil, err)
		return
	}
	set, err := settings.Get(ctx, s.Pool)
	if err != nil {
		office.Reply(w, 0, nil, err)
		return
	}
	byBet := map[int64][]BetLegsRow{}
	for _, l := range legs {
		byBet[l.BetID] = append(byBet[l.BetID], l)
	}
	for _, b := range rows {
		v := betView{Ref: b.Ref, Mode: b.Mode, Status: b.Status, StakeMillimes: money.Millimes(b.Stake),
			PotentialReturnMillimes: money.Millimes(b.PotentialReturn), PaidMillimes: money.Millimes(b.Paid), UnpaidMillimes: money.Millimes(b.Unpaid),
			PlacedAt: b.CreatedAt, SettledAt: b.SettledAt, Selections: make([]legView, len(byBet[b.ID]))}
		for i, l := range byBet[b.ID] {
			v.Selections[i] = legView{selection: selection{OutcomeID: l.OutcomeID, OddsCenti: money.OddsCenti(l.OddsCenti),
				PriceVersion: l.PriceVersion}, Name: l.Name, Market: legMarket{ID: l.MarketID, Type: l.Type, Specifiers: l.Specifiers},
				Event: legEvent{ID: l.EventID, Sport: l.Sport, Home: l.Home, Away: l.Away, StartTime: l.StartTime, Status: l.EventStatus}}
			if l.Result != nil {
				v.Selections[i].Result = *l.Result
			}
			if l.ScoreHome != nil && l.ScoreAway != nil {
				v.Selections[i].Event.Score = &score{*l.ScoreHome, *l.ScoreAway}
			}
		}
		if b.Status == "open" {
			if value, ok := s.offer(b.Stake, byBet[b.ID], margin(set.Betting)); ok {
				v.CashOutMillimes = &value
			}
		}
		out.Bets = append(out.Bets, v)
	}
	office.WriteJSON(w, out)
}

// margin is the owner's cash-out margin; unset (a placeholder until O13), none.
func margin(b settings.Betting) int {
	if b.CashOutMarginBP == nil {
		return 0
	}
	return *b.CashOutMarginBP
}

// offer is an open bet's cash-out value now, from its legs as stored and this instance's prices: a leg without a
// result needs its market open (in the database and the cache) and unsettled, and its event not finished.
func (s *Service) offer(stake int64, legs []BetLegsRow, marginBP int) (money.Millimes, bool) {
	cl := make([]cashLeg, len(legs))
	for i, l := range legs {
		cl[i].placed = money.OddsCenti(l.OddsCenti)
		if l.Result != nil {
			cl[i].result = *l.Result
			continue
		}
		odds, _, open := s.Prices.Get(l.OutcomeID)
		cl[i].current = odds
		cl[i].open = open && l.MarketStatus == "open" && l.SettledVersion == nil && l.EventStatus != "finished" &&
			!sports.KickedOff(l.EventStatus, l.StartTime, s.Now())
	}
	return cashOutValue(money.Millimes(stake), cl, marginBP)
}

// cashOut answers POST /api/bets/{ref}/cash-out {expectedMillimes} (the player): pays the bet's cash-out value, once,
// if it's still what the player saw. A bet with a leg in play waits the in-play delay first and is checked again.
func (s *Service) cashOut(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ExpectedMillimes money.Millimes `json:"expectedMillimes"`
	}
	if !office.ReadJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	req, _ := idem.FromContext(ctx)
	if status, body, ok, err := idem.Answered(ctx, s.Pool, actor.AccountID, req.Key, req.Hash); ok || err != nil {
		office.Reply(w, status, body, err)
		return
	}
	ref := r.PathValue("ref")
	set, err := settings.Get(ctx, s.Pool)
	if err != nil {
		office.Reply(w, 0, nil, err)
		return
	}
	q := New(s.Pool)
	bet, err := q.BetByRef(ctx, BetByRefParams{Ref: ref, PlayerID: actor.AccountID})
	if errors.Is(err, pgx.ErrNoRows) {
		err = errNotFound
	}
	if err != nil {
		office.Reply(w, 0, nil, err)
		return
	}
	_, live, err := s.quote(ctx, q, bet, in.ExpectedMillimes, margin(set.Betting))
	if err != nil {
		office.Reply(w, 0, nil, err)
		return
	}
	if live {
		if err := s.wait(ctx, liveDelay(set.Betting)); err != nil {
			return // the player has gone; nothing was paid
		}
	}
	office.InTx(w, r, s.Pool, func(tx pgx.Tx) (int, any, error) {
		return s.cashOutIn(ctx, tx, actor.AccountID, ref, in.ExpectedMillimes, margin(set.Betting))
	})
}

// quote checks a cash-out of bet at expected: still open (else BET_SETTLED), on offer (MARKET_SUSPENDED) and at that
// value (PRICE_CHANGED with the value now). It also says whether a leg still to be decided is in play.
func (s *Service) quote(ctx context.Context, q *Queries, bet BetByRefRow, expected money.Millimes, marginBP int) (money.Millimes, bool, error) {
	if bet.Status != "open" {
		return 0, false, errSettled
	}
	legs, err := q.BetLegs(ctx, []int64{bet.ID})
	if err != nil {
		return 0, false, err
	}
	value, ok := s.offer(bet.Stake, legs, marginBP)
	if !ok {
		return 0, false, errSuspended
	}
	if value != expected {
		return 0, false, httpx.Problem{Status: http.StatusConflict, Code: "PRICE_CHANGED", Message: "The cash-out value has changed.",
			Details: map[string]any{"cashOutMillimes": value}}
	}
	live := false
	for _, l := range legs {
		live = live || (l.Result == nil && l.EventStatus == "live")
	}
	return value, live, nil
}

// cashOutIn pays the cash-out: the bet's markets, then the player's row, then the bet, then wallets (the lock order
// of bets and settlement). The value is checked again under those locks, then paid house to player (split by the
// stake's cash and bonus, the cash part debt first) as kind win, and the bet settles as cashed out.
func (s *Service) cashOutIn(ctx context.Context, tx pgx.Tx, player int64, ref string, expected money.Millimes, marginBP int) (int, any, error) {
	q := New(tx)
	markets, err := q.LockBetMarkets(ctx, LockBetMarketsParams{Ref: ref, PlayerID: player})
	if err != nil {
		return 0, nil, err
	}
	if len(markets) == 0 {
		return 0, nil, errNotFound
	}
	if err = q.LockPlayer(ctx, player); err != nil {
		return 0, nil, err
	}
	bet, err := q.LockBet(ctx, LockBetParams{Ref: ref, PlayerID: player})
	if err != nil {
		return 0, nil, err
	}
	value, _, err := s.quote(ctx, q, BetByRefRow(bet), expected, marginBP)
	if err != nil {
		return 0, nil, err
	}
	now := s.Now()
	left, err := maxwin.Left(ctx, tx, player, now)
	if err != nil {
		return 0, nil, err
	}
	if value > left {
		return 0, nil, maxwin.Over(left)
	}
	if _, err = maxwin.Pay(ctx, tx, player, value, now); err != nil {
		return 0, nil, err
	}
	month := maxwin.Month(now)
	pw, err := ledger.PlayerWalletsOf(ctx, tx, player)
	if err != nil {
		return 0, nil, err
	}
	house, err := q.HouseWallet(ctx)
	if err != nil {
		return 0, nil, err
	}
	// Split by what the stake took from cash and from bonus. An open bet's stake doesn't count toward a bonus's
	// wagering yet, and a cashed-out one never will (the user's M12 rulings; settlement counts won and lost bets).
	legs, err := promos.PaybackLegs(ctx, tx, player, pw, []int64{bet.StakeTxnID}, 0, value)
	if err != nil {
		return 0, nil, err
	}
	if _, err = ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindWin, Prefix: ledger.PrefixBT, InitiatorID: player,
		Meta: map[string]any{"product": "sports", "bet": ref, "cashOut": true},
		Legs: append(legs, ledger.Leg{WalletID: house, Amount: -value})}); err != nil {
		return 0, nil, err
	}
	if err = q.CashOut(ctx, CashOutParams{Paid: int64(value), PaidMonth: &month, ID: bet.ID}); err != nil {
		return 0, nil, err
	}
	if err = betEvent(ctx, tx, player, ref, "cashed_out"); err != nil {
		return 0, nil, err
	}
	return http.StatusOK, map[string]any{"ref": ref, "status": "cashed_out", "paidMillimes": value}, nil
}

// cashLeg is a bet's selection as cash-out sees it: the odds it was taken at, its outcome's result ("" while there is
// none) and, without a result, its price now and whether its market takes bets.
type cashLeg struct {
	placed  money.OddsCenti
	result  string
	current money.OddsCenti
	open    bool
}

// cashOutValue is what an open bet pays if cashed out now (spec §5.12): ⌊stake × Π placed odds ÷ Π current odds ×
// (10000 − margin) ÷ 10000⌋, floored once over the whole fraction. A won leg is at 1.00 now; a void one is 1.00 on both
// sides. Nothing is offered once a leg lost, while a leg without a result has its market closed, or when the value
// comes to nothing.
func cashOutValue(stake money.Millimes, legs []cashLeg, marginBP int) (money.Millimes, bool) {
	num := big.NewInt(int64(stake))
	num.Mul(num, big.NewInt(int64(10_000-marginBP)))
	den := big.NewInt(10_000)
	for _, l := range legs {
		placed, current := int64(l.placed), int64(l.current)
		switch l.result {
		case "lost":
			return 0, false
		case "won":
			current = 100
		case "void":
			placed, current = 100, 100
		default:
			if !l.open {
				return 0, false
			}
		}
		num.Mul(num, big.NewInt(placed))
		den.Mul(den, big.NewInt(current))
	}
	v := num.Quo(num, den)
	if v.Sign() <= 0 || !v.IsInt64() {
		return 0, false
	}
	return money.Millimes(v.Int64()), true
}
