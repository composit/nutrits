//go:build lambda

// Package main implements a nutrition analysis Lambda function using AWS Bedrock.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/aws/aws-lambda-go/events"
	awslambda "github.com/aws/aws-lambda-go/lambda"
	"github.com/mr_mattr/nutrits/server/internal/lambda"
)

func main() {
	ctx := context.Background()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	app, err := NewApp(ctx, logger)
	if err != nil {
		logger.Error("Failed to initialize application", "error", err)
		os.Exit(1)
	}

	// Create Lambda adapter that wraps the http.Handler
	adapter := lambda.NewAdapter(app.Handler())

	awslambda.Start(func(ctx context.Context, request events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
		return adapter.Handle(ctx, request)
	})
}
