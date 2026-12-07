package reports

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/tunis"
)

// Service serves the report routes.
type Service struct {
	Pool *pgxpool.Pool
}

// Routes registers the report routes on the shared API mux (auth.Service.Handler wraps it). Each report covers the
// actor's subtree: the owner's network, a super admin's region, a counter's players.
func (s *Service) Routes(mux *http.ServeMux) {
	staff := auth.RequireRole(accounts.Owner, accounts.SuperAdmin, accounts.Admin)
	mux.Handle("GET /api/office/overview", staff(http.HandlerFunc(s.overview)))
	mux.Handle("GET /api/office/reports/gaming", staff(http.HandlerFunc(s.gaming)))
	mux.Handle("GET /api/office/reports/transfers", staff(http.HandlerFunc(s.transfers)))
	mux.Handle("GET /api/office/reports/counter-games", auth.RequireRole(accounts.Admin)(http.HandlerFunc(s.counterGames)))
	mux.Handle("GET /api/office/reports/games/{game}", staff(http.HandlerFunc(s.game)))
}

// period reads ?from&to, Tunis days with both included; today when absent.
type period struct {
	from, to       tunis.Day
	fromDay, toDay time.Time // for date columns
	startAt, endAt time.Time // [start, end) for timestamps
}

func readPeriod(w http.ResponseWriter, r *http.Request) (period, bool) {
	today := tunis.DayOf(time.Now())
	p := period{from: today, to: today}
	for name, d := range map[string]*tunis.Day{"from": &p.from, "to": &p.to} {
		if v := r.URL.Query().Get(name); v != "" {
			t, err := time.Parse(time.DateOnly, v)
			if err != nil {
				httpx.WriteProblem(w, http.StatusBadRequest, "VALIDATION", "Check the highlighted fields.", map[string]any{"fields": map[string]string{name: "common.validation.date"}})
				return p, false
			}
			*d = tunis.Day{Year: t.Year(), Month: t.Month(), Day: t.Day()}
		}
	}
	p.startAt, _ = tunis.Bounds(p.from)
	_, p.endAt = tunis.Bounds(p.to)
	if !p.startAt.Before(p.endAt) {
		httpx.WriteProblem(w, http.StatusBadRequest, "VALIDATION", "Check the highlighted fields.", map[string]any{"fields": map[string]string{"to": "common.validation.period"}})
		return p, false
	}
	p.fromDay = time.Date(p.from.Year, p.from.Month, p.from.Day, 0, 0, 0, 0, time.UTC)
	p.toDay = time.Date(p.to.Year, p.to.Month, p.to.Day, 0, 0, 0, 0, time.UTC)
	return p, true
}

type sums struct {
	TopUpsMillimes      int64 `json:"topUpsMillimes"`
	DepositsMillimes    int64 `json:"depositsMillimes"`
	WithdrawalsMillimes int64 `json:"withdrawalsMillimes"`
	CashOutsMillimes    int64 `json:"cashOutsMillimes"`
	StakesMillimes      int64 `json:"stakesMillimes"`
	WinsMillimes        int64 `json:"winsMillimes"`
	GGRMillimes         int64 `json:"ggrMillimes"`
	CashbackMillimes    int64 `json:"cashbackMillimes"`
	PlayersActive       int64 `json:"playersActive"`
}

func writeJSON(w http.ResponseWriter, v any) {
	out, err := json.Marshal(v)
	if err != nil {
		internal(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(out)
}

func internal(w http.ResponseWriter, err error) {
	slog.Error("reports", "error", err.Error())
	httpx.WriteProblem(w, http.StatusInternalServerError, "INTERNAL", "Something went wrong. Please try again.", nil)
}

// overview is GET /api/office/overview: the actor's balance, who is below it, open funds requests, today's totals,
// and what the accounts below hold now.
func (s *Service) overview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	d := tunis.DayOf(time.Now())
	today := time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC)
	q := New(s.Pool)
	balance, err := q.OwnBalance(ctx, &actor.AccountID)
	if err != nil {
		internal(w, err)
		return
	}
	counts, err := q.Counts(ctx, actor.AccountID)
	if err != nil {
		internal(w, err)
		return
	}
	open, err := q.OpenRequests(ctx, actor.AccountID)
	if err != nil {
		internal(w, err)
		return
	}
	t, err := q.Totals(ctx, TotalsParams{ActorID: actor.AccountID, FromDay: today, ToDay: today})
	if err != nil {
		internal(w, err)
		return
	}
	h, err := q.Holdings(ctx, actor.AccountID)
	if err != nil {
		internal(w, err)
		return
	}
	writeJSON(w, map[string]any{"balanceMillimes": balance, "superAdmins": counts.SuperAdmins, "admins": counts.Admins, "players": counts.Players,
		"openRequests": open, "today": sums{t.TopUps, t.Deposits, t.Withdrawals, t.CashOuts, t.Stakes, t.Wins, t.Ggr, t.Cashback, t.PlayersActive},
		"holdings": map[string]int64{"superAdminsMillimes": h.SuperAdmins, "adminsMillimes": h.Admins, "playersMillimes": h.Players}})
}

// gaming is GET /api/office/reports/gaming?from&to: totals for the period and one row per account directly below.
func (s *Service) gaming(w http.ResponseWriter, r *http.Request) {
	p, ok := readPeriod(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	q := New(s.Pool)
	t, err := q.Totals(ctx, TotalsParams{ActorID: actor.AccountID, FromDay: p.fromDay, ToDay: p.toDay})
	if err != nil {
		internal(w, err)
		return
	}
	rows, err := q.TotalsByChild(ctx, TotalsByChildParams{ActorID: actor.AccountID, FromDay: p.fromDay, ToDay: p.toDay})
	if err != nil {
		internal(w, err)
		return
	}
	type row struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		sums
	}
	list := make([]row, 0, len(rows))
	for _, c := range rows {
		list = append(list, row{c.PublicID, c.DisplayName, sums{c.TopUps, c.Deposits, c.Withdrawals, c.CashOuts, c.Stakes, c.Wins, c.Ggr, c.Cashback, c.PlayersActive}})
	}
	split := TotalsParams{ActorID: actor.AccountID, FromDay: p.fromDay, ToDay: p.toDay}
	products, err := q.ProductTotals(ctx, ProductTotalsParams(split))
	if err != nil {
		internal(w, err)
		return
	}
	games, err := q.GameTotals(ctx, GameTotalsParams(split))
	if err != nil {
		internal(w, err)
		return
	}
	daily, err := q.DailyTotals(ctx, DailyTotalsParams(split))
	if err != nil {
		internal(w, err)
		return
	}
	// Every product, in the screens' order, so a product nobody played shows 0.
	byProduct := map[string]play{}
	for _, x := range products {
		byProduct[x.Product] = play{x.Stakes, x.Wins, x.Ggr, x.Rounds}
	}
	type productRow struct {
		Product string `json:"product"`
		play
	}
	productList := make([]productRow, 0, len(productOrder))
	for _, name := range productOrder {
		productList = append(productList, productRow{name, byProduct[name]})
	}
	type gameRow struct {
		Product string `json:"product"`
		Game    string `json:"game"`
		Title   string `json:"title"`
		play
	}
	gameList := make([]gameRow, 0, len(games))
	for _, g := range games {
		gameList = append(gameList, gameRow{g.Product, g.Game, g.Title, play{g.Stakes, g.Wins, g.Ggr, g.Rounds}})
	}
	writeJSON(w, map[string]any{"from": p.from.String(), "to": p.to.String(), "rows": list,
		"totals":   sums{t.TopUps, t.Deposits, t.Withdrawals, t.CashOuts, t.Stakes, t.Wins, t.Ggr, t.Cashback, t.PlayersActive},
		"products": productList, "games": gameList, "series": trend(p, daily)})
}

// productOrder is the products the reports split play into (piece 6): the jackpot's prizes apart from any game.
var productOrder = []string{"sports", "casino", "liveCasino", "jackpot"}

// play is stakes, wins, their difference (GGR) and the rounds or bets staked, in millimes.
type play struct {
	StakesMillimes int64 `json:"stakesMillimes"`
	WinsMillimes   int64 `json:"winsMillimes"`
	GGRMillimes    int64 `json:"ggrMillimes"`
	Rounds         int64 `json:"rounds"`
}

// trendDays: up to this many days the trend has a point per day, past it one per month.
const trendDays = 92

type point struct {
	Date           string `json:"date"` // 2026-11-29, or 2026-11 per month
	StakesMillimes int64  `json:"stakesMillimes"`
	WinsMillimes   int64  `json:"winsMillimes"`
	GGRMillimes    int64  `json:"ggrMillimes"`
}

// trend is the gaming report's series: every day (or month) of the period, played or not.
func trend(p period, daily []DailyTotalsRow) map[string]any {
	monthly := p.toDay.Sub(p.fromDay) >= trendDays*24*time.Hour
	key := func(d time.Time) string {
		if monthly {
			return d.Format("2006-01")
		}
		return d.Format(time.DateOnly)
	}
	sums := map[string]point{}
	for _, x := range daily {
		k := key(x.BusinessDate)
		s := sums[k]
		s.StakesMillimes, s.WinsMillimes, s.GGRMillimes = s.StakesMillimes+x.Stakes, s.WinsMillimes+x.Wins, s.GGRMillimes+x.Ggr
		sums[k] = s
	}
	points := []point{}
	for d := p.fromDay; !d.After(p.toDay); {
		pt := sums[key(d)]
		pt.Date = key(d)
		points = append(points, pt)
		if monthly {
			d = time.Date(d.Year(), d.Month()+1, 1, 0, 0, 0, 0, time.UTC)
		} else {
			d = d.AddDate(0, 0, 1)
		}
	}
	unit := "day"
	if monthly {
		unit = "month"
	}
	return map[string]any{"unit": unit, "points": points}
}

// game is GET /api/office/reports/games/{game}?from&to (staff): one game's play over the actor's subtree, its totals,
// its days (newest first) and one row per account directly below; 404 for a slug no game has.
func (s *Service) game(w http.ResponseWriter, r *http.Request) {
	p, ok := readPeriod(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	slug := r.PathValue("game")
	q := New(s.Pool)
	title, err := q.GameTitle(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteProblem(w, http.StatusNotFound, "NOT_FOUND", "Not found.", nil)
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	days, err := q.GameDays(ctx, GameDaysParams{ActorID: actor.AccountID, Game: slug, FromDay: p.fromDay, ToDay: p.toDay})
	if err != nil {
		internal(w, err)
		return
	}
	children, err := q.GameByChild(ctx, GameByChildParams{Game: slug, FromDay: p.fromDay, ToDay: p.toDay, ActorID: actor.AccountID})
	if err != nil {
		internal(w, err)
		return
	}
	type dayRow struct {
		Date string `json:"date"`
		play
	}
	type childRow struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		play
	}
	var total play
	dayList := make([]dayRow, 0, len(days))
	for _, d := range days {
		total = play{total.StakesMillimes + d.Stakes, total.WinsMillimes + d.Wins, total.GGRMillimes + d.Ggr, total.Rounds + d.Rounds}
		dayList = append(dayList, dayRow{d.BusinessDate.Format(time.DateOnly), play{d.Stakes, d.Wins, d.Ggr, d.Rounds}})
	}
	rows := make([]childRow, 0, len(children))
	for _, c := range children {
		rows = append(rows, childRow{c.PublicID, c.DisplayName, play{c.Stakes, c.Wins, c.Ggr, c.Rounds}})
	}
	writeJSON(w, map[string]any{"from": p.from.String(), "to": p.to.String(), "game": slug, "title": title,
		"totals": total, "days": dayList, "rows": rows})
}

// transfers is GET /api/office/reports/transfers?from&to: per account directly below, what it received, what was
// taken back and what it sent on down, and its balance now. A counter (whose players hold no float) gets its own
// float's totals instead: received, taken back, topped up and paid out at the desk.
func (s *Service) transfers(w http.ResponseWriter, r *http.Request) {
	p, ok := readPeriod(w, r)
	if !ok {
		return
	}
	actor, _ := auth.ActorFrom(r.Context())
	if actor.Role == accounts.Admin {
		c, err := New(s.Pool).CounterTransfers(r.Context(), CounterTransfersParams{CounterID: actor.AccountID, FromAt: p.startAt, ToAt: p.endAt})
		if err != nil {
			internal(w, err)
			return
		}
		writeJSON(w, map[string]any{"from": p.from.String(), "to": p.to.String(), "rows": []any{}, "counter": map[string]int64{
			"receivedMillimes": c.Received, "takenBackMillimes": c.TakenBack, "topUpsMillimes": c.TopUps, "cashOutsMillimes": c.CashOuts}})
		return
	}
	rows, err := New(s.Pool).TransfersByChild(r.Context(), TransfersByChildParams{ActorID: actor.AccountID, FromAt: p.startAt, ToAt: p.endAt})
	if err != nil {
		internal(w, err)
		return
	}
	list := make([]map[string]any, 0, len(rows))
	for _, c := range rows {
		list = append(list, map[string]any{"id": c.PublicID, "name": c.DisplayName, "balanceMillimes": c.Balance,
			"sentMillimes": c.Received, "takenBackMillimes": c.TakenBack, "sentDownMillimes": c.SentDown})
	}
	writeJSON(w, map[string]any{"from": p.from.String(), "to": p.to.String(), "rows": list})
}

// counterGames is GET /api/office/reports/counter-games?from&to (admin): the counter's players, day by day.
func (s *Service) counterGames(w http.ResponseWriter, r *http.Request) {
	p, ok := readPeriod(w, r)
	if !ok {
		return
	}
	actor, _ := auth.ActorFrom(r.Context())
	rows, err := New(s.Pool).CounterDays(r.Context(), CounterDaysParams{ActorID: actor.AccountID, FromDay: p.fromDay, ToDay: p.toDay})
	if err != nil {
		internal(w, err)
		return
	}
	list := make([]map[string]any, 0, len(rows))
	for _, d := range rows {
		list = append(list, map[string]any{"date": d.BusinessDate.Format(time.DateOnly), "stakesMillimes": d.Stakes, "winsMillimes": d.Wins,
			"ggrMillimes": d.Ggr, "topUpsMillimes": d.TopUps, "cashOutsMillimes": d.CashOuts, "playersActive": d.PlayersActive})
	}
	writeJSON(w, map[string]any{"from": p.from.String(), "to": p.to.String(), "days": list})
}

// ReadPeriod is readPeriod for other packages' lists: [start, end) of the Tunis days ?from&to (today when absent);
// false when it has answered 400.
func ReadPeriod(w http.ResponseWriter, r *http.Request) (start, end time.Time, ok bool) {
	p, ok := readPeriod(w, r)
	return p.startAt, p.endAt, ok
}
