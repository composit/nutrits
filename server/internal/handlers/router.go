// Package handlers provides HTTP request handlers for API endpoints.
package handlers

import (
	"context"
	"log/slog"
	"strings"

	"github.com/aws/aws-lambda-go/events"
	"github.com/mr_mattr/nutrits/server/internal/middleware"
)

// Router handles request routing to appropriate handlers.
type Router struct {
	mealsHandler *MealsHandler
	chatHandler  *ChatHandler
	authHandler  *AuthHandler
	jobsHandler  *JobsHandler
	authMW       *middleware.AuthMiddleware
}

// NewRouter creates a new Router with all handlers.
func NewRouter(mealsHandler *MealsHandler, chatHandler *ChatHandler, authHandler *AuthHandler, jobsHandler *JobsHandler) *Router {
	return &Router{
		mealsHandler: mealsHandler,
		chatHandler:  chatHandler,
		authHandler:  authHandler,
		jobsHandler:  jobsHandler,
		authMW:       middleware.NewAuthMiddleware(),
	}
}

// HandleRequest routes incoming requests to the appropriate handler.
func (r *Router) HandleRequest(ctx context.Context, logger *slog.Logger, request *events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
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

	switch {
	case request.Path == "/register":
		return r.authHandler.Register(ctx, logger, request)
	case request.Path == "/login":
		return r.authHandler.Login(ctx, logger, request)
	case request.Path == "/analyze-meal":
		return r.authMW.Wrap(ctx, logger, request, r.mealsHandler.AnalyzeMeal)
	case request.Path == "/meals":
		if request.HTTPMethod == "DELETE" {
			return r.authMW.Wrap(ctx, logger, request, r.mealsHandler.DeleteMeal)
		}
		return r.authMW.Wrap(ctx, logger, request, r.mealsHandler.GetMealHistory)
	case request.Path == "/chat-meals":
		return r.authMW.Wrap(ctx, logger, request, r.chatHandler.ChatMealHistory)
	case strings.HasPrefix(request.Path, "/jobs/"):
		return r.authMW.Wrap(ctx, logger, request, r.jobsHandler.GetJobStatus)
	default:
		logger.Warn("Unknown path requested", "path", request.Path)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusNotFound,
			Body:       jsonString(map[string]string{"error": "Not found"}),
		}, nil
	}
}

// withCorrelationID adds correlation ID to context
func withCorrelationID(ctx context.Context, correlationID string) context.Context {
	return context.WithValue(ctx, CorrelationIDKey, correlationID)
}

// loggerWithCorrelationID creates a logger with correlation ID field
func loggerWithCorrelationID(logger *slog.Logger, ctx context.Context) *slog.Logger {
	correlationID := getCorrelationID(ctx)
	return logger.With("correlation_id", correlationID)
}
