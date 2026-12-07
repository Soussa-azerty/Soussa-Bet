package counter

import (
	"net/http"
	"time"

	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/cashout"
	"soussabet/backend/internal/office"
)

const latestRows = 10

// deskKinds names the ledger kinds of the moves made at the desk, as the counter screens call them.
var deskKinds = map[string]string{"top_up": "topUp", "withdrawal": "cashOut", "code_payout": "code"}

type drawerView struct {
	TakenMillimes    int64 `json:"takenMillimes"`
	PaidMillimes     int64 `json:"paidMillimes"`
	InDrawerMillimes int64 `json:"inDrawerMillimes"`
}

func viewDrawer(d cashout.Drawer) drawerView {
	return drawerView{int64(d.Taken), int64(d.Paid), int64(d.InDrawer())}
}

// dashboard is GET /api/office/counter: the counter's float, today's drawer, its latest moves at the desk and the
// cash-out codes waiting to be collected here (without their digits: only the player has them).
func (s *Service) dashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	q := New(s.Pool)
	float, err := q.Float(ctx, actor.AccountID)
	if err != nil {
		internal(w, err)
		return
	}
	drawer, err := cashout.DrawerOn(ctx, s.Pool, actor.AccountID, time.Now())
	if err != nil {
		internal(w, err)
		return
	}
	moves, err := q.Latest(ctx, LatestParams{CounterID: actor.AccountID, Lim: latestRows})
	if err != nil {
		internal(w, err)
		return
	}
	codes, err := q.WaitingCodes(ctx, actor.AccountID)
	if err != nil {
		internal(w, err)
		return
	}
	type move struct {
		Kind           string `json:"kind"`
		Ref            string `json:"ref"`
		At             string `json:"at"`
		PlayerID       string `json:"playerId"`
		PlayerName     string `json:"playerName"`
		AmountMillimes int64  `json:"amountMillimes"` // through the drawer: + cash in, − cash out
	}
	type waiting struct {
		Ref            string `json:"ref"`
		PlayerID       string `json:"playerId"`
		PlayerName     string `json:"playerName"`
		AmountMillimes int64  `json:"amountMillimes"`
		CreatedAt      string `json:"createdAt"`
		ExpiresAt      string `json:"expiresAt"`
	}
	latest, waitingCodes := make([]move, 0, len(moves)), make([]waiting, 0, len(codes))
	for _, m := range moves {
		latest = append(latest, move{deskKinds[m.Kind], m.Ref, m.CreatedAt.UTC().Format(timeFormat), m.PublicID, m.DisplayName, m.DrawerAmount})
	}
	for _, c := range codes {
		waitingCodes = append(waitingCodes, waiting{c.Ref, c.PublicID, c.DisplayName, c.Amount,
			c.CreatedAt.UTC().Format(timeFormat), c.ExpiresAt.UTC().Format(timeFormat)})
	}
	office.WriteJSON(w, map[string]any{"floatMillimes": float.Balance, "drawer": viewDrawer(drawer), "latest": latest, "waitingCodes": waitingCodes})
}
