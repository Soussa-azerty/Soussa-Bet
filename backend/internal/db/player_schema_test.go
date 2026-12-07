//go:build integration

package db_test

import (
	"context"
	"testing"

	"soussabet/backend/internal/db/dbtest"
)

// TestNoIdentityDocumentColumns (plan Task 7.1): the player tables exist, and no table anywhere has a column for an
// ID document (the user's decision: no CIN, no ID checks).
func TestNoIdentityDocumentColumns(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()

	for _, table := range []string{"players", "verification_documents", "safer_settings", "notifications", "notification_prefs", "favourites"} {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = $1`, table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Errorf("table %s is missing", table)
		}
	}

	rows, err := pool.Query(ctx, `SELECT table_name || '.' || column_name FROM information_schema.columns
		WHERE table_schema = current_schema() AND column_name ILIKE ANY (ARRAY['%cin%', '%id_number%', '%passport%', '%national_id%'])`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var col string
		if err := rows.Scan(&col); err != nil {
			t.Fatal(err)
		}
		t.Errorf("column %s looks like an ID document", col)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}
