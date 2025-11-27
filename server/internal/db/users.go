// Package db provides database access layer for the application.
package db

import (
	"database/sql"
	"fmt"

	"github.com/mr_mattr/nutrits/server/models"
)

// UsersStore handles all user-related database operations.
type UsersStore struct {
	db *sql.DB
}

// NewUsersStore creates a new UsersStore.
func NewUsersStore(db *sql.DB) *UsersStore {
	return &UsersStore{db: db}
}

// GetByEmail retrieves a user by email address.
func (s *UsersStore) GetByEmail(email string) (*models.User, string, error) {
	var user models.User
	var passwordHash string

	err := s.db.QueryRow(`
		SELECT id, email, password_hash, first_name, last_name, created_at
		FROM users WHERE email = $1`,
		email,
	).Scan(&user.ID, &user.Email, &passwordHash, &user.FirstName, &user.LastName, &user.CreatedAt)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, "", sql.ErrNoRows
		}
		return nil, "", fmt.Errorf("failed to query user: %w", err)
	}

	return &user, passwordHash, nil
}
