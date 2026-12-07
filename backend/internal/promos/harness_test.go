//go:build integration

package promos_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/config"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/promos"
	"soussabet/backend/internal/settings"
)

// world is a fresh database with one counter and its player Yassine, who chose the sports welcome offer at sign-up;
// the welcome offers' terms are 100 % of the deposit, at most 50.000, from 10.000, to be staked twice.
type world struct {
	t      *testing.T
	pool   *pgxpool.Pool
	super  *pgxpool.Pool
	owner  accounts.Account
	admin  accounts.Account
	player accounts.Account
	house  int64
}

var terms = settings.BonusTerms{MatchBP: 10_000, MaxMillimes: 50_000, MinDepositMillimes: 10_000, WageringX: 2}

func newWorld(t *testing.T) *world {
	t.Helper()
	super := dbtest.New(t)
	w := &world{t: t, pool: dbtest.AsApp(t, super), super: super}
	w.tx(func(ctx context.Context, tx pgx.Tx) error {
		var err error
		mk := func(dst *accounts.Account, parent accounts.Account, role accounts.Role, name string) {
			if err == nil {
				*dst, err = accounts.Create(ctx, tx, accounts.CreateInput{ParentID: parent.ID, Role: role, DisplayName: name, CreatedBy: parent.ID})
			}
		}
		var sa accounts.Account
		mk(&w.owner, accounts.Account{}, accounts.Owner, "Owner")
		mk(&sa, w.owner, accounts.SuperAdmin, "Tunis North")
		mk(&w.admin, sa, accounts.Admin, "Ariana Soghra")
		mk(&w.player, w.admin, accounts.Player, "Yassine Mansouri")
		if err != nil {
			return err
		}
		if err = tx.QueryRow(ctx, `SELECT id FROM wallets WHERE kind = 'house'`).Scan(&w.house); err != nil {
			return err
		}
		w.setTerms(ctx, tx, map[string]settings.BonusTerms{"welcome": terms, "casinoWelcome": terms})
		return nil
	})
	w.exec(`UPDATE players SET welcome_offer = 'sports' WHERE account_id = $1`, w.player.ID)
	w.exec(`UPDATE promotions SET enabled = true`) // 0021 switched the offers off; the engine is tested with them on
	return w
}

func (w *world) setTerms(ctx context.Context, tx pgx.Tx, t map[string]settings.BonusTerms) {
	w.t.Helper()
	s, err := settings.Get(ctx, tx)
	if err == nil {
		s.Promos.Terms = t
		_, err = settings.Update(ctx, tx, w.owner.ID, netip.MustParseAddr("196.203.1.14"), s)
	}
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) tx(fn func(context.Context, pgx.Tx) error) {
	w.t.Helper()
	if err := w.try(fn); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) try(fn func(context.Context, pgx.Tx) error) error {
	ctx := context.Background()
	return db.WithTx(ctx, w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error { return fn(ctx, tx) })
}

func (w *world) exec(sql string, args ...any) {
	w.t.Helper()
	if _, err := w.super.Exec(context.Background(), sql, args...); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) num(sql string, args ...any) int64 {
	w.t.Helper()
	var v int64
	if err := w.super.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		w.t.Fatal(err)
	}
	return v
}

// move posts player legs against the house as kind (a top-up, a stake, a win) and returns the transaction.
func (w *world) move(kind ledger.Kind, legs func(context.Context, pgx.Tx, ledger.PlayerWallets) ([]ledger.Leg, error), after func(context.Context, pgx.Tx, int64) error) int64 {
	w.t.Helper()
	var id int64
	w.tx(func(ctx context.Context, tx pgx.Tx) error {
		pw, err := ledger.PlayerWalletsOf(ctx, tx, w.player.ID)
		if err != nil {
			return err
		}
		ls, err := legs(ctx, tx, pw)
		if err != nil {
			return err
		}
		var sum money.Millimes
		for _, l := range ls {
			sum += l.Amount
		}
		txn, err := ledger.Post(ctx, tx, ledger.Posting{Kind: kind, Prefix: ledger.PrefixBT, Meta: map[string]any{"product": "sports"},
			Legs: append(ls, ledger.Leg{WalletID: w.house, Amount: -sum})})
		if err != nil {
			return err
		}
		id = txn.ID
		if after != nil {
			return after(ctx, tx, txn.ID)
		}
		return nil
	})
	return id
}

// fund credits cash (debt first), as a counter top-up would.
func (w *world) fund(amount money.Millimes) {
	w.t.Helper()
	w.move(ledger.KindTopUp, func(ctx context.Context, tx pgx.Tx, pw ledger.PlayerWallets) ([]ledger.Leg, error) {
		return ledger.CreditPlayerLegs(ctx, tx, pw, amount)
	}, nil)
}

// owe books debt past the cash, as a resettlement after a withdrawal would.
func (w *world) owe(amount money.Millimes) {
	w.t.Helper()
	w.move(ledger.KindWin, func(ctx context.Context, tx pgx.Tx, pw ledger.PlayerWallets) ([]ledger.Leg, error) {
		return ledger.DebitWithDebtLegs(ctx, tx, pw, amount)
	}, nil)
}

// deposited runs the bonus side of a credited online deposit, as payments does in its crediting transaction.
func (w *world) deposited(code *int64, amount money.Millimes) {
	w.t.Helper()
	w.tx(func(ctx context.Context, tx pgx.Tx) error {
		return promos.Deposited(ctx, tx, w.player.ID, code, amount)
	})
}

// stake takes a stake (cash first, then bonus) and counts it toward the active grant; it returns the stake's
// transaction.
func (w *world) stake(amount money.Millimes) int64 {
	w.t.Helper()
	return w.move(ledger.KindStake, func(ctx context.Context, tx pgx.Tx, pw ledger.PlayerWallets) ([]ledger.Leg, error) {
		return ledger.StakeLegs(ctx, tx, pw, amount)
	}, func(ctx context.Context, tx pgx.Tx, txn int64) error {
		return promos.CountStake(ctx, tx, w.player.ID, txn, amount)
	})
}

// payback pays what stakes bring back, from paid up to due.
func (w *world) payback(stakes []int64, paid, due money.Millimes) {
	w.t.Helper()
	w.move(ledger.KindWin, func(ctx context.Context, tx pgx.Tx, pw ledger.PlayerWallets) ([]ledger.Leg, error) {
		return promos.PaybackLegs(ctx, tx, w.player.ID, pw, stakes, paid, due)
	}, nil)
}

// wallets are the player's cash, bonus and debt.
func (w *world) wallets() (cash, bonus, debt money.Millimes) {
	w.t.Helper()
	err := w.super.QueryRow(context.Background(), `SELECT
		coalesce(max(balance) FILTER (WHERE kind = 'cash'), 0), coalesce(max(balance) FILTER (WHERE kind = 'bonus'), 0),
		coalesce(max(balance) FILTER (WHERE kind = 'debt'), 0) FROM wallets WHERE account_id = $1`, w.player.ID).Scan(&cash, &bonus, &debt)
	if err != nil {
		w.t.Fatal(err)
	}
	return cash, bonus, debt
}

func (w *world) want(step string, cash, bonus, debt money.Millimes) {
	w.t.Helper()
	if c, b, d := w.wallets(); c != cash || b != bonus || d != debt {
		w.t.Fatalf("%s: cash %d, bonus %d, debt %d; want %d, %d, %d", step, c, b, d, cash, bonus, debt)
	}
}

// serve is the api with the promotions routes on the player host.
func (w *world) serve() *httptest.Server { return w.serveOn(w.pool) }

// serveOn is the api with the promotions routes on pool (sessions stay on the world's pool).
func (w *world) serveOn(pool *pgxpool.Pool) *httptest.Server {
	mux := http.NewServeMux()
	(&promos.Service{Pool: pool, Now: time.Now}).Routes(mux)
	api := (&auth.Service{Pool: w.pool, PlayerHost: "localhost"}).Handler(mux)
	cfg := config.Config{Env: "dev", TrustCloudflare: true}
	cfg.Hosts.Player, cfg.Hosts.Office, cfg.Hosts.Hooks = "localhost", "office.localhost", "hooks.localhost"
	srv := httptest.NewServer(httpx.NewServer(cfg, api, api, http.NewServeMux()).Handler)
	w.t.Cleanup(srv.Close)
	return srv
}

func (w *world) as(srv *httptest.Server, a accounts.Account) *authtest.Browser {
	host := "office.localhost"
	if a.Role == accounts.Player {
		host = "localhost"
	}
	return authtest.SignIn(w.t, w.pool, srv.URL, host, a.ID, "196.203.1.14")
}
