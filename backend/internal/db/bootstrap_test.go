//go:build integration

package db_test

import (
	"context"
	"errors"
	"io"
	"net/url"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/testcontainers/testcontainers-go"
	tcexec "github.com/testcontainers/testcontainers-go/exec"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
)

// TestBootstrapOnManagedServer runs deploy/db/bootstrap.sql the way it runs on OVHcloud (plan Task 2.4): with psql,
// as an admin that can create roles and databases but isn't a superuser (OVH's avnadmin), twice; then the real
// migrations as the migrate login. The superuser of dev and dbtest would hide every privilege error.
func TestBootstrapOnManagedServer(t *testing.T) {
	ctx := context.Background()
	c, err := postgres.Run(ctx, dbtest.Image,
		postgres.WithDatabase("postgres"), postgres.WithUsername("postgres"), postgres.WithPassword("postgres"),
		postgres.BasicWaitStrategies())
	if err != nil {
		t.Fatalf("start PostgreSQL: %v", err)
	}
	t.Cleanup(func() { _ = testcontainers.TerminateContainer(c) })
	super, err := c.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	mustExecOn(t, super, "CREATE ROLE avnadmin LOGIN CREATEROLE CREATEDB REPLICATION PASSWORD 'admin-pw'")
	mustExecOn(t, super, "CREATE ROLE stranger LOGIN PASSWORD 'stranger-pw'")

	if err := c.CopyFileToContainer(ctx, "../../../deploy/db/bootstrap.sql", "/bootstrap.sql", 0o644); err != nil {
		t.Fatalf("copy bootstrap.sql: %v", err)
	}
	for run := 1; run <= 2; run++ {
		code, out, err := c.Exec(ctx, []string{"psql", "-h", "localhost", "-U", "avnadmin", "-d", "postgres",
			"-v", "api_password=api-pw", "-v", "migrate_password=migrate-pw", "-f", "/bootstrap.sql"},
			tcexec.Multiplexed(), tcexec.WithEnv([]string{"PGPASSWORD=admin-pw"}))
		if err != nil {
			t.Fatalf("bootstrap run %d: %v", run, err)
		}
		if code != 0 {
			text, _ := io.ReadAll(out)
			t.Fatalf("bootstrap run %d: psql exit %d:\n%s", run, code, text)
		}
	}

	migrate := login(t, super, "soussabet_migrate", "migrate-pw")
	if err := db.Migrate(migrate); err != nil {
		t.Fatalf("migrate as soussabet_migrate: %v", err)
	}
	if err := execOn(migrate, "CREATE TABLE made_by_a_migration (n int)"); err != nil {
		t.Fatalf("the migrate login must create tables: %v", err)
	}
	if err := execOn(login(t, super, "soussabet_api", "api-pw"), "CREATE TABLE sneaky (n int)"); !isCode(err, "42501") {
		t.Fatalf("CREATE TABLE as soussabet_api: err = %v, want 42501 insufficient_privilege", err)
	}
	if err := execOn(login(t, super, "stranger", "stranger-pw"), "SELECT 1"); !isCode(err, "42501") {
		t.Fatalf("connect as an unrelated login: err = %v, want 42501 (no CONNECT on the database)", err)
	}
}

// login is the superuser URL with another user and the soussabet database.
func login(t *testing.T, super, user, password string) string {
	t.Helper()
	u, err := url.Parse(super)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword(user, password)
	u.Path = "/soussabet"
	return u.String()
}

func execOn(dsn, sql string) error {
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(ctx) }()
	_, err = conn.Exec(ctx, sql)
	return err
}

func mustExecOn(t *testing.T, dsn, sql string) {
	t.Helper()
	if err := execOn(dsn, sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func isCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}
