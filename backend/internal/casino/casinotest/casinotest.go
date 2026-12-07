// Package casinotest gives the casino's feature tests a world: a migrated database with a small network of
// accounts, the fake aggregator's catalog synced, the casino routes on the api and the wallet callbacks on the hooks
// host.
package casinotest

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/casino"
	"soussabet/backend/internal/casino/fake"
	"soussabet/backend/internal/casino/wallet"
	"soussabet/backend/internal/config"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/office"
)

// World is the api (casino routes on the shared mux, wallet callbacks on the hooks host) over a fresh database with
// one counter, 0142, and its players Yassine and Nour; the aggregator is the fake, its catalog synced.
type World struct {
	T       *testing.T
	Srv     *httptest.Server
	Pool    *pgxpool.Pool
	Super   *pgxpool.Pool
	Auth    *auth.Service
	Owner   accounts.Account
	Admin   accounts.Account
	Yassine accounts.Account
	Nour    accounts.Account
	Clock   *Clock
	Agg     *fake.Fake
	Svc     *casino.Service
	Wal     *wallet.Service
}

type Clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *Clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }

func (c *Clock) Add(d time.Duration) { c.mu.Lock(); defer c.mu.Unlock(); c.now = c.now.Add(d) }

func NewWorld(t *testing.T) *World {
	t.Helper()
	super := dbtest.New(t)
	pool := dbtest.AsApp(t, super)
	w := &World{T: t, Pool: pool, Super: super}
	ctx := context.Background()
	err := db.WithTx(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		var err error
		mk := func(dst *accounts.Account, parent accounts.Account, role accounts.Role, name string) {
			if err == nil {
				*dst, err = accounts.Create(ctx, tx, accounts.CreateInput{ParentID: parent.ID, Role: role, DisplayName: name, CreatedBy: parent.ID})
			}
		}
		var sa accounts.Account
		mk(&w.Owner, accounts.Account{}, accounts.Owner, "Owner")
		mk(&sa, w.Owner, accounts.SuperAdmin, "Tunis North")
		mk(&w.Admin, sa, accounts.Admin, "Ariana Soghra")
		mk(&w.Yassine, w.Admin, accounts.Player, "Yassine Mansouri")
		mk(&w.Nour, w.Admin, accounts.Player, "Nour Ben Salah")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	w.Auth = &auth.Service{Pool: pool, PlayerHost: "localhost"}
	w.Clock = &Clock{now: time.Now()}
	w.Agg = &fake.Fake{Secret: []byte("casino-test-signing-key-32-bytes"), Now: w.Clock.Now}
	w.Svc = &casino.Service{Pool: pool, Aggregator: w.Agg, Provider: "fake", Now: w.Clock.Now}
	w.Wal = &wallet.Service{Pool: pool, Aggregator: w.Agg, Provider: "fake", Dev: true, Now: w.Clock.Now}
	w.Srv = w.Serve(w.Svc, w.Wal)
	if err := casino.Sync(ctx, pool, w.Agg, "fake", w.Clock.Now()); err != nil {
		t.Fatal(err)
	}
	return w
}

// Serve is the api with s's routes on the api mux (player and office hosts) and ws's callbacks on the hooks host.
func (w *World) Serve(s *casino.Service, ws *wallet.Service) *httptest.Server {
	mux, hooks := http.NewServeMux(), http.NewServeMux()
	s.Routes(mux)
	ws.Routes(mux)
	(&office.Service{Pool: w.Pool, Auth: w.Auth, Games: &casino.RTP{Aggregator: s.Aggregator, Provider: s.Provider}}).Routes(mux)
	ws.Hooks(hooks)
	api := w.Auth.Handler(mux)
	cfg := config.Config{Env: "dev", TrustCloudflare: true}
	cfg.Hosts.Player, cfg.Hosts.Office, cfg.Hosts.Hooks = "localhost", "office.localhost", "hooks.localhost"
	srv := httptest.NewServer(httpx.NewServer(cfg, api, api, httpx.RecordRoute(hooks)).Handler)
	w.T.Cleanup(srv.Close)
	return srv
}

// As is a signed-in browser for a: staff on the office host, players on the player host.
func (w *World) As(a accounts.Account) *authtest.Browser {
	host := "office.localhost"
	if a.Role == accounts.Player {
		host = "localhost"
	}
	return authtest.SignIn(w.T, w.Pool, w.Srv.URL, host, a.ID, "196.203.1.14")
}

// Anon is a signed-out visitor on the player host.
func (w *World) Anon() *authtest.Browser {
	return authtest.Anonymous(w.T, w.Srv.URL, "localhost", "196.203.1.15")
}

func (w *World) Exec(sql string, args ...any) {
	w.T.Helper()
	if _, err := w.Super.Exec(context.Background(), sql, args...); err != nil {
		w.T.Fatal(err)
	}
}

func (w *World) Count(sql string, args ...any) int {
	w.T.Helper()
	var n int
	if err := w.Pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		w.T.Fatal(err)
	}
	return n
}

// Num reads a JSON number as an integer (no floating point in casino code, tests included).
func Num(v any) int64 {
	b, _ := json.Marshal(v)
	n, _ := strconv.ParseInt(string(b), 10, 64)
	return n
}

// Slugs are the slugs of a list answer's items, in order.
func Slugs(r authtest.Reply) []string {
	items, _ := r.Body["items"].([]any)
	out := make([]string, 0, len(items))
	for _, it := range items {
		m, _ := it.(map[string]any)
		s, _ := m["slug"].(string)
		out = append(out, s)
	}
	return out
}

type HookReply struct {
	Status int
	Body   map[string]any
	Raw    string
}

// Code is the problem code of an error answer.
func (r HookReply) Code() string { s, _ := r.Body["code"].(string); return s }

// Hook sends c, signed now by the fake aggregator, to the api's hooks host.
func (w *World) Hook(c casino.Callback) HookReply {
	w.T.Helper()
	if c.At.IsZero() {
		c.At = w.Clock.Now().UTC().Truncate(time.Second)
	}
	r := w.Agg.Callback(c, w.Clock.Now())
	req, _ := http.NewRequest(r.Method, w.Srv.URL+r.URL.Path, r.Body) //nolint:gosec // the test's own server
	req.Header = r.Header.Clone()
	req.Host = "hooks.localhost"
	req.Header.Set("CF-Connecting-IP", "203.0.113.9")
	resp, err := http.DefaultClient.Do(req) //nolint:gosec // the test's own server
	if err != nil {
		w.T.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	out := HookReply{Status: resp.StatusCode, Raw: string(raw)}
	_ = json.Unmarshal(raw, &out.Body)
	return out
}

// Launch opens slug for real as b and returns the launch token the fake's URL carries.
func (w *World) Launch(b *authtest.Browser, slug string) string {
	w.T.Helper()
	r := b.Do(http.MethodPost, "/api/games/"+slug+"/launch", map[string]any{"mode": "real", "language": "fr"}, "")
	u, _ := r.Body["url"].(string)
	parsed, err := url.Parse(u)
	if r.Status != http.StatusOK || err != nil || parsed.Query().Get("token") == "" {
		w.T.Fatalf("launch %s: %d %s", slug, r.Status, r.Raw)
	}
	return parsed.Query().Get("token")
}
