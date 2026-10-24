//go:build integrationTest

package oauth

import (
	"database/sql"
	"os"
	"testing"

	_ "github.com/lib/pq"
)

// newTestDB opens the integration-test database from TEST_DATABASE_URL and skips
// the test if it is unset. Migrations 0001..0009 must be applied to it beforehand.
func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	dbc, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	if err := dbc.Ping(); err != nil {
		t.Fatalf("ping test db: %v", err)
	}
	t.Cleanup(func() { _ = dbc.Close() })
	return dbc
}
