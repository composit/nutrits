// Package main implements a nutrition analysis Lambda function using AWS Bedrock.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/bedrockagentruntime"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
)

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
