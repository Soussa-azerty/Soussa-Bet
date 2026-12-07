//go:build integration

package accounts_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
)

func create(t *testing.T, pool *pgxpool.Pool, in accounts.CreateInput) (accounts.Account, error) {
	t.Helper()
	var a accounts.Account
	err := db.WithTx(context.Background(), pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		var err error
		a, err = accounts.Create(context.Background(), tx, in)
		return err
	})
	return a, err
}

func mustCreate(t *testing.T, pool *pgxpool.Pool, parent accounts.Account, role accounts.Role, name string) accounts.Account {
	t.Helper()
	a, err := create(t, pool, accounts.CreateInput{ParentID: parent.ID, Role: role, DisplayName: name, CreatedBy: parent.ID})
	if err != nil {
		t.Fatalf("create %s %q: %v", role, name, err)
	}
	return a
}

// tree: owner → SA-01 → admin 0001 → player, and SA-02 beside SA-01.
type tree struct{ owner, sa1, sa2, admin, player accounts.Account }

func newTree(t *testing.T, pool *pgxpool.Pool) tree {
	t.Helper()
	owner, err := create(t, pool, accounts.CreateInput{Role: accounts.Owner, DisplayName: "Owner"})
	if err != nil {
		t.Fatalf("create owner: %v", err)
	}
	var tr tree
	tr.owner = owner
	tr.sa1 = mustCreate(t, pool, owner, accounts.SuperAdmin, "Tunis North")
	tr.sa2 = mustCreate(t, pool, owner, accounts.SuperAdmin, "Sfax")
	tr.admin = mustCreate(t, pool, tr.sa1, accounts.Admin, "Ariana Soghra")
	tr.player = mustCreate(t, pool, tr.admin, accounts.Player, "Yassine Mansouri")
	return tr
}

func TestRoleHierarchy(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	tr := newTree(t, pool) // owner→super_admin, super_admin→admin, admin→player succeed inside
	for _, c := range []struct {
		name   string
		parent accounts.Account
		role   accounts.Role
	}{
		{"owner→admin", tr.owner, accounts.Admin},
		{"owner→player", tr.owner, accounts.Player},
		{"super_admin→super_admin", tr.sa1, accounts.SuperAdmin},
		{"admin→admin", tr.admin, accounts.Admin},
		{"admin→super_admin", tr.admin, accounts.SuperAdmin},
		{"player→player", tr.player, accounts.Player},
		{"player→admin", tr.player, accounts.Admin},
		{"anything→owner", tr.owner, accounts.Owner},
	} {
		_, err := create(t, pool, accounts.CreateInput{ParentID: c.parent.ID, Role: c.role, DisplayName: "x", CreatedBy: c.parent.ID})
		if !errors.Is(err, accounts.ErrWrongParentRole) {
			t.Errorf("%s: err = %v, want ErrWrongParentRole", c.name, err)
		}
	}
}

func TestParentInactive(t *testing.T) {
	super := dbtest.New(t)
	pool := dbtest.AsApp(t, super)
	tr := newTree(t, pool)
	if _, err := super.Exec(context.Background(), `UPDATE accounts SET status = 'paused' WHERE id = $1`, tr.admin.ID); err != nil {
		t.Fatal(err)
	}
	_, err := create(t, pool, accounts.CreateInput{ParentID: tr.admin.ID, Role: accounts.Player, DisplayName: "x", CreatedBy: tr.admin.ID})
	if !errors.Is(err, accounts.ErrParentInactive) {
		t.Fatalf("player under a paused admin: err = %v, want ErrParentInactive", err)
	}
}

func TestAncestorsSet(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	tr := newTree(t, pool)
	if want := []int64{tr.owner.ID, tr.sa1.ID, tr.admin.ID}; !slices.Equal(tr.player.Ancestors, want) {
		t.Fatalf("player ancestors = %v, want %v", tr.player.Ancestors, want)
	}
	if tr.player.ParentID == nil || *tr.player.ParentID != tr.admin.ID {
		t.Fatalf("player parent = %v, want %d", tr.player.ParentID, tr.admin.ID)
	}
	got, err := accounts.Get(context.Background(), pool, tr.player.ID)
	if err != nil || !slices.Equal(got.Ancestors, tr.player.Ancestors) || got.PublicID != tr.player.PublicID {
		t.Fatalf("Get = %+v, %v; want %+v", got, err, tr.player)
	}
	if _, err := accounts.Get(context.Background(), pool, 999999); !errors.Is(err, accounts.ErrNotFound) {
		t.Fatalf("Get unknown: err = %v, want ErrNotFound", err)
	}
}

func TestPublicIDs(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	tr := newTree(t, pool)
	for _, c := range []struct{ got, want string }{
		{tr.owner.PublicID, "OWNER"}, {tr.sa1.PublicID, "SA-01"}, {tr.sa2.PublicID, "SA-02"},
		{tr.admin.PublicID, "0001"}, {tr.player.PublicID, "P-100001"},
	} {
		if c.got != c.want {
			t.Errorf("public ID = %q, want %q", c.got, c.want)
		}
	}
	shop, err := create(t, pool, accounts.CreateInput{ParentID: tr.sa1.ID, Role: accounts.Admin, DisplayName: "Ariana Ville", CreatedBy: tr.sa1.ID, PublicID: "0142"})
	if err != nil || shop.PublicID != "0142" {
		t.Fatalf("explicit public ID: %q, %v", shop.PublicID, err)
	}
}

func TestInSubtree(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	tr := newTree(t, pool)
	for _, c := range []struct {
		name          string
		actor, target accounts.Account
		want          bool
	}{
		{"SA-01 sees its admin's player", tr.sa1, tr.player, true},
		{"SA-02 doesn't", tr.sa2, tr.player, false},
		{"owner sees everyone", tr.owner, tr.player, true},
		{"self", tr.admin, tr.admin, true},
		{"player can't see its admin", tr.player, tr.admin, false},
		{"SA-01 can't see SA-02", tr.sa1, tr.sa2, false},
	} {
		got, err := accounts.InSubtree(context.Background(), pool, c.actor.ID, c.target.ID)
		if err != nil || got != c.want {
			t.Errorf("%s: InSubtree = %v, %v; want %v", c.name, got, err, c.want)
		}
	}
}

func TestWalletsCreatedPerRole(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	tr := newTree(t, pool)
	for _, c := range []struct {
		a    accounts.Account
		want []string // kind:floor, "-" = no floor
	}{
		{tr.owner, []string{"reserve:0"}},
		{tr.sa1, []string{"balance:0"}},
		{tr.admin, []string{"balance:0"}},
		{tr.player, []string{"bonus:0", "cash:0", "debt:-", "hold:0"}},
	} {
		rows, err := pool.Query(context.Background(), `SELECT kind || ':' || coalesce(floor::text, '-') FROM wallets
			WHERE account_id = $1 AND balance = 0 ORDER BY kind`, c.a.ID)
		if err != nil {
			t.Fatal(err)
		}
		got, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s wallets = %v, %v; want %v", c.a.Role, got, err, c.want)
		}
	}
}

// TestPlayersRowCreated (plan Task 7.2): every player has a players row from the start (the defaults), however it
// was made; staff have none.
func TestPlayersRowCreated(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	newTree(t, pool)
	var players, staff int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FILTER (WHERE a.role = 'player' AND p.language = 'fr'
		AND p.welcome_offer = 'none' AND p.terms_accepted_at IS NULL), count(*) FILTER (WHERE a.role <> 'player')
		FROM players p JOIN accounts a ON a.id = p.account_id`).Scan(&players, &staff); err != nil {
		t.Fatal(err)
	}
	if players != 1 || staff != 0 {
		t.Errorf("players rows: %d players, %d staff; want 1 and 0", players, staff)
	}
}
