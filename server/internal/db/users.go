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
		SELECT id, email, password_hash, first_name, last_name, goals, created_at
		FROM users WHERE email = $1`,
		email,
	).Scan(&user.ID, &user.Email, &passwordHash, &user.FirstName, &user.LastName, &user.Goals, &user.CreatedAt)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, "", sql.ErrNoRows
		}
		return nil, "", fmt.Errorf("failed to query user: %w", err)
	}

	return &user, passwordHash, nil
}

// Create inserts a new user into the database.
func (s *UsersStore) Create(email, passwordHash, firstName, lastName string) (*models.User, error) {
	var user models.User

	err := s.db.QueryRow(`
		INSERT INTO users (email, password_hash, first_name, last_name)
		VALUES ($1, $2, $3, $4)
		RETURNING id, email, first_name, last_name, created_at`,
		email, passwordHash, toNullString(firstName), toNullString(lastName),
	).Scan(&user.ID, &user.Email, &user.FirstName, &user.LastName, &user.CreatedAt)

	if err != nil {
		return nil, fmt.Errorf("failed to create user: %w", err)
	}

	return &user, nil
}

// toNullString converts a string to sql.NullString
func toNullString(s string) sql.NullString {
	if s == "" {
		return sql.NullString{String: "", Valid: false}
	}
	return sql.NullString{String: s, Valid: true}
}

// GetGoals retrieves the goals for a user by ID.
func (s *UsersStore) GetGoals(userID int) (string, error) {
	var goals sql.NullString

	err := s.db.QueryRow(`SELECT goals FROM users WHERE id = $1`, userID).Scan(&goals)
	if err != nil {
		if err == sql.ErrNoRows {
			return "", sql.ErrNoRows
		}
		return "", fmt.Errorf("failed to get user goals: %w", err)
	}

	return goals.String, nil
}

// UpdateGoals updates the goals for a user.
func (s *UsersStore) UpdateGoals(userID int, goals string) error {
	result, err := s.db.Exec(`UPDATE users SET goals = $1, updated_at = CURRENT_TIMESTAMP WHERE id = $2`,
		toNullString(goals), userID)
	if err != nil {
		return fmt.Errorf("failed to update goals: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check affected rows: %w", err)
	}

	if rows == 0 {
		return sql.ErrNoRows
	}

	return nil
}
