// Package db provides database access layer for the application.
package db

import (
	"context"
	"database/sql"
	"encoding/json"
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

// GetByID retrieves a user by primary key.
func (s *UsersStore) GetByID(ctx context.Context, id int) (*models.User, string, error) {
	var user models.User
	var passwordHash string
	err := s.db.QueryRowContext(ctx, `
		SELECT id, email, password_hash, first_name, last_name, goals, created_at
		FROM users WHERE id = $1`, id).
		Scan(&user.ID, &user.Email, &passwordHash, &user.FirstName, &user.LastName, &user.Goals, &user.CreatedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, "", sql.ErrNoRows
		}
		return nil, "", fmt.Errorf("failed to query user by id: %w", err)
	}
	return &user, passwordHash, nil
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

// GetGoalTargets returns the user's nutrient-keyed daily targets. An empty (but
// non-nil) map means no targets are set.
func (s *UsersStore) GetGoalTargets(ctx context.Context, userID int) (models.GoalTargets, error) {
	var raw []byte
	err := s.db.QueryRowContext(ctx,
		`SELECT target_nutrients FROM users WHERE id = $1`,
		userID,
	).Scan(&raw)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, sql.ErrNoRows
		}
		return nil, fmt.Errorf("failed to get goal targets: %w", err)
	}
	targets := models.GoalTargets{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &targets); err != nil {
			return nil, fmt.Errorf("failed to decode goal targets: %w", err)
		}
	}
	return targets, nil
}

// UpdateGoalTargets writes the user's nutrient-keyed targets as JSONB. A nil or
// empty map clears all targets.
func (s *UsersStore) UpdateGoalTargets(ctx context.Context, userID int, t models.GoalTargets) error {
	if t == nil {
		t = models.GoalTargets{}
	}
	encoded, err := json.Marshal(t)
	if err != nil {
		return fmt.Errorf("failed to encode goal targets: %w", err)
	}
	result, err := s.db.ExecContext(ctx,
		`UPDATE users
		 SET target_nutrients = $1, updated_at = CURRENT_TIMESTAMP
		 WHERE id = $2`,
		encoded,
		userID,
	)
	if err != nil {
		return fmt.Errorf("failed to update goal targets: %w", err)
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
