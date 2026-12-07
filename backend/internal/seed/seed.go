// Package seed fills an empty database with sample data, dev and staging only: the designs' demo network (plan Task
// 3.7: the owner, SA-01 · Tunis North, counter 0142 · Ariana Soghra and its players, with the balances the screens
// show), three more regions with a counter in every governorate (so online sign-up finds one anywhere) and a player
// each, funds requests, sports bets open, won and lost, and casino rounds. Balances arrive through ledger.Post, bets
// settle through settlement.Apply and rounds go through the casino wallet, so the books reconcile.
package seed

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/casino"
	casinofake "soussabet/backend/internal/casino/fake"
	"soussabet/backend/internal/casino/wallet"
	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/office"
	"soussabet/backend/internal/sports/betting"
	"soussabet/backend/internal/sports/feed"
	"soussabet/backend/internal/sports/ingest"
	"soussabet/backend/internal/sports/prices"
	"soussabet/backend/internal/sports/settlement"
)

// ErrNotEmpty: the seed only runs on a database without accounts.
var ErrNotEmpty = errors.New("seed: the database already has accounts")

// The sample matches' feed: the worker's fake feed loads and suspends only its own ("fake") markets.
const sportsProvider = "seed"

// gameProvider is the fake aggregator's, the provider casino.Sync stores its games under.
const gameProvider = "fake"

type player struct {
	id, name, mobile string // id "" takes the next public ID; mobile "" has no login
	balance          money.Millimes
}

type counter struct {
	id, name, governorate, manager, address, mobile string
	balance                                         money.Millimes
	players                                         []player
}

// A region's super admin takes the next public ID: on the empty database the seed needs, SA-01 to SA-04 in order.
type region struct {
	name, region, mobile string
	balance              money.Millimes
	counters             []counter
}

func (c counter) total() money.Millimes {
	t := c.balance
	for _, p := range c.players {
		t += p.balance
	}
	return t
}

func (r region) total() money.Millimes {
	t := r.balance
	for _, c := range r.counters {
		t += c.total()
	}
	return t
}

// The owner's reserve; SA-01, 0142 and 0142's players (but Amira) keep the designs' balances
// (frontend/src/routes/owner/AddFundsPage.tsx, super-admin/data.ts, admin/data.ts).
const reserve money.Millimes = 480_000_000

// The demo logins (frontend/README.md): one password per role.
const ownerMobile = "50 000 001"

var passwords = map[accounts.Role]string{accounts.Owner: "owner-demo", accounts.SuperAdmin: "super-demo",
	accounts.Admin: "admin-demo", accounts.Player: "player-demo"}

// One counter per governorate, spelled as frontend/src/shared/lib/governorates.ts (sign-up matches them exactly).
var regions = []region{
	{"Tunis North", "Grand Tunis & North", "50 000 002", 1_232_000_000, []counter{
		{"0142", "Ariana Soghra", "Ariana", "Karim Trabelsi", "14 Avenue de l'Indépendance, Ariana", "50 000 003", 58_880_000, []player{
			{"P-104233", "Yassine Mansouri", "", 1_250_000},
			{"P-104871", "Ines Gharbi", "", 180_000},
			{"P-105022", "Mehdi Jaziri", "", 0},
			{"P-105310", "Nour Ben Salah", "", 680_000},
			{"P-105602", "Walid Hammami", "", 192_000},
			{"P-105877", "Rania Masmoudi", "", 48_000},
			{"P-106231", "Amine Ben Ali", "", 20_000},
			{"", "Amira Ben Salah", "22 123 456", 250_000}, // the demo player login: her bets and rounds come out of this
		}},
		{"", "Tunis Lafayette", "Tunis", "Sami Ben Amor", "22 Rue de Palestine, Tunis", "50 000 101", 24_500_000, []player{{"", "Oussama Kefi", "", 85_000}}},
		{"", "Ben Arous Mégrine", "Ben Arous", "Hichem Dridi", "5 Avenue Habib Bourguiba, Mégrine", "50 000 102", 18_200_000, []player{{"", "Salma Bouazizi", "", 40_000}}},
		{"", "Manouba Centre", "Manouba", "Lotfi Gharbi", "9 Rue de la République, Manouba", "50 000 103", 12_750_000, []player{{"", "Ahmed Zouari", "", 25_000}}},
		{"", "Bizerte Corniche", "Bizerte", "Anis Mejri", "31 Boulevard Hassen Nouri, Bizerte", "50 000 104", 16_400_000, []player{{"", "Mariem Chebbi", "", 60_000}}},
		{"", "Nabeul Médina", "Nabeul", "Fethi Chaabane", "7 Avenue Farhat Hached, Nabeul", "50 000 105", 21_300_000, []player{{"", "Skander Belhaj", "", 120_000}}},
		{"", "Zaghouan Centre", "Zaghouan", "Nabil Hamdi", "3 Rue Ibn Khaldoun, Zaghouan", "50 000 106", 8_900_000, []player{{"", "Ons Rekik", "", 30_000}}},
	}},
	{"Sahel", "Sahel & Sfax", "50 000 004", 640_000_000, []counter{
		{"", "Sousse Sahloul", "Sousse", "Riadh Jlassi", "18 Boulevard Yahia Ibn Omar, Sousse", "50 000 107", 26_000_000, []player{{"", "Hamza Ouertani", "", 150_000}}},
		{"", "Monastir Skanes", "Monastir", "Mourad Ben Youssef", "4 Route de la Corniche, Monastir", "50 000 108", 19_600_000, []player{{"", "Yosra Mabrouk", "", 70_000}}},
		{"", "Mahdia Hiboun", "Mahdia", "Slim Karoui", "12 Avenue Taher Sfar, Mahdia", "50 000 109", 11_250_000, []player{{"", "Achref Sassi", "", 35_000}}},
		{"", "Kairouan Médina", "Kairouan", "Bilel Ayari", "25 Avenue de la République, Kairouan", "50 000 110", 14_800_000, []player{{"", "Rim Haddad", "", 55_000}}},
		{"", "Sfax Centre", "Sfax", "Moez Ellouze", "40 Avenue Hédi Chaker, Sfax", "50 000 111", 31_700_000, []player{{"", "Firas Kammoun", "", 200_000}}},
	}},
	{"North West", "North-West & Centre-West", "50 000 005", 410_000_000, []counter{
		{"", "Béja Centre", "Béja", "Hatem Ouni", "8 Avenue Habib Bourguiba, Béja", "50 000 112", 9_400_000, []player{{"", "Wassim Dhifallah", "", 45_000}}},
		{"", "Jendouba Centre", "Jendouba", "Kamel Saidi", "15 Rue de Tunis, Jendouba", "50 000 113", 7_800_000, []player{{"", "Asma Toumi", "", 20_000}}},
		{"", "Le Kef Centre", "Le Kef", "Adel Mansour", "2 Place de l'Indépendance, Le Kef", "50 000 114", 8_100_000, []player{{"", "Ghassen Ferchichi", "", 30_000}}},
		{"", "Siliana Centre", "Siliana", "Tarek Ben Hassine", "11 Avenue Habib Bourguiba, Siliana", "50 000 115", 6_500_000, []player{{"", "Nesrine Khelifi", "", 25_000}}},
		{"", "Kasserine Centre", "Kasserine", "Mohamed Amri", "6 Rue de la Liberté, Kasserine", "50 000 116", 7_200_000, []player{{"", "Aymen Brahmi", "", 15_000}}},
		{"", "Sidi Bouzid Centre", "Sidi Bouzid", "Faouzi Nasri", "19 Avenue Farhat Hached, Sidi Bouzid", "50 000 117", 8_600_000, []player{{"", "Sirine Ghodbane", "", 40_000}}},
	}},
	{"South", "South", "50 000 006", 380_000_000, []counter{
		{"", "Gabès Centre", "Gabès", "Ali Fourati", "10 Avenue Habib Bourguiba, Gabès", "50 000 118", 13_900_000, []player{{"", "Khalil Bouzid", "", 60_000}}},
		{"", "Djerba Houmt Souk", "Médenine", "Habib Gmar", "3 Rue de Bizerte, Houmt Souk", "50 000 119", 22_400_000, []player{{"", "Emna Lahmar", "", 90_000}}},
		{"", "Tataouine Centre", "Tataouine", "Mabrouk Dhaoui", "14 Avenue Hédi Chaker, Tataouine", "50 000 120", 6_300_000, []player{{"", "Seif Chouchane", "", 20_000}}},
		{"", "Gafsa Centre", "Gafsa", "Noureddine Abidi", "21 Rue Ali Belhouane, Gafsa", "50 000 121", 10_100_000, []player{{"", "Hana Mejdoub", "", 35_000}}},
		{"", "Tozeur Centre", "Tozeur", "Jamel Boukhris", "5 Avenue Abou El Kacem Chebbi, Tozeur", "50 000 122", 7_700_000, []player{{"", "Bassem Tlili", "", 45_000}}},
		{"", "Kébili Douz", "Kébili", "Salah Ghanmi", "9 Avenue des Martyrs, Douz", "50 000 123", 6_900_000, []player{{"", "Dorra Jebali", "", 25_000}}},
	}},
}

// Funds requests to the level above, by display name; a filled one is answered with a transfer, as the office does.
var requests = []struct {
	from   string
	amount money.Millimes
	note   string
	filled bool
}{
	{"Ariana Soghra", 5_000_000, "Weekend float", false},
	{"Kasserine Centre", 2_000_000, "Opening float", false},
	{"South", 50_000_000, "Season start", false},
	{"Sousse Sahloul", 3_000_000, "Derby day", true},
}

type price struct {
	id, name string
	odds     money.OddsCenti
}

type market struct {
	typ, spec string
	prices    []price
	result    map[string]feed.Outcome // finished matches: settled after the commit
}

func x12(home, draw, away money.OddsCenti) market {
	return market{typ: "1x2", prices: []price{{"1", "1", home}, {"x", "X", draw}, {"2", "2", away}}}
}

func total(over, under money.OddsCenti) market {
	return market{typ: "total", spec: "2.5", prices: []price{{"over", "Over 2.5", over}, {"under", "Under 2.5", under}}}
}

func winner(home, away money.OddsCenti) market {
	return market{typ: "winner", prices: []price{{"1", "1", home}, {"2", "2", away}}}
}

// won is m settled: outcome won, the others lost.
func (m market) won(outcome string) market {
	m.result = map[string]feed.Outcome{}
	for _, p := range m.prices {
		m.result[p.id] = feed.Lost
	}
	m.result[outcome] = feed.Won
	return m
}

type match struct {
	id, sport, category, competitionID, competition, home, away string
	start                                                       time.Duration // from this hour; finished ones are past
	score                                                       []int32       // finished matches only
	markets                                                     []market
}

const day = 24 * time.Hour

// Sample matches: upcoming ones take bets in the app until kick-off; finished ones settle the bets placed on them.
var matches = []match{
	{"seed-ess-css", "football", "Tunisia", "seed-tn-ligue-1", "Ligue 1", "Étoile du Sahel", "CS Sfaxien", day + 3*time.Hour, nil, []market{x12(205, 310, 360), total(220, 165)}},
	{"seed-usm-st", "football", "Tunisia", "seed-tn-ligue-1", "Ligue 1", "US Monastir", "Stade Tunisien", 2 * day, nil, []market{x12(195, 320, 390)}},
	{"seed-ars-che", "football", "England", "seed-epl", "Premier League", "Arsenal", "Chelsea", 3 * day, nil, []market{x12(180, 375, 420), total(170, 215)}},
	{"seed-rma-sev", "football", "Spain", "seed-laliga", "LaLiga", "Real Madrid", "Sevilla", 4 * day, nil, []market{x12(145, 460, 650)}},
	{"seed-lal-bos", "basketball", "USA", "seed-nba", "NBA", "LA Lakers", "Boston Celtics", day + 6*time.Hour, nil, []market{winner(190, 190)}},
	{"seed-djo-sin", "tennis", "ATP", "seed-atp-paris", "Paris", "N. Djokovic", "J. Sinner", 2*day + 2*time.Hour, nil, []market{winner(210, 172)}},
	{"seed-ca-usbg", "football", "Tunisia", "seed-tn-ligue-1", "Ligue 1", "Club Africain", "US Ben Guerdane", -day, []int32{2, 1}, []market{x12(175, 340, 450).won("1"), total(195, 185).won("over")}},
	{"seed-liv-mci", "football", "England", "seed-epl", "Premier League", "Liverpool", "Manchester City", -2 * day, []int32{1, 1}, []market{x12(230, 360, 280).won("x"), total(160, 230).won("under")}},
	{"seed-juv-mil", "football", "Italy", "seed-serie-a", "Serie A", "Juventus", "AC Milan", -day - 4*time.Hour, []int32{0, 2}, []market{x12(210, 320, 350).won("2")}},
	{"seed-gsw-mil", "basketball", "USA", "seed-nba", "NBA", "Golden State Warriors", "Milwaukee Bucks", -day + 2*time.Hour, []int32{112, 108}, []market{winner(185, 195).won("1")}},
}

// Bets on the sample matches, each pick "match/market:outcome" (the market as the feed names it: match/type[/spec]).
var bets = []struct {
	player string
	stake  money.Millimes
	picks  []string
}{
	{"Amira Ben Salah", 10_000, []string{"seed-ess-css/1x2:1"}},
	{"Amira Ben Salah", 5_000, []string{"seed-ars-che/1x2:1", "seed-rma-sev/1x2:1", "seed-lal-bos/winner:1"}},
	{"Amira Ben Salah", 20_000, []string{"seed-ca-usbg/1x2:1"}},
	{"Amira Ben Salah", 15_000, []string{"seed-liv-mci/1x2:1"}},
	{"Amira Ben Salah", 5_000, []string{"seed-ca-usbg/total/2.5:over", "seed-juv-mil/1x2:2"}},
	{"Amira Ben Salah", 8_000, []string{"seed-liv-mci/total/2.5:over", "seed-gsw-mil/winner:1"}},
	{"Oussama Kefi", 12_000, []string{"seed-djo-sin/winner:2"}},
	{"Hamza Ouertani", 50_000, []string{"seed-ess-css/1x2:2"}},
	{"Hamza Ouertani", 30_000, []string{"seed-juv-mil/1x2:1"}},
	{"Firas Kammoun", 40_000, []string{"seed-liv-mci/1x2:x"}},
	{"Firas Kammoun", 10_000, []string{"seed-usm-st/1x2:1", "seed-ars-che/total/2.5:over"}},
	{"Emna Lahmar", 20_000, []string{"seed-gsw-mil/winner:2"}},
	{"Skander Belhaj", 25_000, []string{"seed-ca-usbg/total/2.5:over"}},
}

// Casino rounds on the fake aggregator's games: each round stakes stake and pays its prize (0: lost).
var rounds = []struct {
	player, game string
	stake        money.Millimes
	prizes       []money.Millimes
}{
	{"Amira Ben Salah", "bulldog-bonanza", 2_000, []money.Millimes{0, 4_000, 0, 0, 10_000, 0}},
	{"Amira Ben Salah", "european-roulette", 5_000, []money.Millimes{0, 10_000, 0}},
	{"Hamza Ouertani", "classic-blackjack", 10_000, []money.Millimes{20_000, 0, 0, 20_000}},
	{"Firas Kammoun", "lucky-bandana", 5_000, []money.Millimes{0, 0, 15_000, 0}},
	{"Emna Lahmar", "bone-collector", 1_000, []money.Millimes{0, 2_000, 0}},
}

// CheckEnv allows the seed only in dev and staging: never in production, nor with ENV unset or misspelt.
func CheckEnv(env string) error {
	if env != "dev" && env != "staging" {
		return fmt.Errorf("seed: refused with ENV=%q (dev or staging only)", env)
	}
	return nil
}

// Demo seeds the sample data. The accounts, balances, requests and bets go in one transaction: all of it or nothing.
// Then, through the code the app runs, the fake aggregator's games are synced, the finished matches settle and the
// casino rounds are played. keys seals the mobiles and hashes the passwords, so it must be the keyring the api runs
// with.
func Demo(ctx context.Context, pool *pgxpool.Pool, keys *crypto.Keyring) error {
	now := time.Now()
	s := &seeder{keys: keys, byName: map[string]accounts.Account{}}
	err := db.WithTx(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		s.tx, s.q = tx, New(tx)
		exists, err := s.q.HasAccounts(ctx)
		if err != nil {
			return fmt.Errorf("seed: %w", err)
		}
		if exists {
			return ErrNotEmpty
		}
		if err = s.network(ctx); err != nil {
			return err
		}
		if err = s.askFunds(ctx); err != nil {
			return err
		}
		return s.sports(ctx, now)
	})
	if err != nil {
		return err
	}
	if err = s.play(ctx, pool, now); err != nil {
		return fmt.Errorf("%w (the accounts are in already: wipe the database to seed again)", err)
	}
	return nil
}

// Owner creates the production network's root on an empty database: the owner account and its login, with a random
// password that must change at the first sign-in (the office then enrols the authenticator). The password is
// returned once, to print; it's never stored in clear or logged. Allowed in every environment: it's how
// production starts.
func Owner(ctx context.Context, pool *pgxpool.Pool, keys *crypto.Keyring, mobile, name string) (string, error) {
	password := rand.Text() // 26 base32 characters, 130 bits
	err := db.WithTx(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		exists, err := New(tx).HasAccounts(ctx)
		if err != nil {
			return fmt.Errorf("owner: %w", err)
		}
		if exists {
			return ErrNotEmpty
		}
		a, err := accounts.Create(ctx, tx, accounts.CreateInput{Role: accounts.Owner, DisplayName: name})
		if err != nil {
			return fmt.Errorf("owner: %w", err)
		}
		return (&auth.Service{Keys: keys}).SetLogin(ctx, tx, a.ID, mobile, password, true)
	})
	if err != nil {
		return "", err
	}
	return password, nil
}

type seeder struct {
	keys    *crypto.Keyring
	tx      pgx.Tx
	q       *Queries
	byName  map[string]accounts.Account // every account, by display name
	results []feed.Result               // the finished matches' markets, settled after the commit
	prices  []prices.PriceChange        // the sample markets and prices, published after the commit
}

// create makes an account under parent, with its login (when it has a mobile) and its staff profile.
func (s *seeder) create(ctx context.Context, parent accounts.Account, role accounts.Role, id, name, mobile string,
	profile office.InsertProfileParams) (accounts.Account, error) {
	a, err := accounts.Create(ctx, s.tx, accounts.CreateInput{ParentID: parent.ID, Role: role, DisplayName: name,
		CreatedBy: parent.ID, PublicID: id})
	if err != nil {
		return a, fmt.Errorf("seed: %s: %w", name, err)
	}
	s.byName[name] = a
	if mobile != "" {
		if err = (&auth.Service{Keys: s.keys}).SetLogin(ctx, s.tx, a.ID, mobile, passwords[role], false); err != nil {
			return a, fmt.Errorf("seed: login %s: %w", name, err)
		}
	}
	if role == accounts.SuperAdmin || role == accounts.Admin {
		profile.AccountID = a.ID
		if err = office.New(s.tx).InsertProfile(ctx, profile); err != nil {
			return a, fmt.Errorf("seed: profile %s: %w", name, err)
		}
	}
	return a, nil
}

func (s *seeder) wallet(ctx context.Context, account *int64, kind string) (int64, error) {
	return s.q.WalletID(ctx, WalletIDParams{AccountID: account, Kind: kind})
}

func (s *seeder) send(ctx context.Context, kind ledger.Kind, prefix string, by, from, to int64, amount money.Millimes) (ledger.Txn, error) {
	if amount == 0 {
		return ledger.Txn{}, nil
	}
	return ledger.Post(ctx, s.tx, ledger.Posting{Kind: kind, Prefix: prefix, InitiatorID: by,
		Legs: []ledger.Leg{{WalletID: from, Amount: -amount}, {WalletID: to, Amount: amount}}})
}

// network creates the accounts top down: new TND into the reserve, then each level keeps its balance and sends the
// rest down.
func (s *seeder) network(ctx context.Context) error {
	owner, err := s.create(ctx, accounts.Account{}, accounts.Owner, "", "Owner", ownerMobile, office.InsertProfileParams{})
	if err != nil {
		return err
	}
	mint, err := s.wallet(ctx, nil, "mint")
	if err != nil {
		return fmt.Errorf("seed: mint: %w", err)
	}
	reserveW, err := s.wallet(ctx, &owner.ID, "reserve")
	if err != nil {
		return fmt.Errorf("seed: reserve: %w", err)
	}
	all := reserve
	for _, r := range regions {
		all += r.total()
	}
	if _, err = s.send(ctx, ledger.KindReserveAddition, ledger.PrefixTX, owner.ID, mint, reserveW, all); err != nil {
		return fmt.Errorf("seed: reserve: %w", err)
	}
	for _, r := range regions {
		sa, err := s.create(ctx, owner, accounts.SuperAdmin, "", r.name, r.mobile, office.InsertProfileParams{Region: &r.region})
		if err != nil {
			return err
		}
		saW, err := s.wallet(ctx, &sa.ID, "balance")
		if err != nil {
			return fmt.Errorf("seed: %s: %w", r.name, err)
		}
		if _, err = s.send(ctx, ledger.KindTransfer, ledger.PrefixTX, owner.ID, reserveW, saW, r.total()); err != nil {
			return fmt.Errorf("seed: to %s: %w", r.name, err)
		}
		for _, c := range r.counters {
			if err = s.counter(ctx, sa, saW, c); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *seeder) counter(ctx context.Context, sa accounts.Account, saW int64, c counter) error {
	shop, err := s.create(ctx, sa, accounts.Admin, c.id, c.name, c.mobile, office.InsertProfileParams{
		Governorate: &c.governorate, ManagerName: &c.manager, ShopAddress: &c.address})
	if err != nil {
		return err
	}
	shopW, err := s.wallet(ctx, &shop.ID, "balance")
	if err != nil {
		return fmt.Errorf("seed: %s: %w", c.name, err)
	}
	if _, err = s.send(ctx, ledger.KindTransfer, ledger.PrefixTX, sa.ID, saW, shopW, c.total()); err != nil {
		return fmt.Errorf("seed: to %s: %w", c.name, err)
	}
	for _, p := range c.players {
		pl, err := s.create(ctx, shop, accounts.Player, p.id, p.name, p.mobile, office.InsertProfileParams{})
		if err != nil {
			return err
		}
		pw, err := ledger.PlayerWalletsOf(ctx, s.tx, pl.ID)
		if err != nil {
			return err
		}
		if _, err = s.send(ctx, ledger.KindTopUp, ledger.PrefixTP, shop.ID, shopW, pw.Cash, p.balance); err != nil {
			return fmt.Errorf("seed: top up %s: %w", p.name, err)
		}
	}
	return nil
}

// askFunds opens the funds requests; a filled one gets its transfer and is closed on it, as the office's fill does.
func (s *seeder) askFunds(ctx context.Context) error {
	q := office.New(s.tx)
	for _, r := range requests {
		from := s.byName[r.from]
		to := *from.ParentID
		ref, err := q.AskFunds(ctx, office.AskFundsParams{FromID: from.ID, ToID: to, Amount: int64(r.amount), Note: r.note})
		if err != nil {
			return fmt.Errorf("seed: request from %s: %w", r.from, err)
		}
		if !r.filled {
			continue
		}
		req, err := q.LockRequest(ctx, office.LockRequestParams{Ref: ref, ToID: to})
		if err != nil {
			return err
		}
		fromW, err0 := s.wallet(ctx, &to, "balance") // super admins send from their balance (the owner's would be reserve)
		toW, err1 := s.wallet(ctx, &from.ID, "balance")
		if err = errors.Join(err0, err1); err != nil {
			return fmt.Errorf("seed: request %s: %w", ref, err)
		}
		txn, err := s.send(ctx, ledger.KindTransfer, ledger.PrefixTX, to, fromW, toW, r.amount)
		if err != nil {
			return fmt.Errorf("seed: fill %s: %w", ref, err)
		}
		if err = q.DecideRequest(ctx, office.DecideRequestParams{ID: req.ID, Status: "filled", DecidedBy: &to, TxnID: &txn.ID}); err != nil {
			return err
		}
	}
	return nil
}

type pick struct {
	outcome int64
	odds    money.OddsCenti
}

// sports stores the sample matches as ingestion does (prices at version 1) and places the bets as bet placement
// does after its checks: the stake from cash, the bet and its legs at the stored prices.
func (s *seeder) sports(ctx context.Context, now time.Time) error {
	in := ingest.New(s.tx)
	picks := map[string]pick{}
	competitions := map[string]int64{}
	for _, m := range matches {
		if err := in.AddSport(ctx, m.sport); err != nil {
			return err
		}
		comp, ok := competitions[m.competitionID]
		if !ok {
			var err error
			comp, err = in.UpsertCompetition(ctx, ingest.UpsertCompetitionParams{Provider: sportsProvider, ProviderID: m.competitionID,
				Sport: m.sport, Category: m.category, Name: m.competition})
			if err != nil {
				return fmt.Errorf("seed: %s: %w", m.competition, err)
			}
			competitions[m.competitionID] = comp
		}
		ev := ingest.UpsertEventParams{Provider: sportsProvider, ProviderID: m.id, CompetitionID: comp, Home: m.home, Away: m.away,
			StartTime: now.Truncate(time.Hour).Add(m.start), Status: feed.NotStarted}
		status := feed.Open
		if m.score != nil {
			ev.Status, ev.ScoreHome, ev.ScoreAway, status = feed.Finished, &m.score[0], &m.score[1], feed.Suspended
		}
		event, err := in.UpsertEvent(ctx, ev)
		if err != nil {
			return fmt.Errorf("seed: %s: %w", m.id, err)
		}
		for _, mk := range m.markets {
			pid := m.id + "/" + mk.typ
			if mk.spec != "" {
				pid += "/" + mk.spec
			}
			row, err := in.UpsertMarket(ctx, ingest.UpsertMarketParams{Provider: sportsProvider, ProviderID: pid, EventID: event,
				Type: mk.typ, Specifiers: mk.spec, Status: status})
			if err != nil {
				return fmt.Errorf("seed: %s: %w", pid, err)
			}
			s.prices = append(s.prices, prices.PriceChange{Event: event, Market: row.ID, Status: status})
			var save ingest.SavePricesParams
			for _, p := range mk.prices {
				id, err := in.UpsertOutcome(ctx, ingest.UpsertOutcomeParams{MarketID: row.ID, ProviderID: p.id, Name: p.name})
				if err != nil {
					return fmt.Errorf("seed: %s: %w", pid, err)
				}
				picks[pid+":"+p.id] = pick{id, p.odds}
				s.prices = append(s.prices, prices.PriceChange{Event: event, Market: row.ID, Outcome: id, Odds: p.odds, Version: 1})
				save.OutcomeIds, save.Odds, save.Versions = append(save.OutcomeIds, id), append(save.Odds, int32(p.odds)), append(save.Versions, 1)
			}
			if err := in.SavePrices(ctx, save); err != nil {
				return fmt.Errorf("seed: %s: %w", pid, err)
			}
			if mk.result != nil {
				s.results = append(s.results, feed.Result{MarketID: pid, Outcomes: mk.result, Version: 1})
			}
		}
	}

	bq := betting.New(s.tx)
	house, err := bq.HouseWallet(ctx)
	if err != nil {
		return err
	}
	for _, b := range bets {
		player := s.byName[b.player]
		legs := betting.InsertLegsParams{}
		odds := make([]money.OddsCenti, len(b.picks))
		for i, key := range b.picks {
			p, ok := picks[key]
			if !ok {
				return fmt.Errorf("seed: no outcome %s", key)
			}
			odds[i] = p.odds
			legs.OutcomeIds, legs.Odds, legs.Versions = append(legs.OutcomeIds, p.outcome), append(legs.Odds, int32(p.odds)), append(legs.Versions, 1)
		}
		ret, err := money.Return(b.stake, odds)
		if err != nil {
			return err
		}
		pw, err := ledger.PlayerWalletsOf(ctx, s.tx, player.ID)
		if err != nil {
			return err
		}
		stake, err := ledger.StakeLegs(ctx, s.tx, pw, b.stake)
		if err != nil {
			return fmt.Errorf("seed: %s's bet: %w", b.player, err)
		}
		txn, err := ledger.Post(ctx, s.tx, ledger.Posting{Kind: ledger.KindStake, Prefix: ledger.PrefixBT, InitiatorID: player.ID,
			Meta: map[string]any{"product": "sports"}, Legs: append(stake, ledger.Leg{WalletID: house, Amount: b.stake})})
		if err != nil {
			return err
		}
		mode := "single"
		if len(b.picks) > 1 {
			mode = "multiple"
		}
		row, err := bq.InsertBet(ctx, betting.InsertBetParams{Ref: txn.Ref, PlayerID: player.ID, Mode: mode, Stake: int64(b.stake),
			PotentialReturn: int64(ret), StakeTxnID: txn.ID})
		if err != nil {
			return err
		}
		legs.BetID = row.ID
		if err = bq.InsertLegs(ctx, legs); err != nil {
			return err
		}
	}
	return nil
}

// play runs after the commit, through the app's own code: the sample prices on the price bus (as ingestion
// publishes, so a running api's price cache takes bets on them without a restart), the fake aggregator's games (so
// the lobby isn't empty until the worker's first sync), the finished matches' results, then the casino rounds, each
// on its own launch.
func (s *seeder) play(ctx context.Context, pool *pgxpool.Pool, now time.Time) error {
	if err := (&prices.PG{Pool: pool}).Publish(ctx, s.prices); err != nil {
		return fmt.Errorf("seed: prices: %w", err)
	}
	if err := casino.Sync(ctx, pool, &casinofake.Fake{Now: time.Now}, gameProvider, now); err != nil {
		return fmt.Errorf("seed: games: %w", err)
	}
	for _, r := range s.results {
		if err := settlement.Apply(ctx, pool, sportsProvider, r); err != nil {
			return fmt.Errorf("seed: settle %s: %w", r.MarketID, err)
		}
	}
	wal := &wallet.Service{Pool: pool, Provider: gameProvider, Now: time.Now}
	for _, r := range rounds {
		player := s.byName[r.player]
		g, err := casino.New(pool).GameBySlug(ctx, r.game)
		if err != nil {
			return fmt.Errorf("seed: game %s: %w", r.game, err)
		}
		token, hash := crypto.NewToken()
		if err = casino.New(pool).InsertLaunch(ctx, casino.InsertLaunchParams{TokenHash: hash[:], PlayerID: player.ID, GameID: g.ID,
			CreatedAt: now, ExpiresAt: now.Add(5 * time.Minute)}); err != nil {
			return err
		}
		// The game's first load: the aggregator authenticates the launch.
		if _, err = wallet.New(pool).Authenticate(ctx, wallet.AuthenticateParams{Now: now, TokenHash: hash[:], Provider: gameProvider,
			GameID: g.ProviderGameID}); err != nil {
			return fmt.Errorf("seed: launch %s: %w", r.game, err)
		}
		for _, prize := range r.prizes {
			if err = wal.Round(ctx, token, g.ProviderGameID, r.stake, prize); err != nil {
				return fmt.Errorf("seed: %s's round of %s: %w", r.player, r.game, err)
			}
		}
	}
	return nil
}
