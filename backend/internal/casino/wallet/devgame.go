package wallet

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"html/template"
	"net/http"
	"net/url"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/casino"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/money"
)

// devStake is what one round on the dev game page stakes; a win pays twice it.
const devStake money.Millimes = 1_000

// Routes registers the fake aggregator's game page on mux, the api's, when Dev is set (dev and staging; never in
// production): GET /api/dev/games/{id} is where the fake's launch URL sends the player's frame, POST plays a round.
// It runs the same wallet calls the fake would send, without the HTTP round trip.
func (s *Service) Routes(mux *http.ServeMux) {
	if s.Dev && s.Aggregator != nil {
		mux.HandleFunc("GET /api/dev/games/{id}", s.devPage)
		mux.HandleFunc("POST /api/dev/games/{id}", s.devPlay)
	}
}

var devTemplate = template.Must(template.New("game").Parse(`<!doctype html>
<html lang="{{.Lang}}"><head><meta charset="utf-8"><title>{{.Title}}</title></head>
<body style="font-family: sans-serif; padding: 16px">
<h1>{{.Title}}</h1>
<p>Fake aggregator. Balance: <strong>{{.Balance}}</strong></p>
<form method="post" action="{{.Win}}"><button>Stake {{.Stake}} and win</button></form>
<form method="post" action="{{.Lose}}"><button>Stake {{.Stake}} and lose</button></form>
</body></html>`))

// devPage shows the game: it authenticates the launch the first time (as a real game does when it loads) and shows
// the balance, the play money for a demo launch (which is real mode at the fake).
func (s *Service) devPage(w http.ResponseWriter, r *http.Request) {
	ctx, q := r.Context(), r.URL.Query()
	id := r.PathValue("id")
	title, err := New(s.Pool).GameTitle(ctx, GameTitleParams{Provider: s.Provider, GameID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteProblem(w, http.StatusNotFound, "NOT_FOUND", "Not found.", nil)
		return
	}
	if err != nil {
		internal(w, r, err)
		return
	}
	data := map[string]any{"Title": title, "Lang": q.Get("lang"), "Stake": money.Format(devStake, "en")}
	// No body: the api only takes JSON bodies from its pages (CSRF); the choice rides in the query, as on the dev pay page.
	for key, outcome := range map[string]string{"Win": "win", "Lose": "lose"} {
		data[key] = template.URL("?" + url.Values{"outcome": {outcome}, "token": {q.Get("token")}}.Encode()) //nolint:gosec // built by url.Values
	}
	a, err := s.devBalance(ctx, id, q.Get("token"))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	data["Balance"] = money.Format(a.BalanceMillimes, "en")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = devTemplate.Execute(w, data)
}

// devBalance reads the balance, authenticating the launch token first if the game hasn't yet (its first load).
func (s *Service) devBalance(ctx context.Context, game, token string) (answer, error) {
	c := casino.Callback{Op: casino.OpBalance, Token: token, GameID: game}
	a, err := s.balance(ctx, c)
	if errors.Is(err, errNoSession) {
		c.Op = casino.OpAuthenticate
		a, err = s.authenticate(ctx, c)
	}
	if errors.Is(err, errNoSession) {
		err = errToken
	}
	return a, err
}

// devPlay plays one round (a debit, then its credit: twice the stake, or 0) and goes back to the page. The token
// and the outcome ride in the query.
func (s *Service) devPlay(w http.ResponseWriter, r *http.Request) {
	ctx, id := r.Context(), r.PathValue("id")
	token, outcome := r.URL.Query().Get("token"), r.URL.Query().Get("outcome")
	win := map[string]money.Millimes{"win": 2 * devStake, "lose": 0}
	prize, ok := win[outcome]
	if !ok {
		httpx.WriteProblem(w, http.StatusBadRequest, "VALIDATION", "Win or lose.", nil)
		return
	}
	if err := s.Round(ctx, token, id, devStake, prize); err != nil {
		writeErr(w, r, err)
		return
	}
	back := url.Values{"mode": {casino.ModeReal}, "token": {token}}
	http.Redirect(w, r, "/api/dev/games/"+url.PathEscape(id)+"?"+back.Encode(), http.StatusSeeOther)
}

// Round plays one round of game for the player of an authenticated launch token, through the wallet calls the
// aggregator sends: a debit of stake, then its credit of prize (0 for a loss). The dev game page and the demo seed
// play with it; a refusal is an httpx.Problem.
func (s *Service) Round(ctx context.Context, token, game string, stake, prize money.Millimes) error {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	round := "dev-" + hex.EncodeToString(b)
	if _, err := s.apply(ctx, casino.Callback{Op: casino.OpDebit, Token: token, TxnID: round + "-d", RoundID: round, GameID: game, Amount: stake}); err != nil {
		return err
	}
	_, err := s.apply(ctx, casino.Callback{Op: casino.OpCredit, Token: token, TxnID: round + "-c", RoundID: round, GameID: game, Amount: prize})
	return err
}

func writeErr(w http.ResponseWriter, r *http.Request, err error) {
	if p, ok := errors.AsType[httpx.Problem](err); ok {
		httpx.WriteProblem(w, p.Status, p.Code, p.Message, p.Details)
		return
	}
	internal(w, r, err)
}
