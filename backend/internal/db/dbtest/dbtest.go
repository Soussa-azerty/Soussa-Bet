// Package dbtest gives integration tests a real, migrated PostgreSQL (testcontainers, the version pinned in
// backend/TOOLS.md). Docker must be running.
package dbtest

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"soussabet/backend/internal/db"
)

// Image is the PostgreSQL version pinned in backend/TOOLS.md.
const Image = "postgres:18.6"

const templateDB = "soussabet_template"

var (
	shared   sync.Once
	adminURL string
	startErr error
	next     atomic.Int64
)

// New returns a pool on a fresh database cloned from the migrated template. It is dropped when the test ends.
func New(t testing.TB) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	shared.Do(func() { adminURL, startErr = startMigrated(ctx) })
	if startErr != nil {
		t.Fatalf("start PostgreSQL: %v", startErr)
	}
	name := fmt.Sprintf("test_%d_%d", os.Getpid(), next.Add(1))
	if err := exec(ctx, adminURL, "CREATE DATABASE "+name+" TEMPLATE "+templateDB); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Open(ctx, withDatabase(adminURL, name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_ = exec(context.Background(), adminURL, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	})
	return pool
}

// AsApp returns a second pool on pool's database whose connections run as the `app` role, so a test meets the
// grants the API and worker have in production (the pool from New is a superuser). It closes when the test ends.
func AsApp(t testing.TB, pool *pgxpool.Pool) *pgxpool.Pool {
	t.Helper()
	cfg := pool.Config()
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
		_, err := c.Exec(ctx, "SET ROLE app")
		return err
	}
	app, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	return app
}

// NewServer starts a dedicated, unmigrated PostgreSQL and returns its URL, for tests that change server-wide
// state such as roles. It stops when the test ends.
func NewServer(t testing.TB) string {
	t.Helper()
	ctx := context.Background()
	c, err := run(ctx)
	if err != nil {
		t.Fatalf("start PostgreSQL: %v", err)
	}
	t.Cleanup(func() { _ = testcontainers.TerminateContainer(c) })
	u, err := c.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func run(ctx context.Context) (*postgres.PostgresContainer, error) {
	return postgres.Run(ctx, Image,
		postgres.WithDatabase("postgres"), postgres.WithUsername("postgres"), postgres.WithPassword("postgres"),
		postgres.BasicWaitStrategies())
}

// startMigrated starts the shared container (reaped when the test process exits) and migrates the template.
func startMigrated(ctx context.Context) (string, error) {
	c, err := run(ctx)
	if err != nil {
		return "", err
	}
	u, err := c.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return "", err
	}
	if err := exec(ctx, u, "CREATE DATABASE "+templateDB); err != nil {
		return "", err
	}
	if err := db.Migrate(withDatabase(u, templateDB)); err != nil {
		return "", fmt.Errorf("migrate template: %w", err)
	}
	return u, nil
}

func exec(ctx context.Context, dsn, sql string) error {
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(ctx) }()
	_, err = conn.Exec(ctx, sql)
	return err
}

func withDatabase(dsn, name string) string {
	u, err := url.Parse(dsn)
	if err != nil {
		panic(err)
	}
	u.Path = "/" + name
	return u.String()
}
