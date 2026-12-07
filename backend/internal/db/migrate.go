package db

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5" // registers the pgx5:// driver
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5"

	"soussabet/backend/migrations"
)

// NewMigrator returns a golang-migrate runner over the embedded migrations. Close it when done.
func NewMigrator(databaseURL string) (*migrate.Migrate, error) {
	src, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return nil, fmt.Errorf("read migrations: %w", err)
	}
	u, err := url.Parse(databaseURL)
	if err != nil {
		return nil, errors.New("parse database URL")
	}
	u.Scheme = "pgx5"
	return migrate.NewWithSourceInstance("iofs", src, u.String())
}

// Migrate applies every pending migration, then gives ledger_entries its monthly partitions from last month to
// 12 months ahead. The app role can't run DDL, so each deploy's `soussabet migrate` moves the horizon on.
func Migrate(databaseURL string) error {
	m, err := NewMigrator(databaseURL)
	if err != nil {
		return err
	}
	defer func() { _, _ = m.Close() }()
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("migrate up: %w", err)
	}
	return ledgerPartitions(context.Background(), databaseURL, time.Now())
}

func ledgerPartitions(ctx context.Context, databaseURL string, now time.Time) error {
	conn, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("ledger partitions: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	now = now.UTC()
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	for i := -1; i <= 12; i++ {
		from := first.AddDate(0, i, 0)
		// Names and bounds can't be parameters; both come from the date computed here, never from input.
		sql := fmt.Sprintf(`CREATE TABLE IF NOT EXISTS ledger_entries_%04d_%02d PARTITION OF ledger_entries
			FOR VALUES FROM ('%s') TO ('%s')`, from.Year(), int(from.Month()),
			from.Format(time.RFC3339), from.AddDate(0, 1, 0).Format(time.RFC3339))
		if _, err := conn.Exec(ctx, sql); err != nil {
			return fmt.Errorf("ledger partition %s: %w", from.Format("2006-01"), err)
		}
	}
	return nil
}
