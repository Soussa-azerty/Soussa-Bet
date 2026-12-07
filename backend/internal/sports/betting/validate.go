package betting

import (
	"context"
	"errors"
	"net/http"

	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/office"
	"soussabet/backend/internal/settings"
	"soussabet/backend/internal/sports"
)

const (
	modeSingles   = "singles"
	modeMultiple  = "multiple"
	maxSelections = 20
)

// slip is POST /api/bets's body: singles are one bet per selection at the same stake each (the frontend's rule), a
// multiple is one bet over all of them.
type slip struct {
	Mode             string         `json:"mode"`
	StakeMillimes    money.Millimes `json:"stakeMillimes"`
	AcceptHigherOdds bool           `json:"acceptHigherOdds"`
	Selections       []selection    `json:"selections"`
}

// selection is an outcome at a price: as the player saw it in a slip, as taken in a bet, as it now is in a refusal.
type selection struct {
	OutcomeID    int64           `json:"outcomeId"`
	OddsCenti    money.OddsCenti `json:"oddsCenti"`
	PriceVersion int64           `json:"priceVersion"`
}

// planned is a bet to place: its legs at the prices taken and its return.
type planned struct {
	legs  []selection
	stake money.Millimes
	ret   money.Millimes
}

var (
	errSuspended    = httpx.Problem{Status: http.StatusConflict, Code: "MARKET_SUSPENDED", Message: "Betting on this market is suspended for now."}
	errInsufficient = httpx.Problem{Status: http.StatusConflict, Code: "INSUFFICIENT_FUNDS", Message: "Not enough money for this stake.",
		Details: map[string]any{"wallet": "cash"}}
)

func limitReached(limit string) error {
	return httpx.Problem{Status: http.StatusConflict, Code: "LIMIT_REACHED", Message: "This bet is over the limit.",
		Details: map[string]any{"limit": limit}}
}

func validate(in slip) error {
	switch {
	case in.Mode != modeSingles && in.Mode != modeMultiple:
		return office.Invalid("mode", "common.validation.required")
	case in.StakeMillimes <= 0:
		return office.Invalid("stakeMillimes", "common.validation.amount")
	case len(in.Selections) == 0:
		return office.Invalid("selections", "common.validation.required")
	case len(in.Selections) > maxSelections:
		return office.Invalid("selections", "common.validation.range")
	}
	seen := map[int64]bool{}
	for _, s := range in.Selections {
		if seen[s.OutcomeID] {
			return office.Invalid("selections", "common.validation.range")
		}
		seen[s.OutcomeID] = true
	}
	return nil
}

// plan checks the slip against the markets as stored (open, not settled, the event not finished; a multiple takes one
// pick per event) and the prices as this instance has them, then the owner's limits. It returns the bets to place,
// and whether any selection is in play. Refusals are problems; nothing is written.
func (s *Service) plan(ctx context.Context, q *Queries, in slip, limits settings.Betting) ([]planned, bool, error) {
	if err := validate(in); err != nil {
		return nil, false, err
	}
	ids := make([]int64, len(in.Selections))
	for i, sel := range in.Selections {
		ids[i] = sel.OutcomeID
	}
	rows, err := q.Selections(ctx, ids)
	if err != nil {
		return nil, false, err
	}
	if len(rows) != len(ids) {
		return nil, false, office.Invalid("selections", "common.validation.range") // an outcome we don't have
	}
	live, events := false, map[int64]bool{}
	for _, r := range rows {
		if r.MarketStatus != "open" || r.SettledVersion != nil || r.EventStatus == "finished" || sports.KickedOff(r.EventStatus, r.StartTime, s.Now()) {
			return nil, false, errSuspended
		}
		live = live || r.EventStatus == "live"
		events[r.EventID] = true
	}
	if in.Mode == modeMultiple && len(events) != len(rows) {
		return nil, false, office.Invalid("selections", "common.validation.range")
	}
	legs, err := s.price(in)
	if err != nil {
		return nil, false, err
	}
	groups := [][]selection{legs}
	if in.Mode == modeSingles {
		groups = make([][]selection, len(legs))
		for i := range legs {
			groups[i] = legs[i : i+1]
		}
	}
	bets := make([]planned, len(groups))
	for i, g := range groups {
		odds := make([]money.OddsCenti, len(g))
		for j, l := range g {
			odds[j] = l.OddsCenti
		}
		ret, err := money.Return(in.StakeMillimes, odds)
		switch {
		case errors.Is(err, money.ErrOverflow):
			return nil, false, limitReached("MAX_PAYOUT")
		case err != nil:
			return nil, false, err
		case limits.MaxStake != nil && in.StakeMillimes > *limits.MaxStake:
			return nil, false, limitReached("MAX_STAKE")
		case limits.MaxPayout != nil && ret > *limits.MaxPayout:
			return nil, false, limitReached("MAX_PAYOUT")
		}
		bets[i] = planned{legs: g, stake: in.StakeMillimes, ret: ret}
	}
	return bets, live, nil
}

// price takes each selection at its price now: the odds the player saw (at the current version: ingestion republishes
// unchanged prices with new versions), or higher ones when they accept them. Lower odds, or higher ones they didn't
// accept, are PRICE_CHANGED with the new prices; a market the cache has closed is MARKET_SUSPENDED.
func (s *Service) price(in slip) ([]selection, error) {
	legs := make([]selection, len(in.Selections))
	var changed []selection
	for i, sel := range in.Selections {
		odds, version, open := s.Prices.Get(sel.OutcomeID)
		if !open {
			return nil, errSuspended
		}
		legs[i] = selection{OutcomeID: sel.OutcomeID, OddsCenti: odds, PriceVersion: version}
		if odds != sel.OddsCenti && (odds < sel.OddsCenti || !in.AcceptHigherOdds) {
			changed = append(changed, legs[i])
		}
	}
	if len(changed) > 0 {
		return nil, httpx.Problem{Status: http.StatusConflict, Code: "PRICE_CHANGED", Message: "The odds have changed.",
			Details: map[string]any{"prices": changed}}
	}
	return legs, nil
}
