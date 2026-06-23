// Package db provides database access layer for the application.
package db

import (
	"context"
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

// GetGoalTargets returns the user's optional numeric targets; nil fields when unset.
func (s *UsersStore) GetGoalTargets(ctx context.Context, userID int) (*models.GoalTargets, error) {
	var cal, pro, carb, fat sql.NullInt64
	err := s.db.QueryRowContext(ctx,
		`SELECT target_calories, target_protein_g, target_carbs_g, target_fat_g
		 FROM users WHERE id = $1`,
		userID,
	).Scan(&cal, &pro, &carb, &fat)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, sql.ErrNoRows
		}
		return nil, fmt.Errorf("failed to get goal targets: %w", err)
	}
	return &models.GoalTargets{
		Calories: nullInt64ToIntPtr(cal),
		ProteinG: nullInt64ToIntPtr(pro),
		CarbsG:   nullInt64ToIntPtr(carb),
		FatG:     nullInt64ToIntPtr(fat),
	}, nil
}

// UpdateGoalTargets writes the user's numeric targets. Nil fields are stored as NULL.
func (s *UsersStore) UpdateGoalTargets(ctx context.Context, userID int, t *models.GoalTargets) error {
	if t == nil {
		t = &models.GoalTargets{}
	}
	result, err := s.db.ExecContext(ctx,
		`UPDATE users
		 SET target_calories = $1, target_protein_g = $2, target_carbs_g = $3, target_fat_g = $4,
		     updated_at = CURRENT_TIMESTAMP
		 WHERE id = $5`,
		intPtrToNullInt64(t.Calories),
		intPtrToNullInt64(t.ProteinG),
		intPtrToNullInt64(t.CarbsG),
		intPtrToNullInt64(t.FatG),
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

func nullInt64ToIntPtr(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}

func intPtrToNullInt64(p *int) sql.NullInt64 {
	if p == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(*p), Valid: true}
}
