// Package handlers provides HTTP request handlers for API endpoints.
package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	lambdatypes "github.com/aws/aws-sdk-go-v2/service/lambda/types"

	"github.com/mr_mattr/nutrits/server/internal/async"
)

// LambdaInvoker handles async Lambda invocations for meal processing.
type LambdaInvoker struct {
	client       *lambda.Client
	logger       *slog.Logger
	functionName string
}

// NewLambdaInvoker creates a new Lambda invoker.
// The function name is derived from PROJECT_NAME and ENVIRONMENT environment variables.
func NewLambdaInvoker(client *lambda.Client, logger *slog.Logger) *LambdaInvoker {
	// Build the function name from environment - this is the same Lambda
	// that handles HTTP requests, but we invoke it async for processing
	// Format matches Terraform: ${project_name}-${environment}-bedrock-processor
	projectName := os.Getenv("PROJECT_NAME")
	environment := os.Getenv("ENVIRONMENT")
	functionName := fmt.Sprintf("%s-%s-bedrock-processor", projectName, environment)

	return &LambdaInvoker{
		client:       client,
		logger:       logger,
		functionName: functionName,
	}
}

// InvokeMealProcessing triggers async meal processing by invoking this Lambda
// with InvocationType=Event (fire-and-forget async invocation).
func (l *LambdaInvoker) InvokeMealProcessing(ctx context.Context, event async.MealProcessEvent) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal event: %w", err)
	}

	l.logger.Info("Invoking Lambda for async meal processing",
		"function_name", l.functionName,
		"meal_id", event.MealID,
		"action", event.Action,
	)

	// InvocationType=Event means async (fire-and-forget)
	// The Lambda will run to completion even after this call returns
	_, err = l.client.Invoke(ctx, &lambda.InvokeInput{
		FunctionName:   aws.String(l.functionName),
		InvocationType: lambdatypes.InvocationTypeEvent,
		Payload:        payload,
	})
	if err != nil {
		return fmt.Errorf("failed to invoke Lambda: %w", err)
	}

	l.logger.Info("Async Lambda invocation successful", "meal_id", event.MealID)
	return nil
}
