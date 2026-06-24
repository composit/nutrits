package db

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

// ErrInvalidToken is returned when an API token does not resolve to an active user.
var ErrInvalidToken = errors.New("invalid api token")

const tokenPrefix = "nutrits_pat_"

// TokenStore handles API token persistence.
type TokenStore struct {
	db *sql.DB
}

// NewTokenStore creates a new TokenStore.
func NewTokenStore(db *sql.DB) *TokenStore { return &TokenStore{db: db} }

// TokenInfo is non-secret metadata about an API token.
type TokenInfo struct {
	ID         int        `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
}

// hashToken returns the hex-encoded SHA-256 of a plaintext token. Tokens are high-entropy
// random secrets, so a fast hash with a unique-index lookup is appropriate (and necessary —
// the value is looked up by hash).
func hashToken(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(sum[:])
}

// CreateToken generates a new API token for the user, stores its hash, and returns the
// plaintext exactly once along with the new token's id. The plaintext is not recoverable
// afterward.
func (s *TokenStore) CreateToken(ctx context.Context, userID int, name string) (string, int, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", 0, fmt.Errorf("failed to generate token: %w", err)
	}
	plaintext := tokenPrefix + base64.RawURLEncoding.EncodeToString(raw)

	var nameVal any
	if name != "" {
		nameVal = name
	}
	var id int
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO api_tokens (user_id, token_hash, name)
		VALUES ($1, $2, $3)
		RETURNING id`,
		userID, hashToken(plaintext), nameVal).Scan(&id)
	if err != nil {
		return "", 0, fmt.Errorf("failed to insert api token: %w", err)
	}
	return plaintext, id, nil
}

// ResolveToken returns the user ID for a valid, non-revoked token and bumps last_used_at.
func (s *TokenStore) ResolveToken(ctx context.Context, plaintext string) (int, error) {
	var userID int
	err := s.db.QueryRowContext(ctx, `
		UPDATE api_tokens SET last_used_at = now()
		WHERE token_hash = $1 AND revoked_at IS NULL
		RETURNING user_id`,
		hashToken(plaintext)).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrInvalidToken
	}
	if err != nil {
		return 0, fmt.Errorf("failed to resolve api token: %w", err)
	}
	return userID, nil
}

// ListTokens returns non-secret metadata for the user's tokens, newest first.
func (s *TokenStore) ListTokens(ctx context.Context, userID int) ([]TokenInfo, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, COALESCE(name, ''), created_at, last_used_at, revoked_at
		FROM api_tokens
		WHERE user_id = $1
		ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to list api tokens: %w", err)
	}
	defer rows.Close()

	out := []TokenInfo{}
	for rows.Next() {
		var t TokenInfo
		if err := rows.Scan(&t.ID, &t.Name, &t.CreatedAt, &t.LastUsedAt, &t.RevokedAt); err != nil {
			return nil, fmt.Errorf("failed to scan api token: %w", err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating api tokens: %w", err)
	}
	return out, nil
}

// RevokeToken marks one of the user's tokens revoked. Returns false if no matching active
// token exists.
func (s *TokenStore) RevokeToken(ctx context.Context, userID, id int) (bool, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE api_tokens SET revoked_at = now()
		WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL`, id, userID)
	if err != nil {
		return false, fmt.Errorf("failed to revoke api token: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}
