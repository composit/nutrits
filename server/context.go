// context.go contains context management utilities for request tracking.
package main

import (
	"context"
	"log/slog"
)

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
