//go:build integration

package wallet_test

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"soussabet/backend/internal/casino"
	"soussabet/backend/internal/casino/casinotest"
	"soussabet/backend/internal/casino/wallet"
	"soussabet/backend/internal/db/dbtest"
)

// TestEveryFailureIsReported: whichever query fails mid-call (a lost connection, a timeout), the wallet answers 500
// and nothing is half applied, so the aggregator's retry applies it whole. Each call runs with its 1st, 2nd, … query
// failing until it runs clean.
func TestEveryFailureIsReported(t *testing.T) {
	w := casinotest.NewWorld(t)
	ctx := context.Background()
	give(w, w.Yassine, "cash", 100_000)
	token := w.Launch(w.As(w.Yassine), "bulldog-bonanza")
	s := table{w: w, token: token, gameID: "fake-bulldog-bonanza"}
	lost := table{w: w, token: "no-such-session", gameID: s.gameID}
	pool, fault := dbtest.Faulty(t, w.Pool)
	w.Srv = w.Serve(w.Svc, &wallet.Service{Pool: pool, Aggregator: w.Agg, Provider: "fake", Dev: true, Now: w.Clock.Now})
	books := func() string {
		var s string
		if err := w.Pool.QueryRow(ctx, `SELECT (SELECT string_agg(id || ':' || balance, ',' ORDER BY id) FROM wallets)
			|| '|' || (SELECT count(*) FROM casino_wallet_txns) || '|' || (SELECT count(*) FROM ledger_txns)
			|| '|' || (SELECT coalesce(string_agg(stake || '/' || win || '/' || status, ',' ORDER BY id), '') FROM game_rounds)
			|| '|' || (SELECT count(*) FROM game_launches WHERE authenticated_at IS NOT NULL)`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	devPlay := func(outcome string) int {
		q := url.Values{"token": {token}, "outcome": {outcome}}
		req, _ := http.NewRequest(http.MethodPost, w.Srv.URL+"/api/dev/games/fake-bulldog-bonanza?"+q.Encode(), nil)
		req.Host = "localhost"
		req.Header.Set("Origin", "http://localhost")
		client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		resp, err := client.Do(req) //nolint:gosec // the test's own server
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	steps := []struct {
		name  string
		run   func() int
		want  int
		whole bool // a failure leaves the books as they were (the dev page's round is two calls, like a real game's)
	}{
		{"authenticate", func() int {
			return w.Hook(casino.Callback{Op: casino.OpAuthenticate, Token: token, GameID: s.gameID}).Status
		}, http.StatusOK, true},
		{"balance", func() int {
			return w.Hook(casino.Callback{Op: casino.OpBalance, Token: token, GameID: s.gameID}).Status
		}, http.StatusOK, true},
		{"debit", func() int { return s.debit("d-1", "r-1", 5_000).Status }, http.StatusOK, true},
		{"debit again", func() int { return s.debit("d-1", "r-1", 5_000).Status }, http.StatusOK, true},
		{"credit", func() int { return s.credit("c-1", "r-1", 2_000).Status }, http.StatusOK, true},
		{"another debit", func() int { return s.debit("d-2", "r-2", 5_000).Status }, http.StatusOK, true},
		{"its rollback", func() int { return s.rollback("rb-2", "d-2").Status }, http.StatusOK, true},
		{"another rollback of it", func() int { return s.rollback("rb-2b", "d-2").Status }, http.StatusOK, true},
		{"a rollback first", func() int { return s.rollback("rb-3", "d-3").Status }, http.StatusOK, true},
		{"a third debit", func() int { return s.debit("d-4", "r-4", 5_000).Status }, http.StatusOK, true},
		{"its rollback, no session", func() int { return lost.rollback("rb-4", "d-4").Status }, http.StatusOK, true},
		{"the dev page", func() int {
			return w.As(w.Yassine).Do(http.MethodGet, "/api/dev/games/fake-bulldog-bonanza?mode=real&token="+url.QueryEscape(token), nil, "").Status
		}, http.StatusOK, true},
		{"a dev round", func() int { return devPlay("win") }, http.StatusSeeOther, false},
	}
	for _, st := range steps {
		for n := 1; ; n++ {
			before := books()
			fault.FailAt(n)
			status := st.run()
			if !fault.Fired() {
				fault.FailAt(0)
				if status != st.want {
					t.Errorf("%s: %d, want %d", st.name, status, st.want)
				}
				break
			}
			fault.FailAt(0)
			if status != http.StatusInternalServerError {
				t.Errorf("%s with query %d failing: %d, want 500", st.name, n, status)
			}
			if after := books(); st.whole && after != before {
				t.Errorf("%s with query %d failing changed the books:\n%s\n%s", st.name, n, before, after)
			}
		}
	}
}
