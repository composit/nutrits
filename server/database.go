// database.go contains database initialization and connection management.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"

	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	_ "github.com/lib/pq"
)

// initDB initializes the database connection.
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

	// Use sslmode=disable for local development, sslmode=require for production
	sslMode := "require"
	if os.Getenv("BEDROCK_MOCK_URL") != "" {
		sslMode = "disable"
	}

	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		os.Getenv("DB_HOST"),
		os.Getenv("DB_PORT"),
		os.Getenv("DB_USER"),
		password,
		os.Getenv("DB_NAME"),
		sslMode,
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

// getDBPassword retrieves the database password from AWS Secrets Manager or environment variable.
func (h *Handler) getDBPassword(ctx context.Context, logger *slog.Logger) (string, error) {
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
