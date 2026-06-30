// Package models contains data structures for the nutrition analysis application.
package models

import (
	"database/sql"
	"encoding/json"
	"time"
)

// NutritionalData contains nutritional information for a meal.
type NutritionalData struct {
	Calories      float64 `json:"calories"`
	Protein       float64 `json:"protein_g"`
	Carbohydrates float64 `json:"carbohydrates_g"`
	Fat           float64 `json:"fat_g"`
	Fiber         float64 `json:"fiber_g"`
	Sugar         float64 `json:"sugar_g"`
	SaturatedFat  float64 `json:"saturated_fat_g"`
	Sodium        float64 `json:"sodium_mg"`
	Cholesterol   float64 `json:"cholesterol_mg"`
	VitaminA      float64 `json:"vitamin_a_mcg"`
	VitaminC      float64 `json:"vitamin_c_mg"`
	VitaminD      float64 `json:"vitamin_d_mcg"`
	Calcium       float64 `json:"calcium_mg"`
	Iron          float64 `json:"iron_mg"`
	Potassium     float64 `json:"potassium_mg"`
}

// User represents a user account.
type User struct {
	ID        int            `json:"id"`
	Email     string         `json:"email"`
	FirstName sql.NullString `json:"-"`
	LastName  sql.NullString `json:"-"`
	Goals     sql.NullString `json:"-"`
	CreatedAt time.Time      `json:"created_at"`
}

// MarshalJSON implements custom JSON marshaling for User
func (u User) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		ID        int       `json:"id"`
		Email     string    `json:"email"`
		FirstName string    `json:"first_name"`
		LastName  string    `json:"last_name"`
		Goals     string    `json:"goals"`
		CreatedAt time.Time `json:"created_at"`
	}{
		ID:        u.ID,
		Email:     u.Email,
		FirstName: u.FirstName.String,
		LastName:  u.LastName.String,
		Goals:     u.Goals.String,
		CreatedAt: u.CreatedAt,
	})
}

// MealRequest represents a request to analyze a meal's nutrition.
type MealRequest struct {
	Description string    `json:"description"`
	EatenAt     time.Time `json:"eaten_at"`
	ImageS3Key  string    `json:"image_s3_key,omitempty"`
}

// UserRequest represents a user registration/login request.
type UserRequest struct {
	Email      string `json:"email"`
	Password   string `json:"password"`
	FirstName  string `json:"first_name,omitempty"`
	LastName   string `json:"last_name,omitempty"`
	InviteCode string `json:"invite_code,omitempty"`
}

// AuthResponse represents a successful authentication response.
type AuthResponse struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}

// MealAnalysis represents a complete meal analysis with nutrition data.
type MealAnalysis struct {
	Nutrition       NutritionalData `json:"nutrition"`
	EatenAt         time.Time       `json:"eaten_at"`
	Timestamp       time.Time       `json:"timestamp"`
	MealDescription string          `json:"meal_description"`
	Analysis        sql.NullString  `json:"-"` // Use custom marshaling
	CorrelationID   string          `json:"correlation_id"`
	Status          string          `json:"status"` // pending, analyzing, completed, failed
	ErrorMessage    sql.NullString  `json:"-"`      // Use custom marshaling
	ImageS3Key      sql.NullString  `json:"-"`      // Use custom marshaling
	UserID          int             `json:"user_id"`
	ID              int             `json:"id"`
	RawUSDAData     json.RawMessage `json:"raw_usda_data,omitempty"`
}

// MarshalJSON implements custom JSON marshaling for MealAnalysis
func (m MealAnalysis) MarshalJSON() ([]byte, error) {
	type Alias MealAnalysis
	return json.Marshal(struct {
		Alias
		Analysis     string `json:"analysis"`
		ErrorMessage string `json:"error_message,omitempty"`
		ImageS3Key   string `json:"image_s3_key,omitempty"`
	}{
		Alias:        Alias(m),
		Analysis:     m.Analysis.String,
		ErrorMessage: m.ErrorMessage.String,
		ImageS3Key:   m.ImageS3Key.String,
	})
}

// ChatMealRequest represents a request to chat about meal history
type ChatMealRequest struct {
	Question string `json:"question"`
	Timezone string `json:"timezone,omitempty"` // IANA timezone (e.g., "America/Denver")
}

// GoalTargets maps a nutrient key (matching NutritionalData JSON field names,
// see internal/nutrients) to an integer daily target. Absent keys are untracked.
type GoalTargets map[string]int

// GoalsRequest represents a request to update user goals. A nil Targets means
// "leave targets unchanged"; an empty (non-nil) map clears all targets.
type GoalsRequest struct {
	Goals   string      `json:"goals"`
	Targets GoalTargets `json:"targets,omitempty"`
}

// GoalsResponse represents the response for goals endpoints.
type GoalsResponse struct {
	Goals   string      `json:"goals"`
	Targets GoalTargets `json:"targets,omitempty"`
}
