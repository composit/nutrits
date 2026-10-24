package oauth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/lib/pq"
)

// ErrClientNotFound is returned when a client_id does not exist.
var ErrClientNotFound = errors.New("oauth client not found")

// ClientStore persists dynamically-registered OAuth clients in Postgres.
type ClientStore struct{ db *sql.DB }

// NewClientStore creates a ClientStore.
func NewClientStore(db *sql.DB) *ClientStore { return &ClientStore{db: db} }

// Create inserts a client.
func (s *ClientStore) Create(ctx context.Context, c Client) error {
	var secret any
	if c.SecretHash != "" {
		secret = c.SecretHash
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO oauth_clients
			(client_id, client_secret_hash, client_name, redirect_uris, grant_types, token_endpoint_auth_method)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		c.ID, secret, c.Name, pq.Array(c.RedirectURIs), pq.Array(c.GrantTypes), c.TokenEndpointAuthMethod)
	if err != nil {
		return fmt.Errorf("insert oauth client: %w", err)
	}
	return nil
}

// Get loads a client by id, returning ErrClientNotFound if absent.
func (s *ClientStore) Get(ctx context.Context, id string) (Client, error) {
	var c Client
	var secret sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT client_id, client_secret_hash, client_name, redirect_uris,
		       grant_types, token_endpoint_auth_method, created_at
		FROM oauth_clients WHERE client_id = $1`, id).
		Scan(&c.ID, &secret, &c.Name, pq.Array(&c.RedirectURIs),
			pq.Array(&c.GrantTypes), &c.TokenEndpointAuthMethod, &c.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Client{}, ErrClientNotFound
	}
	if err != nil {
		return Client{}, fmt.Errorf("get oauth client: %w", err)
	}
	c.SecretHash = secret.String
	return c, nil
}
