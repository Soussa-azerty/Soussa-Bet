//go:build integration

package office_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/config"
	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/office"
	"soussabet/backend/internal/reports"
)

// demoTOTP is the one code the fake checker accepts (auth.VerifyTOTP itself is tested in auth).
const demoTOTP = "123456"

// fakeAuth is the real auth service (logins, passwords) with a TOTP check that takes demoTOTP.
type fakeAuth struct{ *auth.Service }

func (fakeAuth) VerifyTOTP(_ context.Context, _ auth.DBTX, _ int64, code string) error {
	if code != demoTOTP {
		return auth.ErrTOTPInvalid
	}
	return nil
}

// world is the api (office routes on the shared mux) over a fresh database with a network:
// owner → SA-01 → 0142 → player, and SA-02 beside SA-01.
type world struct {
	t      *testing.T
	srv    *httptest.Server
	pool   *pgxpool.Pool
	super  *pgxpool.Pool
	owner  accounts.Account
	sa1    accounts.Account
	sa2    accounts.Account
	admin  accounts.Account
	player accounts.Account
	auth   *auth.Service // the real auth service, for setting a login in a test
}

func newWorld(t *testing.T) *world {
	t.Helper()
	super := dbtest.New(t)
	pool := dbtest.AsApp(t, super)
	w := &world{t: t, pool: pool, super: super}
	ctx := context.Background()
	err := db.WithTx(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		mk := func(parent accounts.Account, role accounts.Role, name string) (accounts.Account, error) {
			return accounts.Create(ctx, tx, accounts.CreateInput{ParentID: parent.ID, Role: role, DisplayName: name, CreatedBy: parent.ID})
		}
		var err error
		w.owner, err = mk(accounts.Account{}, accounts.Owner, "Owner")
		if err == nil {
			w.sa1, err = mk(w.owner, accounts.SuperAdmin, "Tunis North")
		}
		if err == nil {
			w.sa2, err = mk(w.owner, accounts.SuperAdmin, "Sahel")
		}
		if err == nil {
			w.admin, err = mk(w.sa1, accounts.Admin, "Ariana Soghra")
		}
		if err == nil {
			w.player, err = mk(w.admin, accounts.Player, "Yassine Mansouri")
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	keys := crypto.DevKeyring(crypto.Argon2{MemoryKiB: 1024, Time: 1, Threads: 1})
	mux := http.NewServeMux()
	authSvc := &auth.Service{Pool: pool, Keys: keys, PlayerHost: "localhost"}
	w.auth = authSvc
	(&office.Service{Pool: pool, Auth: fakeAuth{authSvc}, Keys: keys}).Routes(mux)
	(&reports.Service{Pool: pool}).Routes(mux) // the contract test reads the reports too
	api := authSvc.Handler(mux)
	cfg := config.Config{Env: "dev", TrustCloudflare: true}
	cfg.Hosts.Player, cfg.Hosts.Office, cfg.Hosts.Hooks = "localhost", "office.localhost", "hooks.localhost"
	w.srv = httptest.NewServer(httpx.NewServer(cfg, api, api, http.NotFoundHandler()).Handler)
	t.Cleanup(w.srv.Close)
	return w
}

// as is a signed-in browser on the office host for a.
func (w *world) as(a accounts.Account) *authtest.Browser {
	return authtest.SignIn(w.t, w.pool, w.srv.URL, "office.localhost", a.ID, "196.203.1.14")
}

func (w *world) balance(account int64, kind string) int64 {
	w.t.Helper()
	var b int64
	err := w.pool.QueryRow(context.Background(), `SELECT balance FROM wallets WHERE kind = $2 AND account_id IS NOT DISTINCT FROM nullif($1, 0)`, account, kind).Scan(&b)
	if err != nil {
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
