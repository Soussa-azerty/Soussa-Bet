//go:build integration

package ledger_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
)

// net is a small network: owner → SA-01 → admin 0142 → player, plus SA-02 beside SA-01.
type net struct {
	owner, sa1, sa2, admin, player accounts.Account
}

func newNet(t testing.TB, pool *pgxpool.Pool) net {
	t.Helper()
	var n net
	mk := func(parent *accounts.Account, role accounts.Role, name string) accounts.Account {
		in := accounts.CreateInput{Role: role, DisplayName: name}
		if parent != nil {
			in.ParentID, in.CreatedBy = parent.ID, parent.ID
		}
		var a accounts.Account
		err := db.WithTx(context.Background(), pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
			var err error
			a, err = accounts.Create(context.Background(), tx, in)
			return err
		})
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		return a
	}
	n.owner = mk(nil, accounts.Owner, "Owner")
	n.sa1 = mk(&n.owner, accounts.SuperAdmin, "Tunis North")
	n.sa2 = mk(&n.owner, accounts.SuperAdmin, "Sfax")
	n.admin = mk(&n.sa1, accounts.Admin, "Ariana Soghra")
	n.player = mk(&n.admin, accounts.Player, "Yassine Mansouri")
	return n
}

// wallet returns the wallet ID of an account's kind, or of a system wallet when account is 0.
func wallet(t testing.TB, pool *pgxpool.Pool, account int64, kind string) int64 {
	t.Helper()
	var id int64
	err := pool.QueryRow(context.Background(), `SELECT id FROM wallets WHERE kind = $2
		AND account_id IS NOT DISTINCT FROM nullif($1, 0)`, account, kind).Scan(&id)
	if err != nil {
		t.Fatalf("wallet %d/%s: %v", account, kind, err)
	}
	return id
}

func balance(t testing.TB, pool *pgxpool.Pool, wallet int64) money.Millimes {
	t.Helper()
	var b int64
	if err := pool.QueryRow(context.Background(), `SELECT balance FROM wallets WHERE id = $1`, wallet).Scan(&b); err != nil {
		t.Fatal(err)
	}
	return money.Millimes(b)
}

func post(pool *pgxpool.Pool, p ledger.Posting) (ledger.Txn, error) {
	var txn ledger.Txn
	err := db.WithTx(context.Background(), pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		var err error
		txn, err = ledger.Post(context.Background(), tx, p)
		return err
	})
	return txn, err
}

// move posts amount from one wallet to another.
func move(from, to int64, amount money.Millimes) ledger.Posting {
	return ledger.Posting{Kind: ledger.KindTransfer, Prefix: ledger.PrefixTX,
		Legs: []ledger.Leg{{WalletID: from, Amount: -amount}, {WalletID: to, Amount: amount}}}
}

func count(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPostRejectsUnbalanced(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	n := newNet(t, pool)
	mint, cash := wallet(t, pool, 0, "mint"), wallet(t, pool, n.player.ID, "cash")
	for _, legs := range [][]ledger.Leg{
		{{WalletID: mint, Amount: -5000}, {WalletID: cash, Amount: 4000}},
		{{WalletID: mint, Amount: math.MaxInt64}, {WalletID: mint, Amount: math.MaxInt64}, {WalletID: cash, Amount: 2}}, // wraps to 0
	} {
		if _, err := post(pool, ledger.Posting{Kind: ledger.KindTransfer, Prefix: ledger.PrefixTX, Legs: legs}); !errors.Is(err, ledger.ErrUnbalanced) {
			t.Errorf("legs %v: err = %v, want ErrUnbalanced", legs, err)
		}
	}
	if c := count(t, pool, `SELECT count(*) FROM ledger_txns`); c != 0 {
		t.Fatalf("%d transactions written", c)
	}
}

func TestPostRejectsSingleLeg(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	mint := wallet(t, pool, 0, "mint")
	if _, err := post(pool, ledger.Posting{Kind: ledger.KindTransfer, Prefix: ledger.PrefixTX,
		Legs: []ledger.Leg{{WalletID: mint, Amount: 5000}}}); !errors.Is(err, ledger.ErrUnbalanced) {
		t.Fatalf("one leg: err = %v, want ErrUnbalanced", err)
	}
	if _, err := post(pool, ledger.Posting{Kind: ledger.KindTransfer, Prefix: ledger.PrefixTX,
		Legs: []ledger.Leg{{WalletID: mint, Amount: 0}, {WalletID: mint, Amount: 0}}}); !errors.Is(err, ledger.ErrEmptyLeg) {
		t.Fatalf("zero legs: err = %v, want ErrEmptyLeg", err)
	}
}

func TestPostUnknownWalletOrPrefix(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	mint := wallet(t, pool, 0, "mint")
	if _, err := post(pool, move(mint, 999999, 1000)); !errors.Is(err, ledger.ErrWalletNotFound) {
		t.Fatalf("unknown wallet: err = %v, want ErrWalletNotFound", err)
	}
	p := move(mint, wallet(t, pool, 0, "house"), 1000)
	p.Prefix = "ZZ-"
	if _, err := post(pool, p); err == nil {
		t.Fatal("unknown prefix accepted")
	}
}

func TestPostInsufficientFunds(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	n := newNet(t, pool)
	mint, house, cash := wallet(t, pool, 0, "mint"), wallet(t, pool, 0, "house"), wallet(t, pool, n.player.ID, "cash")
	if _, err := post(pool, move(mint, cash, 5000)); err != nil {
		t.Fatal(err)
	}
	_, err := post(pool, move(cash, house, 5001))
	var insufficient ledger.InsufficientFundsError
	if !errors.As(err, &insufficient) || insufficient.Kind != "cash" || insufficient.WalletID != cash {
		t.Fatalf("debit 5.001 from 5.000: err = %v, want InsufficientFundsError{cash}", err)
	}
	if msg := err.Error(); !strings.Contains(msg, "cash") || !strings.Contains(msg, strconv.FormatInt(cash, 10)) {
		t.Fatalf("message %q should name the wallet kind and ID", msg)
	}
	if b := balance(t, pool, cash); b != 5000 {
		t.Fatalf("cash = %d after the refused debit, want 5000", b)
	}
	if c := count(t, pool, `SELECT count(*) FROM ledger_txns`); c != 1 {
		t.Fatalf("%d transactions, want 1 (nothing written for the refusal)", c)
	}
}

func TestPostWritesBalanceAfter(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	n := newNet(t, pool)
	mint, cash := wallet(t, pool, 0, "mint"), wallet(t, pool, n.player.ID, "cash")
	for _, amount := range []money.Millimes{12500, 7500, -3000} {
		if _, err := post(pool, move(mint, cash, amount)); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := pool.Query(context.Background(), `SELECT balance_after FROM ledger_entries WHERE wallet_id = $1 ORDER BY id`, cash)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil || !slices.Equal(got, []int64{12500, 20000, 17000}) {
		t.Fatalf("cash balance_after = %v, %v; want [12500 20000 17000]", got, err)
	}
	if b := balance(t, pool, cash); b != 17000 {
		t.Fatalf("cash = %d, want 17000", b)
	}
	if b := balance(t, pool, mint); b != -17000 {
		t.Fatalf("mint = %d, want -17000 (no floor)", b)
	}
}

func TestPostRejectsBalanceOverflow(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	mint, house := wallet(t, pool, 0, "mint"), wallet(t, pool, 0, "house")
	if _, err := post(pool, move(mint, house, math.MaxInt64)); err != nil {
		t.Fatal(err)
	}
	if _, err := post(pool, move(mint, house, math.MaxInt64)); !errors.Is(err, money.ErrOverflow) {
		t.Fatalf("second MaxInt64 move: err = %v, want money.ErrOverflow", err)
	}
	if b := balance(t, pool, house); b != math.MaxInt64 {
		t.Fatalf("house = %d, want MaxInt64 (the overflowing posting wrote nothing)", b)
	}
}

func TestPostStoresKindMetaAndInitiator(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	n := newNet(t, pool)
	p := move(wallet(t, pool, 0, "mint"), wallet(t, pool, n.owner.ID, "reserve"), 1_000_000)
	p.Kind, p.InitiatorID, p.Meta = ledger.KindReserveAddition, n.owner.ID, map[string]any{"note": "opening float"}
	txn, err := post(pool, p)
	if err != nil {
		t.Fatal(err)
	}
	var kind, note string
	var initiator int64
	err = pool.QueryRow(context.Background(), `SELECT kind, initiator_id, meta->>'note' FROM ledger_txns WHERE id = $1`,
		txn.ID).Scan(&kind, &initiator, &note)
	if err != nil || kind != "reserve_addition" || initiator != n.owner.ID || note != "opening float" {
		t.Fatalf("stored kind %q initiator %d note %q, %v", kind, initiator, note, err)
	}
	var system *int64
	txn, err = post(pool, move(wallet(t, pool, 0, "mint"), wallet(t, pool, 0, "house"), 1))
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(context.Background(), `SELECT initiator_id FROM ledger_txns WHERE id = $1`, txn.ID).Scan(&system); err != nil || system != nil {
		t.Fatalf("system posting initiator = %v, %v; want NULL", system, err)
	}
}

func TestRefFormat(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	n := newNet(t, pool)
	mint, cash := wallet(t, pool, 0, "mint"), wallet(t, pool, n.player.ID, "cash")
	format := regexp.MustCompile(`^TP-([0-9]+)$`)
	last := int64(0)
	for range 3 {
		p := move(mint, cash, 1000)
		p.Kind, p.Prefix = ledger.KindTopUp, ledger.PrefixTP
		txn, err := post(pool, p)
		if err != nil {
			t.Fatal(err)
		}
		m := format.FindStringSubmatch(txn.Ref)
		if m == nil {
			t.Fatalf("ref %q is not TP- + digits", txn.Ref)
		}
		num, _ := strconv.ParseInt(m[1], 10, 64)
		if num <= last {
			t.Fatalf("ref %q not after %d", txn.Ref, last)
		}
		last = num
		if txn.ID == 0 || txn.CreatedAt.IsZero() {
			t.Fatalf("txn = %+v", txn)
		}
	}
}

func TestPostScopesAllAncestors(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	n := newNet(t, pool)
	mint, float, cash := wallet(t, pool, 0, "mint"), wallet(t, pool, n.admin.ID, "balance"), wallet(t, pool, n.player.ID, "cash")
	if _, err := post(pool, move(mint, float, 50000)); err != nil {
		t.Fatal(err)
	}
	p := move(float, cash, 20000)
	p.Kind, p.Prefix, p.InitiatorID = ledger.KindTopUp, ledger.PrefixTP, n.admin.ID
	txn, err := post(pool, p)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := pool.Query(context.Background(), `SELECT ancestor_account_id FROM ledger_txn_scopes WHERE txn_id = $1 ORDER BY 1`, txn.ID)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	want := []int64{n.owner.ID, n.sa1.ID, n.admin.ID, n.player.ID}
	slices.Sort(want)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("scopes = %v, %v; want player, 0142, SA-01, owner = %v (never SA-02 %d)", got, err, want, n.sa2.ID)
	}
}

// TestConcurrentDebitsNeverOverdraw is Review Focus #1: 50 debits of 10.000 race for 100.000; exactly 10 win.
func TestConcurrentDebitsNeverOverdraw(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	n := newNet(t, pool)
	mint, house, cash := wallet(t, pool, 0, "mint"), wallet(t, pool, 0, "house"), wallet(t, pool, n.player.ID, "cash")
	if _, err := post(pool, move(mint, cash, 100_000)); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 50)
	for range 50 {
		wg.Go(func() {
			_, err := post(pool, move(cash, house, 10_000))
			results <- err
		})
	}
	wg.Wait()
	close(results)
	ok, refused := 0, 0
	for err := range results {
		var insufficient ledger.InsufficientFundsError
		switch {
		case err == nil:
			ok++
		case errors.As(err, &insufficient):
			refused++
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	if ok != 10 || refused != 40 {
		t.Fatalf("%d succeeded and %d refused, want 10 and 40", ok, refused)
	}
	if b := balance(t, pool, cash); b != 0 {
		t.Fatalf("cash = %d, want 0", b)
	}
	if s := count(t, pool, `SELECT coalesce(sum(amount), 0) FROM ledger_entries WHERE wallet_id = $1`, cash); s != 0 {
		t.Fatalf("cash entries sum to %d, want 0", s)
	}
}

// TestPostUnderAGivenRef: a movement can carry a reference made before it (an online deposit's DP-, handed to the
// player and the provider when the deposit opened); it must be of the posting's prefix, and a second movement under
// it is refused — one credit per deposit.
func TestPostUnderAGivenRef(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	n := newNet(t, pool)
	mint, cash := wallet(t, pool, 0, "mint"), wallet(t, pool, n.player.ID, "cash")
	p := ledger.Posting{Kind: ledger.KindDeposit, Prefix: ledger.PrefixDP, Ref: "DP-77",
		Legs: []ledger.Leg{{WalletID: mint, Amount: -5_000}, {WalletID: cash, Amount: 5_000}}}
	txn, err := post(pool, p)
	if err != nil || txn.Ref != "DP-77" {
		t.Fatalf("Post under DP-77 = %+v, %v", txn, err)
	}
	if _, err := post(pool, p); err == nil {
		t.Error("a second movement under DP-77 was posted")
	}
	p.Ref = "WD-78"
	if _, err := post(pool, p); err == nil {
		t.Error("a DP- posting under WD-78 was posted")
	}
	if b := balance(t, pool, cash); b != 5_000 {
		t.Errorf("cash = %d, want 5 000 (one credit)", b)
	}
}

// A posting tells each player whose wallets it moved, once it commits: realtime's "wallet" event (topic
// wallet:<player>), which every API instance relays to their streams. Staff and system wallets send nothing, nor
// does a rolled-back posting.
func TestPostNotifiesWalletOwners(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	n := newNet(t, pool)
	ctx := context.Background()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err = conn.Exec(ctx, `LISTEN realtime`); err != nil {
		t.Fatal(err)
	}
	mint, float, cash := wallet(t, pool, 0, "mint"), wallet(t, pool, n.admin.ID, "balance"), wallet(t, pool, n.player.ID, "cash")
	rollback := errors.New("rolled back")
	if err = db.WithTx(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		if _, perr := ledger.Post(ctx, tx, move(mint, cash, 1000)); perr != nil {
			return perr
		}
		return rollback
	}); !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	if _, err = post(pool, move(mint, float, 50000)); err != nil {
		t.Fatal(err)
	}
	if _, err = post(pool, move(float, cash, 20000)); err != nil {
		t.Fatal(err)
	}
	var got []string
	for {
		wait, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		note, err := conn.Conn().WaitForNotification(wait)
		cancel()
		if err != nil {
			break // none left
		}
		var e struct {
			T, E string
			D    map[string]any
		}
		if err := json.Unmarshal([]byte(note.Payload), &e); err != nil || e.E != "wallet" || e.D == nil {
			t.Fatalf("payload %s: %v", note.Payload, err)
		}
		got = append(got, e.T)
	}
	slices.Sort(got)
	admin, player := "wallet:"+strconv.FormatInt(n.admin.ID, 10), "wallet:"+strconv.FormatInt(n.player.ID, 10)
	if want := []string{player}; !slices.Equal(got, want) {
		t.Errorf("notified %v, want %v (the player once; never the float %s)", got, want, admin)
	}
}
