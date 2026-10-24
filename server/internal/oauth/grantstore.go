package oauth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrGrantNotFound is returned when a token hash does not resolve to a live grant.
var ErrGrantNotFound = errors.New("oauth grant not found")

// GrantInput is the data needed to persist a newly-issued grant.
type GrantInput struct {
	UserID           int
	ClientID         string
	Scope            string
	AccessTokenHash  string
	RefreshTokenHash string
	AccessExpiresAt  time.Time
	RefreshExpiresAt time.Time
}

// Grant is a stored grant row (subset used by callers).
type Grant struct {
	ID       int
	UserID   int
	ClientID string
	Scope    string
}

// GrantStore persists issued access/refresh tokens in Postgres.
type GrantStore struct{ db *sql.DB }

// NewGrantStore creates a GrantStore.
func NewGrantStore(db *sql.DB) *GrantStore { return &GrantStore{db: db} }

// Create inserts a grant.
func (s *GrantStore) Create(ctx context.Context, in GrantInput) error {
	var refreshHash, refreshExp any
	if in.RefreshTokenHash != "" {
		refreshHash = in.RefreshTokenHash
		refreshExp = in.RefreshExpiresAt
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO oauth_grants
			(user_id, client_id, access_token_hash, refresh_token_hash,
			 scope, access_expires_at, refresh_expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		in.UserID, in.ClientID, in.AccessTokenHash, refreshHash,
		in.Scope, in.AccessExpiresAt, refreshExp)
	if err != nil {
		return fmt.Errorf("insert oauth grant: %w", err)
	}
	return nil
}

// ResolveAccess returns the user id for a valid, unexpired, unrevoked access token
// hash and bumps last_used_at. Returns ErrGrantNotFound otherwise.
func (s *GrantStore) ResolveAccess(ctx context.Context, accessHash string) (int, error) {
	var userID int
	err := s.db.QueryRowContext(ctx, `
		UPDATE oauth_grants SET last_used_at = now()
		WHERE access_token_hash = $1 AND revoked_at IS NULL AND access_expires_at > now()
		RETURNING user_id`, accessHash).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrGrantNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("resolve access token: %w", err)
	}
	return userID, nil
}

// TakeRefresh atomically consumes (revokes) a valid refresh token and returns its
// grant, so the caller can mint a rotated grant. Returns ErrGrantNotFound if the
// refresh token is unknown, expired, revoked, or already used.
func (s *GrantStore) TakeRefresh(ctx context.Context, refreshHash string) (Grant, error) {
	var g Grant
	err := s.db.QueryRowContext(ctx, `
		UPDATE oauth_grants SET revoked_at = now()
		WHERE refresh_token_hash = $1 AND revoked_at IS NULL AND refresh_expires_at > now()
		RETURNING id, user_id, client_id, scope`, refreshHash).
		Scan(&g.ID, &g.UserID, &g.ClientID, &g.Scope)
	if errors.Is(err, sql.ErrNoRows) {
		return Grant{}, ErrGrantNotFound
	}
	if err != nil {
		return Grant{}, fmt.Errorf("take refresh token: %w", err)
	}
	return g, nil
}
