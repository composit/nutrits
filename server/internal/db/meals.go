// Package db provides database access layer for the application.
package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/mr_mattr/nutrits/server/models"
)

// MealsStore handles all meal-related database operations.
type MealsStore struct {
	db *sql.DB
}

// NewMealsStore creates a new MealsStore.
func NewMealsStore(db *sql.DB) *MealsStore {
	return &MealsStore{db: db}
}

// MealStatus constants for meal analysis states.
const (
	MealStatusPending   = "pending"
	MealStatusAnalyzing = "analyzing"
	MealStatusCompleted = "completed"
	MealStatusFailed    = "failed"
)

// MealAnalysisMarkerMCP is the analysis-field value for meals logged directly via MCP,
// indicating no AI analysis was performed.
const MealAnalysisMarkerMCP = "Logged via MCP"

// InsertPending creates a new meal record with status='pending' for immediate persistence.
// The meal will be updated with analysis results once AI processing completes.
func (s *MealsStore) InsertPending(userID int, correlationID, description string, eatenAt time.Time) (int, error) {
	var mealID int
	err := s.db.QueryRow(`
		INSERT INTO meals (user_id, correlation_id, description, status, eaten_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id`,
		userID,
		correlationID,
		description,
		MealStatusPending,
		eatenAt,
	).Scan(&mealID)

	if err != nil {
		return 0, fmt.Errorf("failed to insert pending meal: %w", err)
	}

	return mealID, nil
}

// InsertPendingWithImage is InsertPending plus an optional S3 key for an associated image.
// Pass an empty string to skip the image.
func (s *MealsStore) InsertPendingWithImage(ctx context.Context, userID int, correlationID, description, imageS3Key string, eatenAt time.Time) (int, error) {
	var imageVal any
	if imageS3Key != "" {
		imageVal = imageS3Key
	}
	var mealID int
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO meals (user_id, correlation_id, description, status, eaten_at, image_s3_key)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id`,
		userID, correlationID, description, MealStatusPending, eatenAt, imageVal,
	).Scan(&mealID)
	if err != nil {
		return 0, fmt.Errorf("failed to insert pending meal with image: %w", err)
	}
	return mealID, nil
}

// InsertCompleted inserts a fully-formed meal in a single statement, bypassing the
// pending/analyzing state machine. Used by the MCP log_meal tool: the nutrients are supplied
// by the caller and the description is stored verbatim — it is never sent to Bedrock.
func (s *MealsStore) InsertCompleted(ctx context.Context, userID int, correlationID, description string, eatenAt time.Time, n models.NutritionalData) (int, error) {
	var mealID int
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO meals (
			user_id, correlation_id, description, status, eaten_at,
			analysis, calories, protein_g, carbohydrates_g, fat_g, fiber_g, sugar_g,
			saturated_fat_g, sodium_mg, cholesterol_mg, vitamin_a_mcg, vitamin_c_mg,
			vitamin_d_mcg, calcium_mg, iron_mg, potassium_mg, raw_usda_data
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9, $10, $11, $12,
			$13, $14, $15, $16, $17,
			$18, $19, $20, $21, '[]'::jsonb
		)
		RETURNING id`,
		userID, correlationID, description, MealStatusCompleted, eatenAt,
		MealAnalysisMarkerMCP, n.Calories, n.Protein, n.Carbohydrates, n.Fat, n.Fiber, n.Sugar,
		n.SaturatedFat, n.Sodium, n.Cholesterol, n.VitaminA, n.VitaminC,
		n.VitaminD, n.Calcium, n.Iron, n.Potassium,
	).Scan(&mealID)
	if err != nil {
		return 0, fmt.Errorf("failed to insert completed meal: %w", err)
	}
	return mealID, nil
}

// UpdateStatus updates only the status of a meal (e.g., pending -> analyzing).
func (s *MealsStore) UpdateStatus(mealID int, status string) error {
	result, err := s.db.Exec(`
		UPDATE meals SET status = $1 WHERE id = $2`,
		status, mealID)
	if err != nil {
		return fmt.Errorf("failed to update meal status: %w", err)
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("meal not found: %d", mealID)
	}

	return nil
}

// UpdateWithAnalysis updates a pending/analyzing meal with completed analysis results.
func (s *MealsStore) UpdateWithAnalysis(mealID int, analysis string, nutrition models.NutritionalData, rawUSDAData json.RawMessage) error {
	result, err := s.db.Exec(`
		UPDATE meals SET
			status = $1,
			analysis = $2,
			calories = $3,
			protein_g = $4,
			carbohydrates_g = $5,
			fat_g = $6,
			fiber_g = $7,
			sugar_g = $8,
			saturated_fat_g = $9,
			sodium_mg = $10,
			cholesterol_mg = $11,
			vitamin_a_mcg = $12,
			vitamin_c_mg = $13,
			vitamin_d_mcg = $14,
			calcium_mg = $15,
			iron_mg = $16,
			potassium_mg = $17,
			raw_usda_data = $18,
			error_message = NULL
		WHERE id = $19`,
		MealStatusCompleted,
		analysis,
		nutrition.Calories,
		nutrition.Protein,
		nutrition.Carbohydrates,
		nutrition.Fat,
		nutrition.Fiber,
		nutrition.Sugar,
		nutrition.SaturatedFat,
		nutrition.Sodium,
		nutrition.Cholesterol,
		nutrition.VitaminA,
		nutrition.VitaminC,
		nutrition.VitaminD,
		nutrition.Calcium,
		nutrition.Iron,
		nutrition.Potassium,
		rawUSDAData,
		mealID,
	)
	if err != nil {
		return fmt.Errorf("failed to update meal with analysis: %w", err)
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("meal not found: %d", mealID)
	}

	return nil
}

// UpdateFailed marks a meal as failed with an error message.
func (s *MealsStore) UpdateFailed(mealID int, errorMessage string) error {
	result, err := s.db.Exec(`
		UPDATE meals SET status = $1, error_message = $2 WHERE id = $3`,
		MealStatusFailed, errorMessage, mealID)
	if err != nil {
		return fmt.Errorf("failed to update meal as failed: %w", err)
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("meal not found: %d", mealID)
	}

	return nil
}

// GetByID retrieves a single meal by ID (used for reanalysis).
func (s *MealsStore) GetByID(mealID, userID int) (*models.MealAnalysis, error) {
	var m models.MealAnalysis
	err := s.db.QueryRow(`
		SELECT id, user_id, correlation_id, description, COALESCE(analysis, ''), status,
			COALESCE(error_message, ''), COALESCE(calories, 0), COALESCE(protein_g, 0),
			COALESCE(carbohydrates_g, 0), COALESCE(fat_g, 0), COALESCE(fiber_g, 0),
			COALESCE(sugar_g, 0), COALESCE(saturated_fat_g, 0), COALESCE(sodium_mg, 0),
			COALESCE(cholesterol_mg, 0), COALESCE(vitamin_a_mcg, 0), COALESCE(vitamin_c_mg, 0),
			COALESCE(vitamin_d_mcg, 0), COALESCE(calcium_mg, 0), COALESCE(iron_mg, 0),
			COALESCE(potassium_mg, 0), COALESCE(raw_usda_data, '[]'::jsonb), eaten_at, created_at,
			image_s3_key
		FROM meals
		WHERE id = $1 AND user_id = $2`, mealID, userID).Scan(
		&m.ID,
		&m.UserID,
		&m.CorrelationID,
		&m.MealDescription,
		&m.Analysis,
		&m.Status,
		&m.ErrorMessage,
		&m.Nutrition.Calories,
		&m.Nutrition.Protein,
		&m.Nutrition.Carbohydrates,
		&m.Nutrition.Fat,
		&m.Nutrition.Fiber,
		&m.Nutrition.Sugar,
		&m.Nutrition.SaturatedFat,
		&m.Nutrition.Sodium,
		&m.Nutrition.Cholesterol,
		&m.Nutrition.VitaminA,
		&m.Nutrition.VitaminC,
		&m.Nutrition.VitaminD,
		&m.Nutrition.Calcium,
		&m.Nutrition.Iron,
		&m.Nutrition.Potassium,
		&m.RawUSDAData,
		&m.EatenAt,
		&m.Timestamp,
		&m.ImageS3Key,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get meal: %w", err)
	}

	return &m, nil
}

// GetUserMeals retrieves meal history for a specific user.
func (s *MealsStore) GetUserMeals(userID, limit int) ([]models.MealAnalysis, error) {
	rows, err := s.db.Query(`
		SELECT id, user_id, correlation_id, description, analysis, status, error_message,
			COALESCE(calories, 0), COALESCE(protein_g, 0), COALESCE(carbohydrates_g, 0), COALESCE(fat_g, 0),
			COALESCE(fiber_g, 0), COALESCE(sugar_g, 0), COALESCE(saturated_fat_g, 0), COALESCE(sodium_mg, 0),
			COALESCE(cholesterol_mg, 0), COALESCE(vitamin_a_mcg, 0), COALESCE(vitamin_c_mg, 0), COALESCE(vitamin_d_mcg, 0),
			COALESCE(calcium_mg, 0), COALESCE(iron_mg, 0), COALESCE(potassium_mg, 0), COALESCE(raw_usda_data, '[]'::jsonb), eaten_at, created_at,
			image_s3_key
		FROM meals
		WHERE user_id = $1
		ORDER BY eaten_at DESC
		LIMIT $2`, userID, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to query meals: %w", err)
	}
	defer rows.Close()

	var meals []models.MealAnalysis
	for rows.Next() {
		var m models.MealAnalysis
		err := rows.Scan(
			&m.ID,
			&m.UserID,
			&m.CorrelationID,
			&m.MealDescription,
			&m.Analysis,
			&m.Status,
			&m.ErrorMessage,
			&m.Nutrition.Calories,
			&m.Nutrition.Protein,
			&m.Nutrition.Carbohydrates,
			&m.Nutrition.Fat,
			&m.Nutrition.Fiber,
			&m.Nutrition.Sugar,
			&m.Nutrition.SaturatedFat,
			&m.Nutrition.Sodium,
			&m.Nutrition.Cholesterol,
			&m.Nutrition.VitaminA,
			&m.Nutrition.VitaminC,
			&m.Nutrition.VitaminD,
			&m.Nutrition.Calcium,
			&m.Nutrition.Iron,
			&m.Nutrition.Potassium,
			&m.RawUSDAData,
			&m.EatenAt,
			&m.Timestamp,
			&m.ImageS3Key,
		)
		if err != nil {
			slog.Error("Failed to scan meal row", "error", err)
			continue
		}
		meals = append(meals, m)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating meal rows: %w", err)
	}

	return meals, nil
}

// Delete removes a meal from the database if it belongs to the specified user.
func (s *MealsStore) Delete(mealID string, userID int) (bool, error) {
	result, err := s.db.Exec(`
		DELETE FROM meals
		WHERE id = $1 AND user_id = $2`,
		mealID, userID)
	if err != nil {
		return false, fmt.Errorf("failed to delete meal: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("failed to get rows affected: %w", err)
	}

	return rowsAffected > 0, nil
}
