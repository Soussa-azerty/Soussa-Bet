//go:build integration

package auth_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/config"
	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/notify"
	"soussabet/backend/internal/otp"
	"soussabet/backend/internal/settings"
)

var keys = crypto.DevKeyring(crypto.Argon2{MemoryKiB: 1024, Time: 1, Threads: 1})

// world is a running api (player and office hosts, IP from CF-Connecting-IP) over a fresh database with a small
// network: owner, SA-01, 0142, and the player Amira (22 123 456 / player-demo).
type world struct {
	t      *testing.T
	srv    *httptest.Server
	pool   *pgxpool.Pool
	super  *pgxpool.Pool
	svc    *auth.Service
	owner  accounts.Account
	admin  accounts.Account
	player accounts.Account
}

func newWorld(t *testing.T) *world {
	t.Helper()
	super := dbtest.New(t)
	pool := dbtest.AsApp(t, super)
	w := &world{t: t, pool: pool, super: super}
	w.svc = &auth.Service{Pool: pool, Keys: keys, Codes: &otp.Codes{Keys: keys, Now: time.Now}, PlayerHost: "localhost",
		SMS: notify.Outbox{Keys: keys}, Turnstile: auth.Turnstile{Dev: true}}
	ctx := context.Background()
	err := db.WithTx(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		mk := func(parent accounts.Account, role accounts.Role, name, id, mobile, password string) (accounts.Account, error) {
			a, err := accounts.Create(ctx, tx, accounts.CreateInput{ParentID: parent.ID, Role: role, DisplayName: name, CreatedBy: parent.ID, PublicID: id})
			if err != nil {
				return a, err
			}
			return a, w.svc.SetLogin(ctx, tx, a.ID, mobile, password, false)
		}
		var err error
		if w.owner, err = mk(accounts.Account{}, accounts.Owner, "Owner", "", "50 000 001", "owner-demo"); err != nil {
			return err
		}
		sa, err := mk(w.owner, accounts.SuperAdmin, "Tunis North", "SA-01", "50 000 002", "super-demo")
		if err != nil {
			return err
		}
		if w.admin, err = mk(sa, accounts.Admin, "Ariana Soghra", "0142", "50 000 003", "admin-demo"); err != nil {
			return err
		}
		w.player, err = mk(w.admin, accounts.Player, "Amira Ben Salah", "", "22 123 456", "player-demo")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Env: "dev", TrustCloudflare: true}
	cfg.Hosts.Player, cfg.Hosts.Office, cfg.Hosts.Hooks = "localhost", "office.localhost", "hooks.localhost"
	api := w.svc.Handler(http.NewServeMux())
	w.srv = httptest.NewServer(httpx.NewServer(cfg, api, api, http.NotFoundHandler()).Handler)
	t.Cleanup(w.srv.Close)
	return w
}

// setSignIn changes the owner's sign-in settings.
func (w *world) setSignIn(s settings.SignIn) {
	w.t.Helper()
	err := db.WithTx(context.Background(), w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		next := settings.Defaults()
		next.SignIn = s
		_, err := settings.Update(context.Background(), tx, w.owner.ID, netip.Addr{}, next)
		return err
	})
	if err != nil {
		w.t.Fatal(err)
	}
}

// lastCode sends the queued SMS through a fake provider and returns the 6-digit code of the last one to mobile.
func (w *world) lastCode(mobile string) string {
	w.t.Helper()
	fake := &notify.FakeSender{}
	if _, err := w.svc.SMS.Dispatch(context.Background(), w.pool, fake); err != nil {
		w.t.Fatal(err)
	}
	code := ""
	for _, m := range fake.Messages() {
		if m.To == mobile {
			code = regexp.MustCompile(`\d{6}`).FindString(m.Text)
		}
	}
	if code == "" {
		w.t.Fatalf("no code sent to %s", mobile)
	}
	return code
}

// browser is one device: its own cookies and IP.
type browser struct {
	w       *world
	host    string
	ip      string
	ua      string
	origin  string
	cookies map[string]string
}

func (w *world) browser(ip, ua string) *browser {
	return &browser{w: w, host: "localhost", ip: ip, ua: ua, origin: "https://localhost", cookies: map[string]string{}}
}

type reply struct {
	status int
	header http.Header
	body   map[string]any
	raw    string
}

func (b *browser) do(method, path string, body any) reply {
	b.w.t.Helper()
	var rd io.Reader
	if body != nil {
		buf, _ := json.Marshal(body)
		rd = bytes.NewReader(buf)
	}
	req, _ := http.NewRequest(method, b.w.srv.URL+path, rd)
	req.Host = b.host
	req.Header.Set("CF-Connecting-IP", b.ip)
	req.Header.Set("User-Agent", b.ua)
	if method != http.MethodGet {
		req.Header.Set("Origin", b.origin)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
	}
	for k, v := range b.cookies {
		req.AddCookie(&http.Cookie{Name: k, Value: v}) //nolint:gosec // a client sending cookies back: attributes don't apply
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		b.w.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	for _, c := range resp.Cookies() {
		if c.MaxAge < 0 {
			delete(b.cookies, c.Name)
		} else {
			b.cookies[c.Name] = c.Value
		}
	}
	raw, _ := io.ReadAll(resp.Body)
	r := reply{status: resp.StatusCode, header: resp.Header, raw: string(raw)}
	_ = json.Unmarshal(raw, &r.body)
	return r
}

func (b *browser) login(mobile, password string, remember bool) reply {
	return b.do(http.MethodPost, "/api/auth/login", map[string]any{"mobile": mobile, "password": password, "remember": remember})
}

func code(r reply) string { s, _ := r.body["code"].(string); return s }

func reason(r reply) string {
	d, _ := r.body["details"].(map[string]any)
	s, _ := d["reason"].(string)
	return s
}

const (
	windows = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36"
	iphone  = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1"
)

func has(s, sub string) bool { return strings.Contains(s, sub) }
