// Package db provides database access layer for the application.
package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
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

// Insert creates a new meal record in the database.
func (s *MealsStore) Insert(userID int, correlationID, description, analysis string, nutrition models.NutritionalData, rawUSDAData json.RawMessage, eatenAt time.Time) (int, error) {
	var mealID int
	err := s.db.QueryRow(`
		INSERT INTO meals (user_id, correlation_id, description, analysis, calories, protein_g, carbohydrates_g, fat_g,
			fiber_g, sugar_g, saturated_fat_g, sodium_mg, cholesterol_mg, vitamin_a_mcg,
			vitamin_c_mg, vitamin_d_mcg, calcium_mg, iron_mg, potassium_mg, raw_usda_data, eaten_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21)
		RETURNING id`,
		userID,
		correlationID,
		description,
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
		eatenAt,
	).Scan(&mealID)

	if err != nil {
		return 0, fmt.Errorf("failed to insert meal: %w", err)
	}

	return mealID, nil
}

// GetUserMeals retrieves meal history for a specific user.
func (s *MealsStore) GetUserMeals(userID, limit int) ([]models.MealAnalysis, error) {
	rows, err := s.db.Query(`
		SELECT id, user_id, correlation_id, description, analysis, calories, protein_g, carbohydrates_g, fat_g,
			fiber_g, sugar_g, saturated_fat_g, sodium_mg, cholesterol_mg, vitamin_a_mcg,
			vitamin_c_mg, vitamin_d_mcg, calcium_mg, iron_mg, potassium_mg, raw_usda_data, eaten_at, created_at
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
		)
		if err != nil {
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
