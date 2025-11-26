// config.go contains configuration validation and environment variable handling.
package main

import (
	"fmt"
	"log/slog"
	"os"
)

// validateConfig checks that all required environment variables are set.
func validateConfig(logger *slog.Logger) error {
	// Check if running in local development mode
	isLocalMode := os.Getenv("BEDROCK_MOCK_URL") != ""

	requiredVars := map[string]string{
		"JWT_SECRET": os.Getenv("JWT_SECRET"),
	}

	// Add database configuration based on mode
	if isLocalMode {
		// Local mode uses direct DB credentials
		logger.Info("Running in local development mode")
		requiredVars["DB_HOST"] = os.Getenv("DB_HOST")
		requiredVars["DB_PORT"] = os.Getenv("DB_PORT")
		requiredVars["DB_USER"] = os.Getenv("DB_USER")
		requiredVars["DB_NAME"] = os.Getenv("DB_NAME")
		requiredVars["DB_PASSWORD"] = os.Getenv("DB_PASSWORD")
	} else {
		// Production mode uses AWS Secrets Manager
		logger.Info("Running in production mode")
		requiredVars["DB_SECRET_ARN"] = os.Getenv("DB_SECRET_ARN")
		requiredVars["BEDROCK_MODEL_ID"] = os.Getenv("BEDROCK_MODEL_ID")
		requiredVars["AWS_REGION"] = os.Getenv("AWS_REGION")
		requiredVars["AWS_ACCOUNT_ID"] = os.Getenv("AWS_ACCOUNT_ID")
		requiredVars["PROJECT_NAME"] = os.Getenv("PROJECT_NAME")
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
