//go:build integration

package player_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/notify"
	"soussabet/backend/internal/otp"
	"soussabet/backend/internal/player"
	"soussabet/backend/internal/settings"
	"soussabet/backend/internal/storage"
)

// world is the api (player routes on the shared mux) over a fresh database: SA-01 with counters 0142 (Ariana) and
// 0143 (Tunis), a paused counter in Ariana, and Yassine, a player of 0142 whose mobile is +216 50 482 917.
type world struct {
	t       *testing.T
	srv     *httptest.Server
	pool    *pgxpool.Pool
	super   *pgxpool.Pool // the superuser: only tests move a transaction in time
	keys    *crypto.Keyring
	auth    *auth.Service
	owner   accounts.Account
	sa      accounts.Account
	ariana  accounts.Account // 0142
	tunis   accounts.Account // 0143
	paused  accounts.Account
	yassine accounts.Account
	outbox  notify.Outbox
	phone   *notify.FakeSender
	store   *storage.Fake
	svc     *player.Service // the routes read it per request: a test may take its Store away
	later   atomic.Int64    // how far the player service's clock runs ahead (a time.Duration)
}

func newWorld(t *testing.T) *world {
	t.Helper()
	super := dbtest.New(t)
	pool := dbtest.AsApp(t, super)
	w := &world{t: t, pool: pool, super: super, keys: crypto.DevKeyring(crypto.Argon2{MemoryKiB: 1024, Time: 1, Threads: 1}), phone: &notify.FakeSender{}, store: &storage.Fake{}}
	w.outbox = notify.Outbox{Keys: w.keys}
	w.auth = &auth.Service{Pool: pool, Keys: w.keys, Codes: &otp.Codes{Keys: w.keys, Now: time.Now}, SMS: w.outbox, Turnstile: auth.Turnstile{Dev: true}, PlayerHost: "localhost"}
	ctx := context.Background()
	w.tx(func(tx pgx.Tx) error {
		var err error
		mk := func(dst *accounts.Account, parent accounts.Account, role accounts.Role, name string, publicID ...string) {
			if err == nil {
				*dst, err = accounts.Create(ctx, tx, accounts.CreateInput{ParentID: parent.ID, Role: role, DisplayName: name, CreatedBy: parent.ID, PublicID: strings.Join(publicID, "")})
			}
		}
		mk(&w.owner, accounts.Account{}, accounts.Owner, "Owner")
		mk(&w.sa, w.owner, accounts.SuperAdmin, "Tunis North")
		mk(&w.ariana, w.sa, accounts.Admin, "Ariana Soghra", "0142")
		mk(&w.tunis, w.sa, accounts.Admin, "Lafayette", "0143")
		mk(&w.paused, w.sa, accounts.Admin, "Ennasr")
		mk(&w.yassine, w.ariana, accounts.Player, "Yassine Mansouri")
		if err != nil {
			return err
		}
		for _, c := range []struct {
			a           accounts.Account
			governorate string
		}{{w.ariana, "Ariana"}, {w.tunis, "Tunis"}, {w.paused, "Ariana"}} {
			if _, err = tx.Exec(ctx, `INSERT INTO account_profiles (account_id, governorate, shop_address, opening_hours) VALUES ($1, $2, $3, '9:00–22:00')`,
				c.a.ID, c.governorate, c.a.DisplayName+" street"); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, `UPDATE accounts SET status = 'paused' WHERE id = $1`, w.paused.ID); err != nil {
			return err
		}
		return w.auth.SetLogin(ctx, tx, w.yassine.ID, "50 482 917", "password-123", false)
	})
	mux := http.NewServeMux()
	w.svc = &player.Service{Pool: pool, Auth: w.auth, Keys: w.keys, Codes: w.auth.Codes, SMS: w.outbox, Turnstile: auth.Turnstile{Dev: true},
		Store: w.store, Now: func() time.Time { return time.Now().Add(time.Duration(w.later.Load())) }}
	w.svc.Routes(mux)
	api := w.auth.Handler(mux)
	cfg := config.Config{Env: "dev", TrustCloudflare: true}
	cfg.Hosts.Player, cfg.Hosts.Office, cfg.Hosts.Hooks = "localhost", "office.localhost", "hooks.localhost"
	w.srv = httptest.NewServer(httpx.NewServer(cfg, api, api, http.NotFoundHandler()).Handler)
	t.Cleanup(w.srv.Close)
	return w
}

func (w *world) tx(fn func(pgx.Tx) error) {
	w.t.Helper()
	if err := db.WithTx(context.Background(), w.pool, pgx.TxOptions{}, fn); err != nil {
		w.t.Fatal(err)
	}
}

// browser is a signed-out browser on the player site from ip.
func (w *world) browser(ip string) *authtest.Browser {
	return authtest.Anonymous(w.t, w.srv.URL, "localhost", ip)
}

var sixDigits = regexp.MustCompile(`\b\d{6}\b`)

// code sends the SMS queue through the fake provider and returns the last code texted to mobile (+216…).
func (w *world) code(mobile string) string {
	w.t.Helper()
	if _, err := w.outbox.Dispatch(context.Background(), w.pool, w.phone); err != nil {
		w.t.Fatal(err)
	}
	last := ""
	for _, m := range w.phone.Messages() {
		if m.To == mobile {
			last = sixDigits.FindString(m.Text)
		}
	}
	if last == "" {
		w.t.Fatalf("no code texted to %s", mobile)
	}
	return last
}

func (w *world) count(sql string, args ...any) int {
	w.t.Helper()
	var n int
	if err := w.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

// challenge asks for a sign-up code for mobile on b and returns the challenge ID.
func (w *world) challenge(b *authtest.Browser, mobile string) string {
	w.t.Helper()
	r := b.Do(http.MethodPost, "/api/signup/mobile-challenges", map[string]any{"mobile": mobile, "turnstileToken": "ok"}, "")
	if r.Status != http.StatusCreated {
		w.t.Fatalf("challenge: %d %s", r.Status, r.Raw)
	}
	id, _ := r.Body["challengeId"].(string)
	return id
}

// verified proves 22 123 456 on b (challenge, then the texted code) and returns the verification token.
func (w *world) verified(b *authtest.Browser) string {
	const mobile = "22 123 456"
	w.t.Helper()
	id := w.challenge(b, mobile)
	e164, _ := crypto.NormalizeMobile(mobile)
	r := b.Do(http.MethodPost, "/api/signup/mobile-challenges/"+id+"/verify", map[string]any{"mobile": mobile, "code": w.code(e164)}, "")
	if r.Status != http.StatusOK {
		w.t.Fatalf("verify: %d %s", r.Status, r.Raw)
	}
	token, _ := r.Body["verificationToken"].(string)
	return token
}

// form is a valid sign-up for token at 0142, changed by edit.
func (w *world) form(token string, edit func(map[string]any)) map[string]any {
	f := map[string]any{"verificationToken": token, "email": "amira@example.com", "password": "Bulldog-7392", "firstName": "Amira",
		"lastName": "Ben Salah", "dob": "1998-03-12", "governorate": "Ariana", "address": "12 rue de Marseille", "counterId": "0142",
		"offer": "sports", "marketing": true, "termsAccepted": true}
	if edit != nil {
		edit(f)
	}
	return f
}

func fields(r authtest.Reply) map[string]any {
	d, _ := r.Body["details"].(map[string]any)
	f, _ := d["fields"].(map[string]any)
	return f
}

// set changes the owner's settings with edit.
func (w *world) set(edit func(*settings.Settings)) {
	w.t.Helper()
	w.tx(func(tx pgx.Tx) error {
		next, err := settings.Get(context.Background(), tx)
		if err != nil {
			return err
		}
		edit(&next)
		_, err = settings.Update(context.Background(), tx, w.owner.ID, netip.Addr{}, next)
		return err
	})
}

// as is account a signed in from ip: players on the player site, staff on the office site.
func (w *world) as(a accounts.Account, ip string) *authtest.Browser {
	host := "localhost"
	if a.Role != accounts.Player {
		host = "office.localhost"
	}
	return authtest.SignIn(w.t, w.pool, w.srv.URL, host, a.ID, ip)
}

// texts sends the SMS queue through the fake provider and returns what was texted to mobile (+216…), oldest first.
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

// post writes one movement between two wallets and returns its reference.
func (w *world) post(kind ledger.Kind, prefix string, from, to int64, amount money.Millimes, meta map[string]any) string {
	w.t.Helper()
	var ref string
	w.tx(func(tx pgx.Tx) error {
		txn, err := ledger.Post(context.Background(), tx, ledger.Posting{Kind: kind, Prefix: prefix, Meta: meta,
			Legs: []ledger.Leg{{WalletID: from, Amount: -amount}, {WalletID: to, Amount: amount}}})
		ref = txn.Ref
		return err
	})
	return ref
}

// wallet is the ID of account's wallet of kind (accountID 0: a system wallet).
func (w *world) wallet(accountID int64, kind string) int64 {
	w.t.Helper()
	var id int64
	if err := w.pool.QueryRow(context.Background(), `SELECT id FROM wallets WHERE account_id IS NOT DISTINCT FROM nullif($1, 0) AND kind = $2`, accountID, kind).Scan(&id); err != nil {
		w.t.Fatal(err)
	}
	return id
}

// moveTo moves the transaction ref to at (entries and scopes too).
func (w *world) moveTo(ref string, at time.Time) {
	w.t.Helper()
	for _, sql := range []string{
		`UPDATE ledger_entries SET created_at = $2 WHERE txn_id = (SELECT id FROM ledger_txns WHERE ref = $1)`,
		`UPDATE ledger_txn_scopes SET created_at = $2 WHERE txn_id = (SELECT id FROM ledger_txns WHERE ref = $1)`,
		`UPDATE ledger_txns SET created_at = $2 WHERE ref = $1`,
	} {
		if _, err := w.super.Exec(context.Background(), sql, ref, at); err != nil {
			w.t.Fatal(err)
		}
	}
}
