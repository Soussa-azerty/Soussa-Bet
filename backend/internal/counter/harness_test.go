//go:build integration

package counter_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/cashout"
	"soussabet/backend/internal/config"
	"soussabet/backend/internal/counter"
	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/notify"
	"soussabet/backend/internal/reports"
)

// world is the api (counter routes on the shared mux) over a fresh database with two counters under SA-01:
// 0142 (Yassine, Nour) and 0143 (Ines).
type world struct {
	t       *testing.T
	srv     *httptest.Server
	pool    *pgxpool.Pool
	super   *pgxpool.Pool
	keys    *crypto.Keyring
	auth    *auth.Service
	owner   accounts.Account
	sa      accounts.Account
	admin   accounts.Account // 0142
	admin2  accounts.Account // 0143
	yassine accounts.Account
	nour    accounts.Account
	ines    accounts.Account // 0143's
	clock   *clock
	outbox  notify.Outbox
	phone   *notify.FakeSender // what the SMS provider "sent"
}

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }

// pastCooldown moves past the 60 s wait between two SMS codes.
func (c *clock) pastCooldown() { c.mu.Lock(); defer c.mu.Unlock(); c.now = c.now.Add(61 * time.Second) }

func newWorld(t *testing.T) *world {
	t.Helper()
	super := dbtest.New(t)
	pool := dbtest.AsApp(t, super)
	w := &world{t: t, pool: pool, super: super, keys: crypto.DevKeyring(crypto.Argon2{MemoryKiB: 1024, Time: 1, Threads: 1})}
	ctx := context.Background()
	err := db.WithTx(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		var err error
		mk := func(dst *accounts.Account, parent accounts.Account, role accounts.Role, name string) {
			if err == nil {
				*dst, err = accounts.Create(ctx, tx, accounts.CreateInput{ParentID: parent.ID, Role: role, DisplayName: name, CreatedBy: parent.ID})
			}
		}
		mk(&w.owner, accounts.Account{}, accounts.Owner, "Owner")
		mk(&w.sa, w.owner, accounts.SuperAdmin, "Tunis North")
		mk(&w.admin, w.sa, accounts.Admin, "Ariana Soghra")
		mk(&w.admin2, w.sa, accounts.Admin, "La Marsa")
		mk(&w.yassine, w.admin, accounts.Player, "Yassine Mansouri")
		mk(&w.nour, w.admin, accounts.Player, "Nour Ben Salah")
		mk(&w.ines, w.admin2, accounts.Player, "Ines Gharbi")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	w.auth = &auth.Service{Pool: pool, Keys: w.keys, PlayerHost: "localhost"}
	w.clock, w.outbox, w.phone = &clock{now: time.Now()}, notify.Outbox{Keys: w.keys}, &notify.FakeSender{}
	w.srv = w.serve(pool, pool)
	return w
}

// serve is the api with the counter routes on pool and side (sign-in and sessions stay on the world's pool).
func (w *world) serve(pool, side *pgxpool.Pool) *httptest.Server {
	mux := http.NewServeMux()
	(&counter.Service{Pool: pool, Keys: w.keys,
		Cashout: &cashout.Codes{Keys: w.keys, SMS: w.outbox, Now: w.clock.Now}, Side: side, Now: w.clock.Now}).Routes(mux)
	(&reports.Service{Pool: pool}).Routes(mux) // the contract test reads the counter's reports too
	api := w.auth.Handler(mux)
	cfg := config.Config{Env: "dev", TrustCloudflare: true}
	cfg.Hosts.Player, cfg.Hosts.Office, cfg.Hosts.Hooks = "localhost", "office.localhost", "hooks.localhost"
	srv := httptest.NewServer(httpx.NewServer(cfg, api, api, http.NotFoundHandler()).Handler)
	w.t.Cleanup(srv.Close)
	return srv
}

// as is a signed-in browser for a: staff on the office host, players on the player host.
func (w *world) as(a accounts.Account) *authtest.Browser { return w.on(w.srv, a) }

// on is a signed-in browser for a on srv.
func (w *world) on(srv *httptest.Server, a accounts.Account) *authtest.Browser {
	host := "office.localhost"
	if a.Role == accounts.Player {
		host = "localhost"
	}
	return authtest.SignIn(w.t, w.pool, srv.URL, host, a.ID, "196.203.1.14")
}

// setMobile gives a its login mobile (sealed, with its blind index), as staff do when they create the account.
func (w *world) setMobile(a accounts.Account, mobile string) {
	w.t.Helper()
	w.tx(func(tx pgx.Tx) error {
		return w.auth.SetLogin(context.Background(), tx, a.ID, mobile, "password-123", false)
	})
}

func (w *world) tx(fn func(pgx.Tx) error) {
	w.t.Helper()
	if err := db.WithTx(context.Background(), w.pool, pgx.TxOptions{}, fn); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) wallet(account int64, kind string) int64 {
	w.t.Helper()
	var id int64
	if err := w.pool.QueryRow(context.Background(), `SELECT id FROM wallets WHERE account_id = $1 AND kind = $2`, account, kind).Scan(&id); err != nil {
		w.t.Fatal(err)
	}
	return id
}

// post writes one movement from one wallet to another and returns it.
func (w *world) post(kind ledger.Kind, prefix string, initiator, from, to int64, amount money.Millimes) ledger.Txn {
	w.t.Helper()
	var txn ledger.Txn
	w.tx(func(tx pgx.Tx) error {
		var err error
		txn, err = ledger.Post(context.Background(), tx, ledger.Posting{Kind: kind, Prefix: prefix, InitiatorID: initiator,
			Legs: []ledger.Leg{{WalletID: from, Amount: -amount}, {WalletID: to, Amount: amount}}})
		return err
	})
	return txn
}

// fund gives a counter float from the mint.
func (w *world) fund(a accounts.Account, amount money.Millimes) {
	w.t.Helper()
	var mint int64
	if err := w.pool.QueryRow(context.Background(), `SELECT id FROM wallets WHERE kind = 'mint'`).Scan(&mint); err != nil {
		w.t.Fatal(err)
	}
	w.post(ledger.KindTransfer, ledger.PrefixTX, w.owner.ID, mint, w.wallet(a.ID, "balance"), amount)
}

// topUp is a top-up written straight to the ledger and the drawer (the route has its own tests).
func (w *world) topUp(admin, player accounts.Account, amount money.Millimes) ledger.Txn {
	w.t.Helper()
	txn := w.post(ledger.KindTopUp, ledger.PrefixTP, admin.ID, w.wallet(admin.ID, "balance"), w.wallet(player.ID, "cash"), amount)
	w.tx(func(tx pgx.Tx) error {
		return cashout.AddTaken(context.Background(), tx, admin.ID, txn.CreatedAt, amount)
	})
	return txn
}

// waitingCode puts amount of player's cash on hold behind a waiting code at its counter.
func (w *world) waitingCode(player, admin accounts.Account, amount money.Millimes, hmac string) string {
	w.t.Helper()
	hold := w.post("code_request", ledger.PrefixCC, player.ID, w.wallet(player.ID, "cash"), w.wallet(player.ID, "hold"), amount)
	if _, err := w.pool.Exec(context.Background(), `INSERT INTO cashout_codes (ref, player_id, counter_id, code_hmac, amount, expires_at, hold_txn_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, hold.Ref, player.ID, admin.ID, []byte(hmac), amount, time.Now().Add(24*time.Hour), hold.ID); err != nil {
		w.t.Fatal(err)
	}
	return hold.Ref
}

func list(r authtest.Reply, key string) []map[string]any {
	raw, _ := r.Body[key].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, v := range raw {
		m, _ := v.(map[string]any)
		out = append(out, m)
	}
	return out
}

// num reads a JSON number as an integer (no floating point in counter code, tests included).
func num(v any) int64 {
	b, _ := json.Marshal(v)
	n, _ := strconv.ParseInt(string(b), 10, 64)
	return n
}

func (w *world) balance(account int64, kind string) int64 {
	w.t.Helper()
	var b int64
	if err := w.pool.QueryRow(context.Background(), `SELECT balance FROM wallets WHERE account_id = $1 AND kind = $2`, account, kind).Scan(&b); err != nil {
		w.t.Fatal(err)
	}
	return b
}

func (w *world) count(sql string, args ...any) int {
	w.t.Helper()
	var n int
	if err := w.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

func details(r authtest.Reply) map[string]any { d, _ := r.Body["details"].(map[string]any); return d }

// texts sends the SMS queue through the fake provider and returns what it has sent to mobile, newest last.
func (w *world) texts(mobile string) []string {
	w.t.Helper()
	if _, err := w.outbox.Dispatch(context.Background(), w.pool, w.phone); err != nil {
		w.t.Fatal(err)
	}
	var out []string
	for _, m := range w.phone.Messages() {
		if m.To == mobile {
			out = append(out, m.Text)
		}
	}
	return out
}
