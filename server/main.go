// Package main implements a nutrition analysis Lambda function using AWS Bedrock.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"

	_ "github.com/lib/pq"
)

var (
	// ErrSecretARNNotSet indicates the DB_SECRET_ARN environment variable is not configured.
	ErrSecretARNNotSet = errors.New("DB_SECRET_ARN not set")
	// ErrEmptyClaudeResponse indicates Claude returned an empty response.
	ErrEmptyClaudeResponse = errors.New("empty response from Claude")
)

const (
	// MaxTokens is the maximum number of tokens for Claude requests.
	MaxTokens = 2000
	// MealHistoryLimit is the maximum number of meals to return in history.
	MealHistoryLimit = 20
	// StatusOK represents HTTP 200 status.
	StatusOK = http.StatusOK
	// StatusBadRequest represents HTTP 400 status.
	StatusBadRequest = http.StatusBadRequest
	// StatusNotFound represents HTTP 404 status.
	StatusNotFound = http.StatusNotFound
	// StatusInternalError represents HTTP 500 status.
	StatusInternalError = http.StatusInternalServerError
)

// Context keys
type contextKey string

const (
	// CorrelationIDKey is the context key for correlation ID.
	CorrelationIDKey contextKey = "correlation_id"
)

// Handler contains dependencies for the Lambda function.
type Handler struct {
	db            *sql.DB
	bedrockClient *bedrockruntime.Client
	secretsClient *secretsmanager.Client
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

// MealAnalysis represents a complete meal analysis with nutrition data.
type MealAnalysis struct {
	Nutrition       NutritionalData `json:"nutrition"`
	EatenAt         time.Time       `json:"eaten_at"`
	Timestamp       time.Time       `json:"timestamp"`
	MealDescription string          `json:"meal_description"`
	Analysis        string          `json:"analysis"`
	CorrelationID   string          `json:"correlation_id"`
	ID              int             `json:"id"`
}

// ClaudeRequest represents a request to Claude AI service.
type ClaudeRequest struct {
	Messages         []ClaudeMessage `json:"messages"`
	AnthropicVersion string          `json:"anthropic_version"`
	MaxTokens        int             `json:"max_tokens"`
}

// ClaudeMessage represents a message in a Claude conversation.
type ClaudeMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ClaudeResponse represents a response from Claude AI service.
type ClaudeResponse struct {
	Content []struct {
		Text string `json:"text"`
	} `json:"content"`
}

// NewHandler creates a new Lambda handler with initialized AWS clients and database connection.
func NewHandler(ctx context.Context, logger *slog.Logger) (*Handler, error) {
	logger.Info("Initializing Lambda handler")
	
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		logger.Error("Failed to load AWS SDK config", "error", err)
		return nil, fmt.Errorf("unable to load SDK config: %w", err)
	}

	h := &Handler{
		bedrockClient: bedrockruntime.NewFromConfig(cfg),
		secretsClient: secretsmanager.NewFromConfig(cfg),
	}

	if initErr := h.initDB(ctx, logger); initErr != nil {
		return nil, fmt.Errorf("failed to initialize database: %w", initErr)
	}

	logger.Info("Lambda handler initialized successfully")
	return h, nil
}

func (h *Handler) initDB(ctx context.Context, logger *slog.Logger) error {
	logger.Info("Initializing database connection")
	
	password, err := h.getDBPassword(ctx, logger)
	if err != nil {
		return fmt.Errorf("failed to get DB password: %w", err)
	}

	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=require",
		os.Getenv("DB_HOST"),
		os.Getenv("DB_PORT"),
		os.Getenv("DB_USER"),
		password,
		os.Getenv("DB_NAME"),
	)

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}

	if pingErr := db.Ping(); pingErr != nil {
		logger.Error("Failed to ping database", "error", pingErr)
		return fmt.Errorf("failed to ping database: %w", pingErr)
	}

	h.db = db
	logger.Info("Database connection established successfully")

	return nil
}

func (h *Handler) getDBPassword(ctx context.Context, _ *slog.Logger) (string, error) {
	secretARN := os.Getenv("DB_SECRET_ARN")
	if secretARN == "" {
		return "", ErrSecretARNNotSet
	}

	result, err := h.secretsClient.GetSecretValue(ctx, &secretsmanager.GetSecretValueInput{
		SecretId: &secretARN,
	})
	if err != nil {
		return "", fmt.Errorf("failed to get secret: %w", err)
	}

	return *result.SecretString, nil
}

func (h *Handler) invokeClaude(ctx context.Context, logger *slog.Logger, prompt string) (string, error) {
	modelID := os.Getenv("BEDROCK_MODEL_ID")
	logger.Info("Invoking Bedrock model", "model_id", modelID)

	request := ClaudeRequest{
		AnthropicVersion: "bedrock-2023-05-31",
		MaxTokens:        MaxTokens,
		Messages: []ClaudeMessage{
			{
				Role:    "user",
				Content: prompt,
			},
		},
	}

	body, err := json.Marshal(request)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	resp, err := h.bedrockClient.InvokeModel(ctx, &bedrockruntime.InvokeModelInput{
		ModelId:     &modelID,
		Body:        body,
		ContentType: stringPtr("application/json"),
		Accept:      stringPtr("application/json"),
	})
	if err != nil {
		return "", fmt.Errorf("failed to invoke model: %w", err)
	}

	var response ClaudeResponse
	if unmarshalErr := json.Unmarshal(resp.Body, &response); unmarshalErr != nil {
		logger.Error("Failed to unmarshal Bedrock response", "error", unmarshalErr)
		return "", fmt.Errorf("failed to unmarshal response: %w", unmarshalErr)
	}

	if len(response.Content) == 0 {
		logger.Error("Received empty response from Claude")
		return "", ErrEmptyClaudeResponse
	}

	logger.Info("Bedrock response received successfully")
	return response.Content[0].Text, nil
}

func (h *Handler) handleRequest(ctx context.Context, logger *slog.Logger, request *events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	// Extract correlation ID from headers
	correlationID := request.Headers["X-Correlation-ID"]
	if correlationID == "" {
		correlationID = request.Headers["x-correlation-id"] // case insensitive fallback
	}
	if correlationID == "" {
		correlationID = "unknown"
	}

	// Add correlation ID to context and create logger with correlation ID
	ctx = withCorrelationID(ctx, correlationID)
	logger = loggerWithCorrelationID(logger, ctx)

	logger.Info("Request received", "path", request.Path, "method", request.HTTPMethod)

	switch request.Path {
	case "/analyze-meal":
		return h.analyzeMeal(ctx, logger, request)
	case "/meals":
		return h.getMealHistory(ctx, logger)
	default:
		logger.Warn("Unknown path requested", "path", request.Path)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusNotFound,
			Body:       jsonString(map[string]string{"error": "Not found"}),
		}, nil
	}
}

func (h *Handler) analyzeMeal(ctx context.Context, logger *slog.Logger, request *events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	logger.Info("Starting meal analysis")
	
	var mealReq MealRequest
	if err := json.Unmarshal([]byte(request.Body), &mealReq); err != nil {
		logger.Error("Failed to unmarshal request body", "error", err)

		return events.APIGatewayProxyResponse{
			StatusCode: StatusBadRequest,
			Body:       jsonString(map[string]string{"error": "Invalid request body"}),
		}, nil
	}

	if mealReq.Description == "" {
		logger.Warn("Empty meal description provided")
		
		return events.APIGatewayProxyResponse{
			StatusCode: StatusBadRequest,
			Body:       jsonString(map[string]string{"error": "Meal description is required"}),
		}, nil
	}

	// Validate and set eaten_at time
	if mealReq.EatenAt.IsZero() {
		mealReq.EatenAt = time.Now()
		logger.Info("No eaten_at provided, using current time")
	}
	
	logger.Info("Meal description received", 
		"description_length", len(mealReq.Description),
		"eaten_at", mealReq.EatenAt.Format(time.RFC3339))

	prompt := fmt.Sprintf(`Analyze the nutritional content of the following meal: "%s"

Please provide a detailed nutritional analysis. You should use the USDA nutrition database (via MCP if available) to get accurate nutritional information for the ingredients.

Return your response in the following JSON format:
{
  "analysis": "A brief analysis of the meal and its nutritional value",
  "nutrition": {
    "calories": 0,
    "protein_g": 0,
    "carbohydrates_g": 0,
    "fat_g": 0,
    "fiber_g": 0,
    "sugar_g": 0,
    "saturated_fat_g": 0,
    "sodium_mg": 0,
    "cholesterol_mg": 0,
    "vitamin_a_mcg": 0,
    "vitamin_c_mg": 0,
    "vitamin_d_mcg": 0,
    "calcium_mg": 0,
    "iron_mg": 0,
    "potassium_mg": 0
  }
}

Make your best estimate based on typical serving sizes and common preparations if exact details aren't provided.`, mealReq.Description)

	logger.Info("Invoking Claude for nutrition analysis")
	response, err := h.invokeClaude(ctx, logger, prompt)
	if err != nil {
		logger.Error("Failed to invoke Claude", "error", err)

		return events.APIGatewayProxyResponse{
			StatusCode: StatusInternalError,
			Body:       jsonString(map[string]string{"error": "Failed to analyze meal"}),
		}, nil
	}
	
	logger.Info("Claude analysis completed successfully")

	var analysisResult struct {
		Analysis  string          `json:"analysis"`
		Nutrition NutritionalData `json:"nutrition"`
	}

	if unmarshalErr := json.Unmarshal([]byte(response), &analysisResult); unmarshalErr != nil {
		logger.Error("Failed to parse nutritional data", "error", unmarshalErr, "response", response)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusInternalError,
			Body:       jsonString(map[string]string{"error": "Failed to parse nutritional data"}),
		}, nil
	}

	logger.Info("Saving meal analysis to database")
	correlationID := getCorrelationID(ctx)
	
	var mealID int
	err = h.db.QueryRow(`
		INSERT INTO meals (correlation_id, description, analysis, calories, protein_g, carbohydrates_g, fat_g, 
			fiber_g, sugar_g, saturated_fat_g, sodium_mg, cholesterol_mg, vitamin_a_mcg, 
			vitamin_c_mg, vitamin_d_mcg, calcium_mg, iron_mg, potassium_mg, eaten_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)
		RETURNING id`,
		correlationID,
		mealReq.Description,
		analysisResult.Analysis,
		analysisResult.Nutrition.Calories,
		analysisResult.Nutrition.Protein,
		analysisResult.Nutrition.Carbohydrates,
		analysisResult.Nutrition.Fat,
		analysisResult.Nutrition.Fiber,
		analysisResult.Nutrition.Sugar,
		analysisResult.Nutrition.SaturatedFat,
		analysisResult.Nutrition.Sodium,
		analysisResult.Nutrition.Cholesterol,
		analysisResult.Nutrition.VitaminA,
		analysisResult.Nutrition.VitaminC,
		analysisResult.Nutrition.VitaminD,
		analysisResult.Nutrition.Calcium,
		analysisResult.Nutrition.Iron,
		analysisResult.Nutrition.Potassium,
		mealReq.EatenAt,
	).Scan(&mealID)
	if err != nil {
		logger.Error("Failed to save meal analysis", "error", err)

		return events.APIGatewayProxyResponse{
			StatusCode: StatusInternalError,
			Body:       jsonString(map[string]string{"error": "Failed to save meal analysis"}),
		}, nil
	}

	logger.Info("Meal analysis completed successfully", "meal_id", mealID)
	return events.APIGatewayProxyResponse{
		StatusCode: StatusOK,
		Body: jsonString(map[string]interface{}{
			"id":             mealID,
			"correlation_id": correlationID,
			"eaten_at":       mealReq.EatenAt,
			"analysis":       analysisResult.Analysis,
			"nutrition":      analysisResult.Nutrition,
		}),
	}, nil
}

func (h *Handler) getMealHistory(_ context.Context, logger *slog.Logger) (events.APIGatewayProxyResponse, error) {
	logger.Info("Fetching meal history")
	
	rows, err := h.db.Query(`
		SELECT id, correlation_id, description, analysis, calories, protein_g, carbohydrates_g, fat_g, 
			fiber_g, sugar_g, saturated_fat_g, sodium_mg, cholesterol_mg, vitamin_a_mcg, 
			vitamin_c_mg, vitamin_d_mcg, calcium_mg, iron_mg, potassium_mg, eaten_at, created_at
		FROM meals 
		ORDER BY eaten_at DESC 
		LIMIT $1`, MealHistoryLimit)
	if err != nil {
		logger.Error("Failed to query meal history", "error", err)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusInternalError,
			Body:       jsonString(map[string]string{"error": "Failed to query meal history"}),
		}, nil
	}

	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			logger.Error("Failed to close rows", "error", closeErr)
		}
	}()

	var meals []MealAnalysis

	for rows.Next() {
		var m MealAnalysis
		scanErr := rows.Scan(
			&m.ID,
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
			&m.EatenAt,
			&m.Timestamp,
		)

		if scanErr != nil {
			continue
		}

		meals = append(meals, m)
	}

	if rowsErr := rows.Err(); rowsErr != nil {
		logger.Error("Error iterating rows", "error", rowsErr)

		return events.APIGatewayProxyResponse{
			StatusCode: StatusInternalError,
			Body:       jsonString(map[string]string{"error": "Failed to process meal history"}),
		}, nil
	}

	logger.Info("Meal history retrieved successfully", "count", len(meals))
	return events.APIGatewayProxyResponse{
		StatusCode: StatusOK,
		Body:       jsonString(meals),
	}, nil
}

func jsonString(v interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func stringPtr(s string) *string {
	return &s
}

// withCorrelationID adds correlation ID to context
func withCorrelationID(ctx context.Context, correlationID string) context.Context {
	return context.WithValue(ctx, CorrelationIDKey, correlationID)
}

// getCorrelationID retrieves correlation ID from context
func getCorrelationID(ctx context.Context) string {
	if id, ok := ctx.Value(CorrelationIDKey).(string); ok {
		return id
	}
	return "unknown"
}

// loggerWithCorrelationID creates a logger with correlation ID field
func loggerWithCorrelationID(logger *slog.Logger, ctx context.Context) *slog.Logger {
	correlationID := getCorrelationID(ctx)
	return logger.With("correlation_id", correlationID)
}

func main() {
	ctx := context.Background()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	handler, err := NewHandler(ctx, logger)
	if err != nil {
		logger.Error("Failed to initialize handler", "error", err)
		os.Exit(1)
	}

	lambda.Start(func(ctx context.Context, request events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
		return handler.handleRequest(ctx, logger, &request)
	})
}
