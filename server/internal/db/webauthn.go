package db

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"
)

// ErrDuplicateCredential indicates a credential with the same credential id is
// already registered.
var ErrDuplicateCredential = errors.New("credential already registered")

// WebAuthnCredential is a stored passkey credential, in driver-neutral primitive
// types (the internal/webauthn package converts to/from go-webauthn's Credential).
type WebAuthnCredential struct {
	ID              int
	UserID          int
	CredentialID    []byte
	PublicKey       []byte
	AttestationType string
	Transports      []string
	AAGUID          []byte
	SignCount       uint32
	BackupEligible  bool
	BackupState     bool
	Name            string
	CreatedAt       time.Time
	LastUsedAt      *time.Time
}

// WebAuthnStore persists passkey credentials and the per-user handle.
type WebAuthnStore struct {
	db *sql.DB
}

// NewWebAuthnStore creates a new WebAuthnStore.
func NewWebAuthnStore(db *sql.DB) *WebAuthnStore { return &WebAuthnStore{db: db} }

// EnsureUserHandle returns the user's WebAuthn handle, generating and persisting a
// random 16-byte handle on first use.
func (s *WebAuthnStore) EnsureUserHandle(ctx context.Context, userID int) ([]byte, error) {
	var handle []byte
	err := s.db.QueryRowContext(ctx,
		`SELECT webauthn_user_handle FROM users WHERE id = $1`, userID).Scan(&handle)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read user handle: %w", err)
	}
	if len(handle) > 0 {
		return handle, nil
	}
	handle = make([]byte, 16)
	if _, err := rand.Read(handle); err != nil {
		return nil, fmt.Errorf("failed to generate user handle: %w", err)
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE users SET webauthn_user_handle = $1 WHERE id = $2 AND webauthn_user_handle IS NULL`,
		handle, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to persist user handle: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("failed to read rows affected: %w", err)
	}
	if n == 0 {
		// A concurrent call won the compare-and-set; return the winner's handle.
		if err := s.db.QueryRowContext(ctx,
			`SELECT webauthn_user_handle FROM users WHERE id = $1`, userID).Scan(&handle); err != nil {
			return nil, fmt.Errorf("failed to re-read user handle: %w", err)
		}
	}
	return handle, nil
}

// UserByHandle returns the user id and email for a WebAuthn handle.
func (s *WebAuthnStore) UserByHandle(ctx context.Context, handle []byte) (userID int, email string, err error) {
	err = s.db.QueryRowContext(ctx,
		`SELECT id, email FROM users WHERE webauthn_user_handle = $1`, handle).
		Scan(&userID, &email)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", sql.ErrNoRows
	}
	if err != nil {
		return 0, "", fmt.Errorf("failed to look up user by handle: %w", err)
	}
	return userID, email, nil
}

// CreateCredential inserts a new credential for the user.
func (s *WebAuthnStore) CreateCredential(ctx context.Context, c WebAuthnCredential) (int, error) {
	transports, err := json.Marshal(c.Transports)
	if err != nil {
		return 0, fmt.Errorf("failed to encode transports: %w", err)
	}
	var name any
	if c.Name != "" {
		name = c.Name
	}
	var id int
	err = s.db.QueryRowContext(ctx, `
		INSERT INTO webauthn_credentials
			(user_id, credential_id, public_key, attestation_type, transports,
			 aaguid, sign_count, backup_eligible, backup_state, name)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id`,
		c.UserID, c.CredentialID, c.PublicKey, c.AttestationType, transports,
		c.AAGUID, int64(c.SignCount), c.BackupEligible, c.BackupState, name).Scan(&id)
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" {
			return 0, ErrDuplicateCredential
		}
		return 0, fmt.Errorf("failed to insert credential: %w", err)
	}
	return id, nil
}

// ListByUser returns the user's credentials, newest first.
func (s *WebAuthnStore) ListByUser(ctx context.Context, userID int) ([]WebAuthnCredential, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, user_id, credential_id, public_key, attestation_type, transports,
		       aaguid, sign_count, backup_eligible, backup_state, name, created_at, last_used_at
		FROM webauthn_credentials WHERE user_id = $1 ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to query credentials: %w", err)
	}
	defer rows.Close()
	return scanCredentials(rows)
}

// ListByHandle returns the credentials belonging to the user with the given handle.
func (s *WebAuthnStore) ListByHandle(ctx context.Context, handle []byte) ([]WebAuthnCredential, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.user_id, c.credential_id, c.public_key, c.attestation_type, c.transports,
		       c.aaguid, c.sign_count, c.backup_eligible, c.backup_state, c.name, c.created_at, c.last_used_at
		FROM webauthn_credentials c
		JOIN users u ON u.id = c.user_id
		WHERE u.webauthn_user_handle = $1
		ORDER BY c.created_at DESC`, handle)
	if err != nil {
		return nil, fmt.Errorf("failed to query credentials by handle: %w", err)
	}
	defer rows.Close()
	return scanCredentials(rows)
}

// UpdateSignCount bumps the stored sign count and last_used_at for a credential.
func (s *WebAuthnStore) UpdateSignCount(ctx context.Context, credentialID []byte, signCount uint32) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE webauthn_credentials SET sign_count = $1, last_used_at = now()
		WHERE credential_id = $2`, int64(signCount), credentialID)
	if err != nil {
		return fmt.Errorf("failed to update sign count: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to read rows affected: %w", err)
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// Delete removes one of the user's credentials, returning whether a row was deleted.
func (s *WebAuthnStore) Delete(ctx context.Context, userID, id int) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM webauthn_credentials WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return false, fmt.Errorf("failed to delete credential: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("failed to read rows affected: %w", err)
	}
	return n > 0, nil
}

// Rename updates the nickname of one of the user's credentials, returning whether
// a row was updated.
func (s *WebAuthnStore) Rename(ctx context.Context, userID, id int, name string) (bool, error) {
	var nameVal any
	if name != "" {
		nameVal = name
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE webauthn_credentials SET name = $1 WHERE id = $2 AND user_id = $3`,
		nameVal, id, userID)
	if err != nil {
		return false, fmt.Errorf("failed to rename credential: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("failed to read rows affected: %w", err)
	}
	return n > 0, nil
}

func scanCredentials(rows *sql.Rows) ([]WebAuthnCredential, error) {
	var out []WebAuthnCredential
	for rows.Next() {
		var c WebAuthnCredential
		var transports []byte
		var signCount int64
		var name sql.NullString
		var lastUsed sql.NullTime
		if err := rows.Scan(&c.ID, &c.UserID, &c.CredentialID, &c.PublicKey, &c.AttestationType,
			&transports, &c.AAGUID, &signCount, &c.BackupEligible, &c.BackupState,
			&name, &c.CreatedAt, &lastUsed); err != nil {
			return nil, fmt.Errorf("failed to scan credential: %w", err)
		}
		c.SignCount = uint32(signCount)
		c.Name = name.String
		if lastUsed.Valid {
			t := lastUsed.Time
			c.LastUsedAt = &t
		}
		if len(transports) > 0 {
			if err := json.Unmarshal(transports, &c.Transports); err != nil {
				return nil, fmt.Errorf("failed to decode transports: %w", err)
			}
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed iterating credentials: %w", err)
	}
	return out, nil
}
