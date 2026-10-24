//go:build integrationTest

package oauth

import (
	"database/sql"
	"testing"

	"github.com/lib/pq"
)

func seedUser(t *testing.T, dbc *sql.DB) int {
	t.Helper()
	var id int
	err := dbc.QueryRow(`
		INSERT INTO users (email, password_hash, first_name, last_name)
		VALUES ($1, $2, 'T', 'U') RETURNING id`,
		"oauth-test-"+randSuffix(t)+"@example.com", "x").Scan(&id)
	if err != nil {
		t.Fatalf("seed user: %v", err)
	}
	return id
}

func seedClient(t *testing.T, dbc *sql.DB, id string) {
	t.Helper()
	_, err := dbc.Exec(`
		INSERT INTO oauth_clients (client_id, redirect_uris, grant_types, token_endpoint_auth_method)
		VALUES ($1, $2, $3, 'none')`,
		id, pq.Array([]string{"https://example.com/cb"}),
		pq.Array([]string{"authorization_code", "refresh_token"}))
	if err != nil {
		t.Fatalf("seed client: %v", err)
	}
}

func randSuffix(t *testing.T) string {
	t.Helper()
	s, err := newSecret("")
	if err != nil {
		t.Fatalf("randSuffix: %v", err)
	}
	return s[:12]
}
