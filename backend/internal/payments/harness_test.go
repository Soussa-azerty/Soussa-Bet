//go:build integration

package payments_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"
	"uuid"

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
	"soussabet/backend/internal/payments"
	"soussabet/backend/internal/payments/fake"
)

// world is the api (payment routes on the shared mux, webhooks on the hooks host) over a fresh database with one
// counter, 0142, and its players Yassine and Nour; the provider is the fake.
type world struct {
	t       *testing.T
	srv     *httptest.Server
	pool    *pgxpool.Pool
	super   *pgxpool.Pool
	auth    *auth.Service
	owner   accounts.Account
	admin   accounts.Account
	yassine accounts.Account
	nour    accounts.Account
	clock   *clock
	gw      *fake.Fake
}

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }

func (c *clock) add(d time.Duration) { c.mu.Lock(); defer c.mu.Unlock(); c.now = c.now.Add(d) }

func newWorld(t *testing.T) *world {
	t.Helper()
	super := dbtest.New(t)
	pool := dbtest.AsApp(t, super)
	w := &world{t: t, pool: pool, super: super}
	ctx := context.Background()
	err := db.WithTx(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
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
		mk(&w.yassine, w.admin, accounts.Player, "Yassine Mansouri")
		mk(&w.nour, w.admin, accounts.Player, "Nour Ben Salah")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	w.auth = &auth.Service{Pool: pool, PlayerHost: "localhost"}
	w.clock = &clock{now: time.Now()}
	w.gw = &fake.Fake{Secret: []byte("payments-test-signing-key-32byte"), Now: w.clock.Now}
	w.srv = w.serve(w.service(pool))
	return w
}

// service is the payments service on pool with the world's fake provider.
func (w *world) service(pool *pgxpool.Pool) *payments.Service {
	return &payments.Service{Pool: pool, Gateway: w.gw, Provider: "fake", Dev: w.gw, Now: w.clock.Now}
}

// serve is the api with s's routes: the player and office hosts share the api mux, the hooks host has its own.
func (w *world) serve(s *payments.Service) *httptest.Server {
	mux, hooks := http.NewServeMux(), http.NewServeMux()
	s.Routes(mux)
	s.Hooks(hooks)
	api := w.auth.Handler(mux)
	cfg := config.Config{Env: "dev", TrustCloudflare: true}
	cfg.Hosts.Player, cfg.Hosts.Office, cfg.Hosts.Hooks = "localhost", "office.localhost", "hooks.localhost"
	srv := httptest.NewServer(httpx.NewServer(cfg, api, api, httpx.RecordRoute(hooks)).Handler)
	w.t.Cleanup(srv.Close)
	return srv
}

// as is a signed-in browser for a: staff on the office host, players on the player host.
func (w *world) as(a accounts.Account) *authtest.Browser { return w.on(w.srv, a) }

func (w *world) on(srv *httptest.Server, a accounts.Account) *authtest.Browser {
	host := "office.localhost"
	if a.Role == accounts.Player {
		host = "localhost"
	}
	return authtest.SignIn(w.t, w.pool, srv.URL, host, a.ID, "196.203.1.14")
}

func key() string { return uuid.New().String() }

// deposit opens a deposit for amount by card and returns its reference.
func (w *world) deposit(b *authtest.Browser, amount money.Millimes) string {
	w.t.Helper()
	r := b.Do(http.MethodPost, "/api/deposits", map[string]any{"method": "card", "amountMillimes": amount}, key())
	ref, _ := r.Body["ref"].(string)
	if r.Status != http.StatusCreated || ref == "" {
		w.t.Fatalf("deposit %d: %d %s", amount, r.Status, r.Raw)
	}
	return ref
}

// event is a provider event for the payment ref, as the fake reports it.
func event(id, ref, kind string, amount money.Millimes) payments.Event {
	return payments.Event{ID: id, Ref: ref, ProviderRef: "fake-" + ref, Kind: kind, Amount: amount, At: time.Now().UTC().Truncate(time.Second)}
}

type hookReply struct {
	Status int
	Body   map[string]any
	Raw    string
}

// deliverTo sends r (a signed webhook) to srv's hooks host.
func (w *world) deliverTo(srv *httptest.Server, r *http.Request) hookReply {
	w.t.Helper()
	req, _ := http.NewRequest(r.Method, srv.URL+r.URL.Path, r.Body) //nolint:gosec // the test's own server
	req.Header = r.Header.Clone()
	req.Host = "hooks.localhost"
	req.Header.Set("CF-Connecting-IP", "203.0.113.9")
	resp, err := http.DefaultClient.Do(req) //nolint:gosec // the test's own server
	if err != nil {
		w.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	out := hookReply{Status: resp.StatusCode, Raw: string(raw)}
	_ = json.Unmarshal(raw, &out.Body)
	return out
}

// hook delivers ev, signed now by the fake, to the api's hooks host.
func (w *world) hook(ev payments.Event) hookReply {
	w.t.Helper()
	return w.deliverTo(w.srv, w.gw.Delivery(ev, w.clock.Now()))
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
	if err := w.pool.QueryRow(context.Background(), `SELECT id FROM wallets WHERE kind = $2 AND account_id IS NOT DISTINCT FROM nullif($1, 0)`,
		account, kind).Scan(&id); err != nil {
		w.t.Fatal(err)
	}
	return id
}

func (w *world) balance(account int64, kind string) int64 {
	w.t.Helper()
	var b int64
	if err := w.pool.QueryRow(context.Background(), `SELECT balance FROM wallets WHERE kind = $2 AND account_id IS NOT DISTINCT FROM nullif($1, 0)`,
		account, kind).Scan(&b); err != nil {
		w.t.Fatal(err)
	}
	return b
}

// post writes one movement from one wallet to another.
func (w *world) post(kind ledger.Kind, prefix string, from, to int64, amount money.Millimes) {
	w.t.Helper()
	w.tx(func(tx pgx.Tx) error {
		_, err := ledger.Post(context.Background(), tx, ledger.Posting{Kind: kind, Prefix: prefix,
			Legs: []ledger.Leg{{WalletID: from, Amount: -amount}, {WalletID: to, Amount: amount}}})
		return err
	})
}

// topUp gives the player cash from the mint.
func (w *world) topUp(player accounts.Account, amount money.Millimes) {
	w.t.Helper()
	w.post(ledger.KindTopUp, ledger.PrefixTP, w.wallet(0, "mint"), w.wallet(player.ID, "cash"), amount)
}

func (w *world) count(sql string, args ...any) int {
	w.t.Helper()
	var n int
	if err := w.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

func (w *world) text(sql string, args ...any) string {
	w.t.Helper()
	var s *string
	if err := w.pool.QueryRow(context.Background(), sql, args...).Scan(&s); err != nil {
		w.t.Fatal(err)
	}
	if s == nil {
		return ""
	}
	return *s
}

// status is the payment's status as the database has it.
func (w *world) status(ref string) string {
	return w.text(`SELECT status FROM payments WHERE ref = $1`, ref)
}

// num reads a JSON number as an integer (no floating point in payments code, tests included).
func num(v any) int64 {
	b, _ := json.Marshal(v)
	n, _ := strconv.ParseInt(string(b), 10, 64)
	return n
}

func details(r authtest.Reply) map[string]any { d, _ := r.Body["details"].(map[string]any); return d }

func field(r authtest.Reply, name string) string {
	f, _ := details(r)["fields"].(map[string]any)
	s, _ := f[name].(string)
	return s
}
