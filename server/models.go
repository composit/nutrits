// Package main implements a nutrition analysis Lambda function using AWS Bedrock.
package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/bedrockagentruntime"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
)

// Errors
var (
	// ErrSecretARNNotSet indicates the DB_SECRET_ARN environment variable is not configured.
	ErrSecretARNNotSet = errors.New("DB_SECRET_ARN not set")
	// ErrEmptyAgentResponse indicates the agent returned an empty response.
	ErrEmptyAgentResponse = errors.New("empty response from agent")
	// ErrInvalidToken indicates the JWT token is invalid.
	ErrInvalidToken = errors.New("invalid token")
	// ErrUnauthorized indicates the request lacks valid authentication.
	ErrUnauthorized = errors.New("unauthorized")
	// ErrMissingConfig indicates required configuration is missing.
	ErrMissingConfig = errors.New("missing required configuration")
)

// Constants
const (
	// MaxTokens is the maximum number of tokens for agent requests.
	MaxTokens = 2000
	// MealHistoryLimit is the maximum number of meals to return in history.
	MealHistoryLimit = 20
	// StatusOK represents HTTP 200 status.
	StatusOK = 200
	// StatusBadRequest represents HTTP 400 status.
	StatusBadRequest = 400
	// StatusNotFound represents HTTP 404 status.
	StatusNotFound = 404
	// StatusInternalError represents HTTP 500 status.
	StatusInternalError = 500
)

// Context keys
type contextKey string

const (
	// CorrelationIDKey is the context key for correlation ID.
	CorrelationIDKey contextKey = "correlation_id"
	// UserIDKey is the context key for user ID.
	UserIDKey contextKey = "user_id"
)

// Handler contains dependencies for the Lambda function.
type Handler struct {
	db                 *sql.DB
	bedrockClient      *bedrockruntime.Client
	bedrockAgentClient *bedrockagentruntime.Client
	secretsClient      *secretsmanager.Client
}

// MealRequest represents a request to analyze a meal's nutrition.
type MealRequest struct {
	Description string    `json:"description"`
	EatenAt     time.Time `json:"eaten_at"`
}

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
	CreatedAt time.Time      `json:"created_at"`
}

// MarshalJSON implements custom JSON marshaling for User
func (u User) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		ID        int       `json:"id"`
		Email     string    `json:"email"`
		FirstName string    `json:"first_name"`
		LastName  string    `json:"last_name"`
		CreatedAt time.Time `json:"created_at"`
	}{
		ID:        u.ID,
		Email:     u.Email,
		FirstName: u.FirstName.String,
		LastName:  u.LastName.String,
		CreatedAt: u.CreatedAt,
	})
}

// UserRequest represents a user registration/login request.
type UserRequest struct {
	Email     string `json:"email"`
	Password  string `json:"password"`
	FirstName string `json:"first_name,omitempty"`
	LastName  string `json:"last_name,omitempty"`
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
	Analysis        string          `json:"analysis"`
	CorrelationID   string          `json:"correlation_id"`
	UserID          int             `json:"user_id"`
	ID              int             `json:"id"`
	RawUSDAData     json.RawMessage `json:"raw_usda_data,omitempty"`
}

// AgentRequest represents a request to the AI agent service.
type AgentRequest struct {
	Messages         []AgentMessage `json:"messages"`
	AnthropicVersion string         `json:"anthropic_version"`
	MaxTokens        int            `json:"max_tokens"`
}

// AgentMessage represents a message in an agent conversation.
type AgentMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// AgentResponse represents a response from the AI agent service.
type AgentResponse struct {
	Content []struct {
		Text string `json:"text"`
	} `json:"content"`
}

// ChatMealRequest represents a request to chat about meal history
type ChatMealRequest struct {
	Question string `json:"question"`
}
