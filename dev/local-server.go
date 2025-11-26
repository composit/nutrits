//go:build !lambda

// Package main provides a local HTTP server wrapper for Lambda handlers.
// This allows running the Lambda code locally without AWS infrastructure.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"

	"github.com/aws/aws-lambda-go/events"
)

// LocalServer wraps the Lambda handler for local HTTP development
type LocalServer struct {
	handler *Handler
	logger  *slog.Logger
}

// NewLocalServer creates a new local development server
func NewLocalServer(ctx context.Context, logger *slog.Logger) (*LocalServer, error) {
	// Override AWS SDK config to use local mock services
	if mockURL := os.Getenv("BEDROCK_MOCK_URL"); mockURL != "" {
		logger.Info("Using mock Bedrock service", "url", mockURL)
		// Note: You'll need to implement custom HTTP client for Bedrock calls
		// that routes to the mock service instead of real AWS
	}

	// Initialize the Lambda handler (but we won't use Lambda runtime)
	handler, err := NewHandler(ctx, logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create handler: %w", err)
	}

	return &LocalServer{
		handler: handler,
		logger:  logger,
	}, nil
}

// convertHTTPToAPIGatewayRequest converts an HTTP request to APIGatewayProxyRequest
func convertHTTPToAPIGatewayRequest(r *http.Request) (*events.APIGatewayProxyRequest, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read body: %w", err)
	}
	defer r.Body.Close()

	// Extract headers
	headers := make(map[string]string)
	for key, values := range r.Header {
		if len(values) > 0 {
			headers[key] = values[0]
		}
	}

	// Extract query parameters
	queryParams := make(map[string]string)
	for key, values := range r.URL.Query() {
		if len(values) > 0 {
			queryParams[key] = values[0]
		}
	}

	return &events.APIGatewayProxyRequest{
		Resource:              r.URL.Path,
		Path:                  r.URL.Path,
		HTTPMethod:            r.Method,
		Headers:               headers,
		QueryStringParameters: queryParams,
		Body:                  string(body),
		IsBase64Encoded:       false,
	}, nil
}

// convertAPIGatewayResponseToHTTP converts APIGatewayProxyResponse to HTTP response
func convertAPIGatewayResponseToHTTP(w http.ResponseWriter, response events.APIGatewayProxyResponse) {
	// Set headers
	for key, value := range response.Headers {
		w.Header().Set(key, value)
	}

	// Set status code
	w.WriteHeader(response.StatusCode)

	// Write body
	if response.Body != "" {
		_, _ = w.Write([]byte(response.Body))
	}
}

// ServeHTTP implements http.Handler
func (s *LocalServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Log the incoming request
	s.logger.Info("Incoming request",
		"method", r.Method,
		"path", r.URL.Path,
		"remote_addr", r.RemoteAddr,
	)

	// Handle CORS preflight
	if r.Method == "OPTIONS" {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Correlation-ID")
		w.WriteHeader(http.StatusOK)
		return
	}

	// Convert HTTP request to API Gateway format
	apiGatewayReq, err := convertHTTPToAPIGatewayRequest(r)
	if err != nil {
		s.logger.Error("Failed to convert request", "error", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// Call the Lambda handler
	response, err := s.handler.handleRequest(ctx, s.logger, apiGatewayReq)
	if err != nil {
		s.logger.Error("Handler error", "error", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// Convert API Gateway response to HTTP
	convertAPIGatewayResponseToHTTP(w, response)
}

// healthHandler provides a simple health check endpoint
func (s *LocalServer) healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "healthy",
		"service": "nutrits-api-server",
	})
}

func main() {
	ctx := context.Background()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	env := os.Getenv("ENVIRONMENT")
	if env == "" {
		env = "development"
	}

	logger.Info("Starting local development server",
		"port", port,
		"environment", env,
	)

	// Create local server
	server, err := NewLocalServer(ctx, logger)
	if err != nil {
		logger.Error("Failed to create server", "error", err)
		os.Exit(1)
	}

	// Set up HTTP routes
	mux := http.NewServeMux()
	mux.HandleFunc("/health", server.healthHandler)
	mux.Handle("/", server)

	// Start HTTP server
	addr := fmt.Sprintf("0.0.0.0:%s", port)
	logger.Info("Server listening", "address", addr)

	if err := http.ListenAndServe(addr, mux); err != nil {
		logger.Error("Server failed", "error", err)
		os.Exit(1)
	}
}
