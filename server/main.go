//go:build !dev

// Package main implements a nutrition analysis Lambda function using AWS Bedrock.
package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"

	"github.com/aws/aws-lambda-go/events"
	awslambda "github.com/aws/aws-lambda-go/lambda"
	"github.com/mr_mattr/nutrits/server/internal/async"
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

	// Multi-event handler: routes between API Gateway and async events
	awslambda.Start(func(ctx context.Context, rawEvent json.RawMessage) (any, error) {
		// Try to detect event type by checking for known fields
		var probe struct {
			// API Gateway fields
			HTTPMethod string `json:"httpMethod"`
			Path       string `json:"path"`
			// Async event fields
			Action string `json:"action"`
		}

		if err := json.Unmarshal(rawEvent, &probe); err != nil {
			logger.Error("Failed to probe event type", "error", err)
			return nil, err
		}

		// Route based on detected event type
		if probe.Action != "" {
			// This is an async event
			logger.Info("Handling async event", "action", probe.Action)
			return handleAsyncEvent(ctx, rawEvent, app, logger)
		}

		// Default: API Gateway event
		var apiEvent events.APIGatewayProxyRequest
		if err := json.Unmarshal(rawEvent, &apiEvent); err != nil {
			logger.Error("Failed to unmarshal API Gateway event", "error", err)
			return nil, err
		}

		return adapter.Handle(ctx, apiEvent)
	})
}

// handleAsyncEvent processes async events (meal processing, etc.)
func handleAsyncEvent(ctx context.Context, rawEvent json.RawMessage, app *App, logger *slog.Logger) (any, error) {
	var event async.MealProcessEvent
	if err := json.Unmarshal(rawEvent, &event); err != nil {
		logger.Error("Failed to unmarshal async event", "error", err)
		return nil, err
	}

	switch event.Action {
	case async.ActionProcessMeal:
		processor := app.AsyncProcessor()
		if err := processor.ProcessMealEvent(ctx, event); err != nil {
			logger.Error("Failed to process meal event", "error", err)
			// Return nil error so Lambda doesn't retry - the meal is marked as failed
			return map[string]string{"status": "failed", "error": err.Error()}, nil
		}
		return map[string]string{"status": "success"}, nil

	default:
		logger.Error("Unknown async action", "action", event.Action)
		return map[string]string{"status": "error", "error": "unknown action"}, nil
	}
}
