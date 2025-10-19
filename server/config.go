// config.go contains configuration validation and environment variable handling.
package main

import (
	"fmt"
	"log/slog"
	"os"
)

// validateConfig checks that all required environment variables are set.
func validateConfig(logger *slog.Logger) error {
	requiredVars := map[string]string{
		"DB_HOST":          os.Getenv("DB_HOST"),
		"DB_PORT":          os.Getenv("DB_PORT"),
		"DB_USER":          os.Getenv("DB_USER"),
		"DB_NAME":          os.Getenv("DB_NAME"),
		"DB_SECRET_ARN":    os.Getenv("DB_SECRET_ARN"),
		"BEDROCK_MODEL_ID": os.Getenv("BEDROCK_MODEL_ID"),
		"JWT_SECRET":       os.Getenv("JWT_SECRET"),
		"AWS_REGION":       os.Getenv("AWS_REGION"),
		"AWS_ACCOUNT_ID":   os.Getenv("AWS_ACCOUNT_ID"),
		"PROJECT_NAME":     os.Getenv("PROJECT_NAME"),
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
