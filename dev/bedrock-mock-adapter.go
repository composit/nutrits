// Package main provides mock adapter for Bedrock in local development.
//
// INSTRUCTIONS FOR USE:
// To enable mock Bedrock support in local development, you need to modify server/bedrock.go
// to check for BEDROCK_MOCK_URL and call HTTP instead of AWS SDK when in development mode.
//
// This file shows the approach. You can either:
// 1. Copy the invokeNutritionAgentHTTP function to server/bedrock.go
// 2. Modify invokeNutritionAgent to check BEDROCK_MOCK_URL and call the HTTP version
//
// Example modification in bedrock.go:
/*
func (h *Handler) invokeNutritionAgent(ctx context.Context, logger *slog.Logger, prompt string) (string, error) {
	// Check if we should use mock HTTP endpoint
	if mockURL := os.Getenv("BEDROCK_MOCK_URL"); mockURL != "" {
		return h.invokeNutritionAgentHTTP(ctx, logger, prompt, mockURL)
	}

	// Otherwise use real AWS Bedrock (existing code)
	// ... existing implementation ...
}
*/

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
)

// MockBedrockRequest represents the request to the mock Bedrock service
type MockBedrockRequest struct {
	Prompt string `json:"prompt"`
}

// MockBedrockResponse represents the response from the mock Bedrock service
type MockBedrockResponse struct {
	Response   string `json:"response"`
	StopReason string `json:"stopReason"`
}

// invokeNutritionAgentHTTP calls the mock Bedrock HTTP service
func (h *Handler) invokeNutritionAgentHTTP(ctx context.Context, logger *slog.Logger, prompt string, mockURL string) (string, error) {
	logger.Info("Calling mock Bedrock service", "url", mockURL)

	// Prepare request
	reqBody := MockBedrockRequest{
		Prompt: prompt,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	// Create HTTP request
	req, err := http.NewRequestWithContext(ctx, "POST", mockURL+"/invoke-agent", bytes.NewBuffer(jsonData))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	// Send request
	client := &http.Client{
		Timeout: 30 * time.Second,
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	// Read response
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("mock service returned status %d: %s", resp.StatusCode, string(body))
	}

	// Parse response
	var mockResp MockBedrockResponse
	if err := json.Unmarshal(body, &mockResp); err != nil {
		return "", fmt.Errorf("failed to unmarshal response: %w", err)
	}

	logger.Info("Mock Bedrock response received", "length", len(mockResp.Response))

	return mockResp.Response, nil
}

// ALTERNATIVE APPROACH: Complete replacement of invokeNutritionAgent
// Copy this to bedrock.go and replace the existing function
/*
func (h *Handler) invokeNutritionAgent(ctx context.Context, logger *slog.Logger, prompt string) (string, error) {
	// Check if we should use mock HTTP endpoint
	if mockURL := os.Getenv("BEDROCK_MOCK_URL"); mockURL != "" {
		logger.Info("Using mock Bedrock service", "url", mockURL)

		// Prepare request
		reqBody := map[string]string{"prompt": prompt}
		jsonData, err := json.Marshal(reqBody)
		if err != nil {
			return "", fmt.Errorf("failed to marshal request: %w", err)
		}

		// Create HTTP request
		req, err := http.NewRequestWithContext(ctx, "POST", mockURL+"/invoke-agent", bytes.NewBuffer(jsonData))
		if err != nil {
			return "", fmt.Errorf("failed to create request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")

		// Send request
		client := &http.Client{Timeout: 30 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			return "", fmt.Errorf("failed to send request: %w", err)
		}
		defer resp.Body.Close()

		// Read response
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return "", fmt.Errorf("failed to read response: %w", err)
		}

		if resp.StatusCode != http.StatusOK {
			return "", fmt.Errorf("mock service returned status %d: %s", resp.StatusCode, string(body))
		}

		// Parse response
		var mockResp struct {
			Response   string `json:"response"`
			StopReason string `json:"stopReason"`
		}
		if err := json.Unmarshal(body, &mockResp); err != nil {
			return "", fmt.Errorf("failed to unmarshal response: %w", err)
		}

		return mockResp.Response, nil
	}

	// Use real AWS Bedrock (existing code below)
	logger.Info("Invoking Bedrock inline agent")

	// Get account ID
	accountID := os.Getenv("AWS_ACCOUNT_ID")
	if accountID == "" {
		return "", fmt.Errorf("AWS_ACCOUNT_ID environment variable not set")
	}

	// ... rest of existing Bedrock implementation ...
}
*/
