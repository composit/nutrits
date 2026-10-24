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

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/bedrockagentruntime"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	_ "github.com/lib/pq"

	"github.com/mr_mattr/nutrits/server/internal/ai"
	"github.com/mr_mattr/nutrits/server/internal/async"
	"github.com/mr_mattr/nutrits/server/internal/db"
	"github.com/mr_mattr/nutrits/server/internal/handlers"
	"github.com/mr_mattr/nutrits/server/internal/jobs"
	"github.com/mr_mattr/nutrits/server/internal/mcp"
	"github.com/mr_mattr/nutrits/server/internal/oauth"
	"github.com/mr_mattr/nutrits/server/internal/storage"
	webauthnpkg "github.com/mr_mattr/nutrits/server/internal/webauthn"
)

var (
	// ErrSecretARNNotSet indicates the DB_SECRET_ARN environment variable is not configured.
	ErrSecretARNNotSet = errors.New("DB_SECRET_ARN not set")
	// ErrMissingConfig indicates required configuration is missing.
	ErrMissingConfig = errors.New("missing required configuration")
)

// App contains the application dependencies and HTTP handler.
type App struct {
	database       *sql.DB
	secretsClient  *secretsmanager.Client
	router         *handlers.Router
	logger         *slog.Logger
	asyncProcessor *async.Processor
}

// NewApp creates a new application with initialized AWS clients and database connection.
func NewApp(ctx context.Context, logger *slog.Logger) (*App, error) {
	logger.Info("Initializing application")

	if err := validateConfig(logger); err != nil {
		return nil, err
	}

	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		logger.Error("Failed to load AWS SDK config", "error", err)
		return nil, fmt.Errorf("unable to load SDK config: %w", err)
	}

	app := &App{
		secretsClient: secretsmanager.NewFromConfig(cfg),
		logger:        logger,
	}

	if initErr := app.initDB(ctx, logger); initErr != nil {
		return nil, fmt.Errorf("failed to initialize database: %w", initErr)
	}

	// Create stores and services
	mealsStore := db.NewMealsStore(app.database)
	usersStore := db.NewUsersStore(app.database)
	daysStore := db.NewDaysStore(app.database)
	bedrockAgentClient := bedrockagentruntime.NewFromConfig(cfg)
	bedrockRuntimeClient := bedrockruntime.NewFromConfig(cfg)
	dynamoClient := dynamodb.NewFromConfig(cfg)
	lambdaClient := lambda.NewFromConfig(cfg)
	aiAgent := ai.NewNutritionAgent(bedrockAgentClient)
	visionAgent := ai.NewVisionAgent(bedrockRuntimeClient)
	jobsStore := jobs.NewStore(dynamoClient)

	s3Store, err := storage.New(ctx, logger)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize S3 storage: %w", err)
	}

	// Create async processor for handling async Lambda invocations
	app.asyncProcessor = async.NewProcessor(mealsStore, usersStore, aiAgent, jobsStore, logger)

	// Create Lambda invoker function for async meal processing
	lambdaInvoker := handlers.NewLambdaInvoker(lambdaClient, logger)

	// Create handlers
	mealsHandler := handlers.NewMealsHandler(mealsStore, jobsStore, lambdaInvoker)
	chatHandler := handlers.NewChatHandler(mealsStore, usersStore, daysStore, aiAgent)
	authHandler := handlers.NewAuthHandler(usersStore)
	jobsHandler := handlers.NewJobsHandler(jobsStore)
	goalsHandler := handlers.NewGoalsHandler(usersStore)
	daysHandler := handlers.NewDaysHandler(daysStore)
	uploadsHandler := handlers.NewUploadsHandler(s3Store)
	describeHandler := handlers.NewDescribeHandler(s3Store, visionAgent)
	mealImageHandler := handlers.NewMealImageHandler(mealsStore, s3Store)
	oauthClients := oauth.NewClientStore(app.database)
	oauthGrants := oauth.NewGrantStore(app.database)
	oauthCodes := oauth.NewCodeStore(dynamoClient)
	pwVerifier := handlers.NewPasswordVerifier(usersStore)
	oauthServer := oauth.NewServer(
		oauth.Config{Issuer: os.Getenv("OAUTH_ISSUER")},
		oauthClients, oauthGrants, oauthCodes, pwVerifier, logger,
	)
	mcpHandler := mcp.NewHTTPHandler(mealsStore, oauthServer.BearerAuth)

	webAuthnStore := db.NewWebAuthnStore(app.database)
	webAuthnSessions := webauthnpkg.NewDynamoStore(dynamoClient)
	webAuthnService, err := webauthnpkg.NewService(ctx, webAuthnSessions)
	if err != nil {
		return nil, fmt.Errorf("failed to init webauthn service: %w", err)
	}
	webAuthnHandler := handlers.NewWebAuthnHandler(webAuthnService, webAuthnStore, usersStore)

	// Create router (implements http.Handler)
	app.router = handlers.NewRouter(logger, mealsHandler, chatHandler, authHandler, jobsHandler, goalsHandler, daysHandler, uploadsHandler, describeHandler, mealImageHandler, oauthServer, webAuthnHandler, mcpHandler)

	logger.Info("Application initialized successfully")
	return app, nil
}

// Handler returns the application's HTTP handler.
func (app *App) Handler() http.Handler {
	return app.router
}

// AsyncProcessor returns the async event processor for handling non-HTTP Lambda invocations.
func (app *App) AsyncProcessor() *async.Processor {
	return app.asyncProcessor
}

// initDB initializes the database connection.
func (app *App) initDB(ctx context.Context, logger *slog.Logger) error {
	logger.Info("Initializing database connection")

	password, err := app.getDBPassword(ctx, logger)
	if err != nil {
		logger.Error("Failed to retrieve database password", "error", err)
		return fmt.Errorf("failed to get DB password: %w", err)
	}

	logger.Info("Successfully retrieved database password")
	logger.Info("Database connection details",
		"host", os.Getenv("DB_HOST"),
		"port", os.Getenv("DB_PORT"),
		"user", os.Getenv("DB_USER"),
		"dbname", os.Getenv("DB_NAME"))

	sslMode := "require"
	if os.Getenv("BEDROCK_MOCK_URL") != "" {
		sslMode = "disable"
	}

	// Build DSN with optional schema support for multi-environment isolation
	schema := os.Getenv("DB_SCHEMA")
	if schema == "" {
		schema = "public"
	}

	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s search_path=%s",
		os.Getenv("DB_HOST"),
		os.Getenv("DB_PORT"),
		os.Getenv("DB_USER"),
		password,
		os.Getenv("DB_NAME"),
		sslMode,
		schema,
	)

	logger.Info("Using database schema", "schema", schema)

	database, err := sql.Open("postgres", dsn)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}

	if pingErr := database.Ping(); pingErr != nil {
		logger.Error("Failed to ping database", "error", pingErr)
		return fmt.Errorf("failed to ping database: %w", pingErr)
	}

	app.database = database
	logger.Info("Database connection established successfully")

	return nil
}

// getDBPassword retrieves the database password from AWS Secrets Manager or environment variable.
func (app *App) getDBPassword(ctx context.Context, logger *slog.Logger) (string, error) {
	// In local development mode, use the DB_PASSWORD environment variable
	if os.Getenv("BEDROCK_MOCK_URL") != "" {
		password := os.Getenv("DB_PASSWORD")
		if password == "" {
			return "", fmt.Errorf("DB_PASSWORD environment variable not set")
		}
		logger.Info("Using DB_PASSWORD from environment variable for local development")
		return password, nil
	}

	// In production, use AWS Secrets Manager
	secretARN := os.Getenv("DB_SECRET_ARN")
	if secretARN == "" {
		return "", ErrSecretARNNotSet
	}

	result, err := app.secretsClient.GetSecretValue(ctx, &secretsmanager.GetSecretValueInput{
		SecretId: &secretARN,
	})
	if err != nil {
		return "", fmt.Errorf("failed to get secret: %w", err)
	}

	logger.Info("Retrieved secret from Secrets Manager", "version_id", *result.VersionId)

	var secret struct {
		Password string `json:"password"`
	}
	if err := json.Unmarshal([]byte(*result.SecretString), &secret); err != nil {
		return "", fmt.Errorf("failed to parse secret JSON: %w", err)
	}

	logger.Info("Password retrieved from secret", "password_length", len(secret.Password))

	return secret.Password, nil
}

// validateConfig checks that all required environment variables are set.
func validateConfig(logger *slog.Logger) error {
	isLocalMode := os.Getenv("BEDROCK_MOCK_URL") != ""

	requiredVars := map[string]string{
		"JWT_SECRET":               os.Getenv("JWT_SECRET"),
		"OAUTH_ISSUER":             os.Getenv("OAUTH_ISSUER"),
		"WEBAUTHN_RP_ID":           os.Getenv("WEBAUTHN_RP_ID"),
		"WEBAUTHN_RP_ORIGINS":      os.Getenv("WEBAUTHN_RP_ORIGINS"),
		"WEBAUTHN_RP_DISPLAY_NAME": os.Getenv("WEBAUTHN_RP_DISPLAY_NAME"),
	}

	if isLocalMode {
		logger.Info("Running in local development mode")
		requiredVars["DB_HOST"] = os.Getenv("DB_HOST")
		requiredVars["DB_PORT"] = os.Getenv("DB_PORT")
		requiredVars["DB_USER"] = os.Getenv("DB_USER")
		requiredVars["DB_NAME"] = os.Getenv("DB_NAME")
		requiredVars["DB_PASSWORD"] = os.Getenv("DB_PASSWORD")
		requiredVars["MEAL_IMAGES_BUCKET"] = os.Getenv("MEAL_IMAGES_BUCKET")
	} else {
		logger.Info("Running in production mode")
		requiredVars["DB_SECRET_ARN"] = os.Getenv("DB_SECRET_ARN")
		requiredVars["BEDROCK_MODEL_ID"] = os.Getenv("BEDROCK_MODEL_ID")
		requiredVars["AWS_REGION"] = os.Getenv("AWS_REGION")
		requiredVars["AWS_ACCOUNT_ID"] = os.Getenv("AWS_ACCOUNT_ID")
		requiredVars["PROJECT_NAME"] = os.Getenv("PROJECT_NAME")
		requiredVars["MEAL_IMAGES_BUCKET"] = os.Getenv("MEAL_IMAGES_BUCKET")
		requiredVars["BEDROCK_VISION_MODEL_ID"] = os.Getenv("BEDROCK_VISION_MODEL_ID")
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
