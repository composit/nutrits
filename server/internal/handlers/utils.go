// Package handlers provides HTTP request handlers for API endpoints.
package handlers

import (
	"context"
	"encoding/json"
	"os"
	"strings"

	"github.com/aws/aws-lambda-go/events"
)

// HTTP status codes
const (
	StatusOK            = 200
	StatusCreated       = 201
	StatusAccepted      = 202
	StatusBadRequest    = 400
	StatusNotFound      = 404
	StatusInternalError = 500
)

// Constants
const (
	// MealHistoryLimit is the maximum number of meals to return in history.
	MealHistoryLimit = 20
)

// Context keys
type contextKey string

const (
	// CorrelationIDKey is the context key for correlation ID.
	CorrelationIDKey contextKey = "correlation_id"
)

// jsonString converts any value to a JSON string.
func jsonString(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// corsHeaders returns standard CORS headers for API responses.
// The allowed origin is read from the CORS_ALLOWED_ORIGIN environment variable.
// If not set, it defaults to restricting to no origin (empty string).
func corsHeaders() map[string]string {
	allowedOrigin := os.Getenv("CORS_ALLOWED_ORIGIN")
	if allowedOrigin == "" {
		allowedOrigin = "https://nutrits.com" // Safe default
	}
	return map[string]string{
		"Access-Control-Allow-Origin":  allowedOrigin,
		"Access-Control-Allow-Methods": "GET, POST, PUT, DELETE, OPTIONS",
		"Access-Control-Allow-Headers": "Content-Type, Authorization, X-Correlation-ID",
	}
}

// errorResponse creates a standard error response.
func errorResponse(statusCode int, message string) events.APIGatewayProxyResponse {
	return events.APIGatewayProxyResponse{
		StatusCode: statusCode,
		Headers:    corsHeaders(),
		Body:       jsonString(map[string]string{"error": message}),
	}
}

// getCorrelationID retrieves correlation ID from context
func getCorrelationID(ctx context.Context) string {
	if id, ok := ctx.Value(CorrelationIDKey).(string); ok {
		return id
	}
	return "unknown"
}

// extractJSON extracts the first valid JSON object from a string that may contain other text
func extractJSON(text string) string {
	// Find the first opening brace
	start := strings.Index(text, "{")
	if start == -1 {
		return ""
	}

	// Find the matching closing brace
	braceCount := 0
	for i := start; i < len(text); i++ {
		if text[i] == '{' {
			braceCount++
		} else if text[i] == '}' {
			braceCount--
			if braceCount == 0 {
				return text[start : i+1]
			}
		}
	}

	return ""
}

// extractNonJSON extracts the non-JSON text from the agent's response, filtering out markdown code fences
func extractNonJSON(fullText, jsonPart string) string {
	if jsonPart == "" {
		return fullText
	}

	// Get text before JSON
	jsonStart := strings.Index(fullText, jsonPart)
	if jsonStart == -1 {
		return ""
	}

	beforeJSON := strings.TrimSpace(fullText[:jsonStart])
	afterJSON := strings.TrimSpace(fullText[jsonStart+len(jsonPart):])

	// Remove markdown code fences from both parts
	beforeJSON = stripMarkdownFences(beforeJSON)
	afterJSON = stripMarkdownFences(afterJSON)

	// Combine before and after, with a separator if both exist
	if beforeJSON != "" && afterJSON != "" {
		return beforeJSON + "\n\n" + afterJSON
	} else if beforeJSON != "" {
		return beforeJSON
	} else if afterJSON != "" {
		return afterJSON
	}

	return ""
}

// stripMarkdownFences removes markdown code fence markers from text
func stripMarkdownFences(text string) string {
	text = strings.TrimSpace(text)

	// Remove opening code fences (```json, ```markdown, ```, etc.)
	lines := strings.Split(text, "\n")
	var cleaned []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		// Skip lines that are just code fence markers
		if trimmed == "```" || strings.HasPrefix(trimmed, "```json") ||
			strings.HasPrefix(trimmed, "```markdown") || strings.HasPrefix(trimmed, "```text") {
			continue
		}
		cleaned = append(cleaned, line)
	}

	result := strings.Join(cleaned, "\n")
	return strings.TrimSpace(result)
}
