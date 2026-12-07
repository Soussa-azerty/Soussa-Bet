// Package migrations embeds the versioned SQL migrations (golang-migrate, expand/contract). Every new
// migration needs a human schema review before merge (PR label `schema-reviewed`).
package migrations

import "embed"

// sqlc compiles every package's queries against these migrations (../sqlc.yaml). Run with CGO_ENABLED=0 (the
// Makefile does) so its pure-Go parser is used, which also builds on Windows.
//go:generate go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1 generate -f ../sqlc.yaml

//go:embed *.sql
var FS embed.FS
