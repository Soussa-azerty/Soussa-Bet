package db_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestSQLLivesInSQLFiles guards the plan's database rule: application SQL is written in .sql files and compiled by
// sqlc, never as string literals passed to a query in Go. Not scanned: tests, generated code and dbtest (test
// plumbing). migrate.go's partition DDL builds identifiers, which can't be parameters, and passes them as a variable.
func TestSQLLivesInSQLFiles(t *testing.T) {
	inline := regexp.MustCompile("\\.(Exec|Query|QueryRow)\\(\\s*ctx\\s*,\\s*[`\"]")
	err := filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && d.Name() == "dbtest":
			return filepath.SkipDir
		case d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, ".sql.go"):
			return nil
		}
		src, err := os.ReadFile(path) //nolint:gosec // walking this module's own source tree
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(src), "\n") {
			if inline.MatchString(line) {
				t.Errorf("%s:%d: SQL written in Go; move it to a .sql file compiled by sqlc", path, i+1)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
