//go:build integration

package seed_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/player"
	"soussabet/backend/internal/seed"
	"soussabet/backend/internal/sports/prices"
	"soussabet/backend/internal/tunis"
)

// TestSeedThenReconcileClean: the designs' demo network keeps its balances, every governorate has a counter for
// sign-up, the demo logins work, the bets settled and the casino rounds were played through the app's code, and the
// books reconcile.
func TestSeedThenReconcileClean(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	ctx := context.Background()
	bus, err := (&prices.PG{Pool: pool}).Subscribe(ctx) // a running api's price cache
	if err != nil {
		t.Fatal(err)
	}
	if err = seed.Demo(ctx, pool, keys); err != nil {
		t.Fatalf("seed: %v", err)
	}
	heard := 0
	for heard < 35 { // the sample matches' outcomes
		select {
		case batch := <-bus:
			for _, c := range batch {
				if c.Outcome != 0 && c.Odds > 0 {
					heard++
				}
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("the price bus carried %d of the 35 sample prices", heard)
		}
	}

	design := map[string]struct {
		role, name, parent, kind string
		balance                  int64
	}{
		"OWNER":    {"owner", "Owner", "", "reserve", 480_000_000},
		"SA-01":    {"super_admin", "Tunis North", "OWNER", "balance", 1_232_000_000},
		"0142":     {"admin", "Ariana Soghra", "SA-01", "balance", 58_880_000},
		"P-104233": {"player", "Yassine Mansouri", "0142", "cash", 1_250_000},
		"P-104871": {"player", "Ines Gharbi", "0142", "cash", 180_000},
		"P-105022": {"player", "Mehdi Jaziri", "0142", "cash", 0},
		"P-105310": {"player", "Nour Ben Salah", "0142", "cash", 680_000},
		"P-105602": {"player", "Walid Hammami", "0142", "cash", 192_000},
		"P-105877": {"player", "Rania Masmoudi", "0142", "cash", 48_000},
		"P-106231": {"player", "Amine Ben Ali", "0142", "cash", 20_000},
	}
	for id, w := range design {
		var role, name, parent, kind string
		var bal int64
		err = pool.QueryRow(ctx, `SELECT a.role, a.display_name, coalesce(p.public_id, ''), w.kind, w.balance
			FROM accounts a LEFT JOIN accounts p ON p.id = a.parent_id
			JOIN wallets w ON w.account_id = a.id AND w.kind IN ('reserve', 'balance', 'cash')
			WHERE a.public_id = $1`, id).Scan(&role, &name, &parent, &kind, &bal)
		if err != nil || role != w.role || name != w.name || parent != w.parent || kind != w.kind || bal != w.balance {
			t.Errorf("%s = %s %q under %q, %s %d (%v); want %+v", id, role, name, parent, kind, bal, err, w)
		}
	}

	// Amira, the demo player: 250 TND, less 63 staked on sports, plus 35 and 34.125 won, less 3 net in the casino.
	var amira int64
	if err = pool.QueryRow(ctx, `SELECT w.balance FROM accounts a JOIN accounts p ON p.id = a.parent_id
		JOIN wallets w ON w.account_id = a.id AND w.kind = 'cash'
		WHERE a.display_name = 'Amira Ben Salah' AND a.role = 'player' AND p.public_id = '0142'`).Scan(&amira); err != nil || amira != 253_125 {
		t.Errorf("Amira's cash = %d (%v), want 253125", amira, err)
	}

	// Sign-up's counter picker finds one open counter in each governorate (frontend/src/shared/lib/governorates.ts).
	for _, g := range []string{"Ariana", "Béja", "Ben Arous", "Bizerte", "Gabès", "Gafsa", "Jendouba", "Kairouan", "Kasserine",
		"Kébili", "Le Kef", "Mahdia", "Manouba", "Médenine", "Monastir", "Nabeul", "Sfax", "Sidi Bouzid", "Siliana", "Sousse",
		"Tataouine", "Tozeur", "Tunis", "Zaghouan"} {
		if counters, cerr := player.New(pool).Counters(ctx, &g); cerr != nil || len(counters) != 1 {
			t.Errorf("counters in %s = %v (%v), want one", g, counters, cerr)
		}
	}

	// The demo logins (frontend/README.md), by display name.
	for _, l := range []struct{ mobile, password, account string }{
		{"+21650000001", "owner-demo", "Owner"}, {"+21650000002", "super-demo", "Tunis North"},
		{"+21650000003", "admin-demo", "Ariana Soghra"}, {"+21622123456", "player-demo", "Amira Ben Salah"},
		{"+21650000004", "super-demo", "Sahel"}, {"+21650000107", "admin-demo", "Sousse Sahloul"},
		{"+21650000123", "admin-demo", "Kébili Douz"},
	} {
		var who, hash string
		err = pool.QueryRow(ctx, `SELECT a.display_name, c.password_hash
			FROM contacts ct JOIN accounts a ON a.id = ct.account_id JOIN credentials c ON c.account_id = a.id
			WHERE ct.mobile_bidx = $1`, keys.MobileIndex(l.mobile)).Scan(&who, &hash)
		if err != nil || who != l.account {
			t.Errorf("login %s: account %q, %v; want %s", l.mobile, who, err, l.account)
			continue
		}
		if ok, _, verr := keys.VerifyPassword(l.password, hash); !ok || verr != nil {
			t.Errorf("login %s: password %q doesn't verify (%v)", l.mobile, l.password, verr)
		}
	}

	var open, won, lost, rounds, asked, filled, nextSA int64
	err = pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM bets WHERE status = 'open'), (SELECT count(*) FROM bets WHERE status = 'won'),
		(SELECT count(*) FROM bets WHERE status = 'lost'), (SELECT count(*) FROM game_rounds),
		(SELECT count(*) FROM funds_requests WHERE status = 'open'), (SELECT count(*) FROM funds_requests WHERE status = 'filled'),
		nextval('public_id_super_admin')`).Scan(&open, &won, &lost, &rounds, &asked, &filled, &nextSA)
	if err != nil || open != 5 || won != 4 || lost != 4 || rounds != 20 || asked != 3 || filled != 1 || nextSA != 5 {
		t.Errorf("bets open/won/lost %d/%d/%d, rounds %d, requests open/filled %d/%d, next SA %d (%v); want 5/4/4, 20, 3/1, 5",
			open, won, lost, rounds, asked, filled, nextSA, err)
	}

	rep, err := ledger.Reconcile(ctx, pool, tunis.DayOf(time.Now()))
	if err != nil || !rep.Clean {
		t.Fatalf("reconcile after seeding: %+v, %v; want clean", rep, err)
	}
}

var keys = crypto.DevKeyring(crypto.Argon2{MemoryKiB: 1024, Time: 1, Threads: 1})

func TestSeedNeedsAnEmptyDatabase(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	if err := seed.Demo(context.Background(), pool, keys); err != nil {
		t.Fatal(err)
	}
	if err := seed.Demo(context.Background(), pool, keys); !errors.Is(err, seed.ErrNotEmpty) {
		t.Fatalf("second seed: err = %v, want ErrNotEmpty", err)
	}
}

// TestOwnerStartsProduction: the owner is created once, on an empty database only, and must change the printed
// password at the first sign-in.
func TestOwnerStartsProduction(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	ctx := context.Background()
	password, err := seed.Owner(ctx, pool, keys, "50 000 009", "Owner")
	if err != nil || len(password) < 20 {
		t.Fatalf("owner: %q %v", password, err)
	}
	var role string
	var mustChange bool
	if err = pool.QueryRow(ctx, `SELECT a.role, c.must_change FROM accounts a JOIN credentials c ON c.account_id = a.id`).
		Scan(&role, &mustChange); err != nil || role != "owner" || !mustChange {
		t.Fatalf("role %q must_change %v err %v, want owner true", role, mustChange, err)
	}
	if _, err = seed.Owner(ctx, pool, keys, "50 000 010", "Second"); !errors.Is(err, seed.ErrNotEmpty) {
		t.Fatalf("second owner: %v, want ErrNotEmpty", err)
	}
}
