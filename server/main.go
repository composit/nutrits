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
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/bedrockagentruntime"
	"github.com/aws/aws-sdk-go-v2/service/bedrockagentruntime/types"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	_ "github.com/lib/pq"
)

var (
	// ErrSecretARNNotSet indicates the DB_SECRET_ARN environment variable is not configured.
	ErrSecretARNNotSet = errors.New("DB_SECRET_ARN not set")
	// ErrEmptyClaudeResponse indicates Claude returned an empty response.
	ErrEmptyClaudeResponse = errors.New("empty response from Claude")
	// ErrInvalidToken indicates the JWT token is invalid.
	ErrInvalidToken = errors.New("invalid token")
	// ErrUnauthorized indicates the request lacks valid authentication.
	ErrUnauthorized = errors.New("unauthorized")
	// ErrMissingConfig indicates required configuration is missing.
	ErrMissingConfig = errors.New("missing required configuration")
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
	// UserIDKey is the context key for user ID.
	UserIDKey contextKey = "user_id"
)

// Handler contains dependencies for the Lambda function.
type Handler struct {
	db                   *sql.DB
	bedrockClient        *bedrockruntime.Client
	bedrockAgentClient   *bedrockagentruntime.Client
	secretsClient        *secretsmanager.Client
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

// validateConfig checks that all required environment variables are set.
func validateConfig(logger *slog.Logger) error {
	requiredVars := map[string]string{
		"DB_HOST":           os.Getenv("DB_HOST"),
		"DB_PORT":           os.Getenv("DB_PORT"),
		"DB_USER":           os.Getenv("DB_USER"),
		"DB_NAME":           os.Getenv("DB_NAME"),
		"DB_SECRET_ARN":     os.Getenv("DB_SECRET_ARN"),
		"BEDROCK_MODEL_ID":  os.Getenv("BEDROCK_MODEL_ID"),
		"JWT_SECRET":        os.Getenv("JWT_SECRET"),
		"AWS_REGION":        os.Getenv("AWS_REGION"),
		"AWS_ACCOUNT_ID":    os.Getenv("AWS_ACCOUNT_ID"),
		"PROJECT_NAME":      os.Getenv("PROJECT_NAME"),
	}

	var missing []string
	for key, value := range requiredVars {
		if value == "" {
			missing = append(missing, key)
		}
	}

	if len(missing) > 0 {
		logger.Error("Missing required environment variables", "missing_vars", missing)
		return fmt.Errorf("%w: missing environment variables: %v", ErrMissingConfig, missing)
	}

	logger.Info("All required environment variables are set")
	return nil
}

// NewHandler creates a new Lambda handler with initialized AWS clients and database connection.
func NewHandler(ctx context.Context, logger *slog.Logger) (*Handler, error) {
	logger.Info("Initializing Lambda handler")

	// Validate configuration first
	if err := validateConfig(logger); err != nil {
		return nil, err
	}

	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		logger.Error("Failed to load AWS SDK config", "error", err)
		return nil, fmt.Errorf("unable to load SDK config: %w", err)
	}

	h := &Handler{
		bedrockClient:      bedrockruntime.NewFromConfig(cfg),
		bedrockAgentClient: bedrockagentruntime.NewFromConfig(cfg),
		secretsClient:      secretsmanager.NewFromConfig(cfg),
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
		logger.Error("Failed to retrieve database password", "error", err)
		return fmt.Errorf("failed to get DB password: %w", err)
	}

	logger.Info("Successfully retrieved database password")

	// Log connection details for debugging (without password)
	logger.Info("Database connection details",
		"host", os.Getenv("DB_HOST"),
		"port", os.Getenv("DB_PORT"),
		"user", os.Getenv("DB_USER"),
		"dbname", os.Getenv("DB_NAME"))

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

func (h *Handler) getDBPassword(ctx context.Context, logger *slog.Logger) (string, error) {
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

	logger.Info("Retrieved secret from Secrets Manager", "version_id", *result.VersionId)

	// Parse JSON secret
	var secret struct {
		Password string `json:"password"`
	}
	if err := json.Unmarshal([]byte(*result.SecretString), &secret); err != nil {
		return "", fmt.Errorf("failed to parse secret JSON: %w", err)
	}

	// Log password length for debugging (never log actual password)
	logger.Info("Password retrieved from secret", "password_length", len(secret.Password))

	return secret.Password, nil
}

func (h *Handler) invokeNutritionAgent(ctx context.Context, logger *slog.Logger, prompt string) (string, error) {
	logger.Info("Invoking inline nutrition agent for analysis")
	
	modelID := os.Getenv("BEDROCK_MODEL_ID")
	agentInstruction := os.Getenv("AGENT_INSTRUCTION")
	if agentInstruction == "" {
		agentInstruction = "You are a nutrition analysis agent with access to the USDA Food Data Central database. Analyze meal descriptions and provide accurate nutritional information using the available tools."
	}

	// Define the action group for USDA nutrition lookup
	actionGroups := []types.AgentActionGroup{
		{
			ActionGroupName: stringPtr("USDANutritionTools"),
			Description:     stringPtr("Tools for accessing USDA Food Data Central nutrition data"),
			ActionGroupExecutor: &types.ActionGroupExecutorMemberLambda{
				Value: "arn:aws:lambda:" + os.Getenv("AWS_REGION") + ":" + os.Getenv("AWS_ACCOUNT_ID") + ":function:" + os.Getenv("PROJECT_NAME") + "-usda-nutrition-mcp",
			},
			ApiSchema: &types.APISchemaMemberPayload{
				Value: getUSDAActionSchema(),
			},
		},
	}

	// Create knowledge bases if needed (empty for now)
	knowledgeBases := []types.KnowledgeBase{}

	// Invoke the inline agent
	resp, err := h.bedrockAgentClient.InvokeInlineAgent(ctx, &bedrockagentruntime.InvokeInlineAgentInput{
		FoundationModel: &modelID,
		Instruction:     &agentInstruction,
		ActionGroups:    actionGroups,
		KnowledgeBases:  knowledgeBases,
		InputText:       &prompt,
		SessionId:       stringPtr("nutrition-session-" + time.Now().Format("20060102150405")),
		EnableTrace:     boolPtr(true),
	})
	if err != nil {
		logger.Error("Failed to invoke inline agent, falling back to Claude", "error", err)
		return h.analyzeWithUSDAData(ctx, logger, prompt)
	}

	// Process the response stream
	var responseText strings.Builder
	for {
		event, ok := <-resp.GetStream().Events()
		if !ok {
			break
		}

		switch v := event.(type) {
		case *types.InlineAgentResponseStreamMemberChunk:
			if v.Value.Bytes != nil {
				responseText.Write(v.Value.Bytes)
			}
		case *types.InlineAgentResponseStreamMemberTrace:
			logger.Debug("Agent trace", "trace", v.Value)
		default:
			logger.Debug("Unknown response event type", "type", fmt.Sprintf("%T", v))
		}
	}

	result := responseText.String()
	if result == "" {
		logger.Error("Received empty response from inline agent, falling back to Claude")
		return h.analyzeWithUSDAData(ctx, logger, prompt)
	}

	logger.Info("Inline agent response received successfully")
	return result, nil
}

func (h *Handler) analyzeWithUSDAData(ctx context.Context, logger *slog.Logger, prompt string) (string, error) {
	// Enhanced prompt to work with USDA nutrition data
	enhancedPrompt := fmt.Sprintf(`%s

You are a nutrition analysis expert. Please analyze the meal description and provide accurate nutritional information.

If you need to look up specific foods, you can search for them using common food names. For example:
- "chicken breast" for chicken breast meat
- "brown rice" for brown rice
- "broccoli" for broccoli
- "apple" for apple

Provide your analysis in the exact JSON format requested, using your knowledge of nutrition data and making reasonable estimates based on typical serving sizes.`, prompt)

	// Fall back to the original Claude invocation method
	return h.invokeClaude(ctx, logger, enhancedPrompt)
}

// getUSDAActionSchema returns the OpenAPI schema for USDA nutrition tools
func getUSDAActionSchema() string {
	return `{
		"openapi": "3.0.0",
		"info": {
			"title": "USDA Nutrition API",
			"version": "1.0.0"
		},
		"paths": {
			"/search": {
				"post": {
					"summary": "Search for food items in USDA database",
					"requestBody": {
						"required": true,
						"content": {
							"application/json": {
								"schema": {
									"type": "object",
									"properties": {
										"query": {
											"type": "string",
											"description": "Food search query"
										},
										"pageSize": {
											"type": "integer",
											"description": "Number of results to return"
										}
									},
									"required": ["query"]
								}
							}
						}
					},
					"responses": {
						"200": {
							"description": "Search results",
							"content": {
								"application/json": {
									"schema": {
										"type": "object",
										"properties": {
											"foods": {
												"type": "array",
												"items": {
													"type": "object",
													"properties": {
														"fdcId": {"type": "integer"},
														"description": {"type": "string"},
														"dataType": {"type": "string"}
													}
												}
											}
										}
									}
								}
							}
						}
					}
				}
			},
			"/food": {
				"get": {
					"summary": "Get detailed nutrition information for a food item",
					"parameters": [
						{
							"name": "fdcId",
							"in": "header",
							"required": true,
							"schema": {
								"type": "string"
							}
						}
					],
					"responses": {
						"200": {
							"description": "Food nutrition details",
							"content": {
								"application/json": {
									"schema": {
										"type": "object",
										"properties": {
											"fdcId": {"type": "integer"},
											"description": {"type": "string"},
											"foodNutrients": {
												"type": "array",
												"items": {
													"type": "object",
													"properties": {
														"nutrient": {
															"type": "object",
															"properties": {
																"name": {"type": "string"},
																"unitName": {"type": "string"}
															}
														},
														"amount": {"type": "number"}
													}
												}
											}
										}
									}
								}
							}
						}
					}
				}
			}
		}
	}`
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
	case "/register":
		return h.register(ctx, logger, request)
	case "/login":
		return h.login(ctx, logger, request)
	case "/analyze-meal":
		return h.withAuth(ctx, logger, request, h.analyzeMeal)
	case "/meals":
		return h.withAuth(ctx, logger, request, h.getMealHistory)
	case "/chat-meals":
		return h.withAuth(ctx, logger, request, h.chatMealHistory)
	default:
		logger.Warn("Unknown path requested", "path", request.Path)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusNotFound,
			Body:       jsonString(map[string]string{"error": "Not found"}),
		}, nil
	}
}

// withAuth is a middleware that validates JWT tokens before proceeding
func (h *Handler) withAuth(ctx context.Context, logger *slog.Logger, request *events.APIGatewayProxyRequest, handler func(context.Context, *slog.Logger, *events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error)) (events.APIGatewayProxyResponse, error) {
	authHeader := request.Headers["Authorization"]
	if authHeader == "" {
		authHeader = request.Headers["authorization"] // case insensitive fallback
	}

	if authHeader == "" {
		logger.Warn("Missing authorization header")
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusUnauthorized,
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]string{"error": "Authorization header required"}),
		}, nil
	}

	tokenString := strings.TrimPrefix(authHeader, "Bearer ")
	if tokenString == authHeader {
		logger.Warn("Invalid authorization header format")
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusUnauthorized,
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]string{"error": "Bearer token required"}),
		}, nil
	}

	userID, err := validateJWT(tokenString)
	if err != nil {
		logger.Warn("Invalid JWT token", "error", err)
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusUnauthorized,
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]string{"error": "Invalid token"}),
		}, nil
	}

	// Add user ID to context
	ctx = withUserID(ctx, userID)
	logger = logger.With("user_id", userID)

	return handler(ctx, logger, request)
}

func (h *Handler) register(ctx context.Context, logger *slog.Logger, request *events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	logger.Info("Registration attempt blocked - registration closed")

	return events.APIGatewayProxyResponse{
		StatusCode: http.StatusForbidden,
		Body:       jsonString(map[string]string{"error": "Registration is temporarily closed"}),
	}, nil
}

func (h *Handler) login(ctx context.Context, logger *slog.Logger, request *events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	logger.Info("User login attempt")

	var userReq UserRequest
	if err := json.Unmarshal([]byte(request.Body), &userReq); err != nil {
		logger.Error("Failed to unmarshal login request", "error", err)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusBadRequest,
			Body:       jsonString(map[string]string{"error": "Invalid request body"}),
		}, nil
	}

	if userReq.Email == "" || userReq.Password == "" {
		logger.Warn("Missing credentials in login")
		return events.APIGatewayProxyResponse{
			StatusCode: StatusBadRequest,
			Body:       jsonString(map[string]string{"error": "Email and password are required"}),
		}, nil
	}

	// Get user from database
	var user User
	var passwordHash string
	err := h.db.QueryRow(`
		SELECT id, email, password_hash, first_name, last_name, created_at
		FROM users WHERE email = $1`,
		userReq.Email,
	).Scan(&user.ID, &user.Email, &passwordHash, &user.FirstName, &user.LastName, &user.CreatedAt)

	if err != nil {
		if err == sql.ErrNoRows {
			logger.Warn("Login attempt with non-existent email", "email", userReq.Email)
			return events.APIGatewayProxyResponse{
				StatusCode: http.StatusUnauthorized,
				Body:       jsonString(map[string]string{"error": "Invalid credentials"}),
			}, nil
		}
		logger.Error("Failed to query user", "error", err)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusInternalError,
			Body:       jsonString(map[string]string{"error": "Login failed"}),
		}, nil
	}

	// Check password
	if !checkPasswordHash(userReq.Password, passwordHash) {
		logger.Warn("Login attempt with incorrect password", "email", userReq.Email)
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusUnauthorized,
			Body:       jsonString(map[string]string{"error": "Invalid credentials"}),
		}, nil
	}

	// Generate JWT token
	token, err := generateJWT(user.ID)
	if err != nil {
		logger.Error("Failed to generate JWT", "error", err)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusInternalError,
			Body:       jsonString(map[string]string{"error": "Failed to generate token"}),
		}, nil
	}

	logger.Info("User logged in successfully", "user_id", user.ID, "email", user.Email)
	return events.APIGatewayProxyResponse{
		StatusCode: StatusOK,
		Headers:    corsHeaders(),
		Body:       jsonString(AuthResponse{Token: token, User: user}),
	}, nil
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

	logger.Info("Invoking nutrition agent for analysis")
	response, err := h.invokeNutritionAgent(ctx, logger, prompt)
	if err != nil {
		logger.Error("Failed to invoke Claude", "error", err)

		return events.APIGatewayProxyResponse{
			StatusCode: StatusInternalError,
			Body:       jsonString(map[string]string{"error": "Failed to analyze meal"}),
		}, nil
	}

	logger.Info("Claude analysis completed successfully")
	logger.Info("Full Claude response", "response", response)

	var analysisResult struct {
		Analysis  string          `json:"analysis"`
		Nutrition NutritionalData `json:"nutrition"`
	}

	// Extract JSON from Claude's response (it might include explanatory text before the JSON)
	jsonResponse := extractJSON(response)
	nonJSONText := extractNonJSON(response, jsonResponse)

	if jsonResponse == "" {
		logger.Error("No JSON found in Claude response", "response", response)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusOK,
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]interface{}{
				"error":          "Claude did not return structured data",
				"claude_message": response,
			}),
		}, nil
	}

	logger.Info("Extracted JSON from Claude response", "json", jsonResponse)
	if nonJSONText != "" {
		logger.Info("Non-JSON text from Claude", "text", nonJSONText)
	}

	if unmarshalErr := json.Unmarshal([]byte(jsonResponse), &analysisResult); unmarshalErr != nil {
		logger.Error("Failed to parse nutritional data", "error", unmarshalErr, "response", jsonResponse)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusInternalError,
			Body:       jsonString(map[string]string{"error": "Failed to parse nutritional data"}),
		}, nil
	}

	logger.Info("Saving meal analysis to database")
	correlationID := getCorrelationID(ctx)
	userID := getUserID(ctx)

	var mealID int
	err = h.db.QueryRow(`
		INSERT INTO meals (user_id, correlation_id, description, analysis, calories, protein_g, carbohydrates_g, fat_g, 
			fiber_g, sugar_g, saturated_fat_g, sodium_mg, cholesterol_mg, vitamin_a_mcg, 
			vitamin_c_mg, vitamin_d_mcg, calcium_mg, iron_mg, potassium_mg, eaten_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20)
		RETURNING id`,
		userID,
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

	responseBody := map[string]interface{}{
		"id":             mealID,
		"correlation_id": correlationID,
		"eaten_at":       mealReq.EatenAt,
		"analysis":       analysisResult.Analysis,
		"nutrition":      analysisResult.Nutrition,
	}

	// Include Claude's non-JSON message if present
	if nonJSONText != "" {
		responseBody["claude_message"] = nonJSONText
	}

	return events.APIGatewayProxyResponse{
		StatusCode: StatusOK,
		Headers: map[string]string{
			"Access-Control-Allow-Origin": "*",
			"Content-Type":                "application/json",
		},
		Body: jsonString(responseBody),
	}, nil
}

func (h *Handler) getMealHistory(ctx context.Context, logger *slog.Logger, _ *events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	logger.Info("Fetching meal history")
	userID := getUserID(ctx)

	rows, err := h.db.Query(`
		SELECT id, user_id, correlation_id, description, analysis, calories, protein_g, carbohydrates_g, fat_g, 
			fiber_g, sugar_g, saturated_fat_g, sodium_mg, cholesterol_mg, vitamin_a_mcg, 
			vitamin_c_mg, vitamin_d_mcg, calcium_mg, iron_mg, potassium_mg, eaten_at, created_at
		FROM meals 
		WHERE user_id = $1
		ORDER BY eaten_at DESC 
		LIMIT $2`, userID, MealHistoryLimit)
	if err != nil {
		logger.Error("Failed to query meal history", "error", err)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusInternalError,
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]string{"error": "Failed to query meal history"}),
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
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]string{"error": "Failed to process meal history"}),
		}, nil
	}

	logger.Info("Meal history retrieved successfully", "count", len(meals))
	return events.APIGatewayProxyResponse{
		StatusCode: StatusOK,
		Headers: map[string]string{
			"Access-Control-Allow-Origin": "*",
			"Content-Type":                "application/json",
		},
		Body: jsonString(meals),
	}, nil
}

// ChatMealRequest represents a request to chat about meal history
type ChatMealRequest struct {
	Question string `json:"question"`
}

func (h *Handler) chatMealHistory(ctx context.Context, logger *slog.Logger, request *events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	logger.Info("Processing meal history chat request")
	userID := getUserID(ctx)

	var chatReq ChatMealRequest
	if err := json.Unmarshal([]byte(request.Body), &chatReq); err != nil {
		logger.Error("Failed to unmarshal chat request body", "error", err)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusBadRequest,
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]string{"error": "Invalid request body"}),
		}, nil
	}

	if chatReq.Question == "" {
		logger.Warn("Empty question provided")
		return events.APIGatewayProxyResponse{
			StatusCode: StatusBadRequest,
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]string{"error": "Question is required"}),
		}, nil
	}

	// Get user's meal history
	rows, err := h.db.Query(`
		SELECT id, user_id, correlation_id, description, analysis, calories, protein_g, carbohydrates_g, fat_g, 
			fiber_g, sugar_g, saturated_fat_g, sodium_mg, cholesterol_mg, vitamin_a_mcg, 
			vitamin_c_mg, vitamin_d_mcg, calcium_mg, iron_mg, potassium_mg, eaten_at, created_at
		FROM meals 
		WHERE user_id = $1
		ORDER BY eaten_at DESC 
		LIMIT $2`, userID, MealHistoryLimit)
	if err != nil {
		logger.Error("Failed to query meal history for chat", "error", err)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusInternalError,
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]string{"error": "Failed to query meal history"}),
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
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]string{"error": "Failed to process meal history"}),
		}, nil
	}

	// Create meal summary for Claude
	mealSummary := make([]map[string]interface{}, len(meals))
	for i, meal := range meals {
		mealSummary[i] = map[string]interface{}{
			"description": meal.MealDescription,
			"eaten_at":    meal.EatenAt,
			"nutrition":   meal.Nutrition,
			"analysis":    meal.Analysis,
		}
	}

	// Create comprehensive prompt for Claude
	mealData, _ := json.MarshalIndent(mealSummary, "", "  ")
	prompt := fmt.Sprintf(`Here is a user's meal history data followed by their question about it:

MEAL HISTORY (%d meals):
%s

USER QUESTION: %s

Please analyze the meal history and provide helpful insights to answer the user's question. Be specific and reference actual data from the meals when possible. If you can identify patterns, trends, or make recommendations based on the data, please include them. Focus on being helpful and informative.`, len(meals), string(mealData), chatReq.Question)

	logger.Info("Invoking nutrition agent for meal history chat analysis", "question_length", len(chatReq.Question), "meals_count", len(meals))
	response, err := h.invokeNutritionAgent(ctx, logger, prompt)
	if err != nil {
		logger.Error("Failed to invoke Claude for chat", "error", err)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusInternalError,
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]string{"error": "Failed to analyze meal history"}),
		}, nil
	}

	logger.Info("Claude meal history chat analysis completed successfully")

	return events.APIGatewayProxyResponse{
		StatusCode: StatusOK,
		Headers: map[string]string{
			"Access-Control-Allow-Origin": "*",
			"Content-Type":                "application/json",
		},
		Body: jsonString(map[string]interface{}{
			"question": chatReq.Question,
			"response": response,
			"meals_analyzed": len(meals),
		}),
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

func boolPtr(b bool) *bool {
	return &b
}

func corsHeaders() map[string]string {
	return map[string]string{
		"Access-Control-Allow-Origin":  "*",
		"Access-Control-Allow-Methods": "GET, POST, PUT, DELETE, OPTIONS",
		"Access-Control-Allow-Headers": "Content-Type, Authorization, X-Correlation-ID",
	}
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

// withUserID adds user ID to context
func withUserID(ctx context.Context, userID int) context.Context {
	return context.WithValue(ctx, UserIDKey, userID)
}

// getUserID retrieves user ID from context
func getUserID(ctx context.Context) int {
	if id, ok := ctx.Value(UserIDKey).(int); ok {
		return id
	}
	return 0
}

// generateJWT creates a JWT token for a user
func generateJWT(userID int) (string, error) {
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		return "", errors.New("JWT_SECRET not set")
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id": userID,
		"exp":     time.Now().Add(24 * time.Hour).Unix(),
		"iat":     time.Now().Unix(),
	})

	return token.SignedString([]byte(jwtSecret))
}

// validateJWT validates a JWT token and returns the user ID
func validateJWT(tokenString string) (int, error) {
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		return 0, errors.New("JWT_SECRET not set")
	}

	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(jwtSecret), nil
	})

	if err != nil {
		return 0, err
	}

	if claims, ok := token.Claims.(jwt.MapClaims); ok && token.Valid {
		if userID, ok := claims["user_id"].(float64); ok {
			return int(userID), nil
		}
	}

	return 0, ErrInvalidToken
}

// hashPassword hashes a password using bcrypt
func hashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), 14)
	return string(bytes), err
}

// checkPasswordHash checks if a password matches a hash
func checkPasswordHash(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

// extractJSON extracts the first valid JSON object from a string that may contain other text
func extractJSON(text string) string {
	// Find the first opening brace
	start := strings.Index(text, "{")
	if start == -1 {
		return ""
	}

	// Find the matching closing brace
	braceCount := 0
	for i := start; i < len(text); i++ {
		if text[i] == '{' {
			braceCount++
		} else if text[i] == '}' {
			braceCount--
			if braceCount == 0 {
				return text[start : i+1]
			}
		}
	}

	return ""
}

// extractNonJSON extracts the non-JSON text from Claude's response
func extractNonJSON(fullText, jsonPart string) string {
	if jsonPart == "" {
		return fullText
	}

	// Get text before JSON
	jsonStart := strings.Index(fullText, jsonPart)
	if jsonStart == -1 {
		return ""
	}

	beforeJSON := strings.TrimSpace(fullText[:jsonStart])
	afterJSON := strings.TrimSpace(fullText[jsonStart+len(jsonPart):])

	// Combine before and after, with a separator if both exist
	if beforeJSON != "" && afterJSON != "" {
		return beforeJSON + "\n\n" + afterJSON
	} else if beforeJSON != "" {
		return beforeJSON
	} else if afterJSON != "" {
		return afterJSON
	}

	return ""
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
