// Package main implements a USDA MCP bridge Lambda function.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/aws/aws-lambda-go/lambda"
)

var (
	// ErrUSDAAPIKeyNotSet indicates the USDA API key environment variable is not configured.
	ErrUSDAAPIKeyNotSet = errors.New("USDA_API_KEY not set")
	// ErrInvalidRequest indicates the request is malformed.
	ErrInvalidRequest = errors.New("invalid request")
)

const (
	// USDABaseURL is the base URL for USDA Food Data Central API.
	USDABaseURL = "https://api.nal.usda.gov/fdc/v1"
	// DefaultPageSize is the default number of search results to return.
	DefaultPageSize = 10
	// MaxPageSize is the maximum number of search results to return.
	MaxPageSize = 50
)

// USDASearchRequest represents a search request to USDA API.
type USDASearchRequest struct {
	Query    string `json:"query"`
	PageSize int    `json:"pageSize,omitempty"`
}

// USDASearchResponse represents a search response from USDA API.
type USDASearchResponse struct {
	Foods []struct {
		FdcID       int    `json:"fdcId"`
		Description string `json:"description"`
		DataType    string `json:"dataType"`
	} `json:"foods"`
}

// USDAFoodResponse represents a food detail response from USDA API.
type USDAFoodResponse struct {
	FdcID         int    `json:"fdcId"`
	Description   string `json:"description"`
	FoodNutrients []struct {
		Nutrient struct {
			Name     string `json:"name"`
			UnitName string `json:"unitName"`
		} `json:"nutrient"`
		Amount float64 `json:"amount"`
	} `json:"foodNutrients"`
}

// LambdaRequest represents the incoming Lambda request from Bedrock Agent.
type LambdaRequest struct {
	HTTPMethod string            `json:"httpMethod"`
	Path       string            `json:"path"`
	Headers    map[string]string `json:"headers"`
	Body       string            `json:"body"`
}

// LambdaResponse represents the Lambda response to Bedrock Agent.
type LambdaResponse struct {
	StatusCode int               `json:"statusCode"`
	Headers    map[string]string `json:"headers"`
	Body       string            `json:"body"`
}

// validateConfig checks that all required environment variables are set.
func validateConfig(ctx context.Context, logger *slog.Logger) error {
	apiKey := os.Getenv("USDA_API_KEY")
	if apiKey == "" {
		logger.Error("USDA API key not set")
		return ErrUSDAAPIKeyNotSet
	}

	logger.Info("USDA MCP configuration validated successfully")
	return nil
}

// searchFoods searches for foods in the USDA database.
func searchFoods(ctx context.Context, logger *slog.Logger, req USDASearchRequest) (*USDASearchResponse, error) {
	apiKey := os.Getenv("USDA_API_KEY")
	
	if req.PageSize == 0 {
		req.PageSize = DefaultPageSize
	}
	if req.PageSize > MaxPageSize {
		req.PageSize = MaxPageSize
	}

	searchURL := fmt.Sprintf("%s/foods/search?api_key=%s&query=%s&pageSize=%d", 
		USDABaseURL, apiKey, req.Query, req.PageSize)

	logger.Info("Searching USDA database", "query", req.Query, "pageSize", req.PageSize)

	httpReq, err := http.NewRequestWithContext(ctx, "GET", searchURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		logger.Error("USDA API error", "status", resp.StatusCode, "body", string(body))
		return nil, fmt.Errorf("USDA API returned status %d", resp.StatusCode)
	}

	var searchResp USDASearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&searchResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	logger.Info("USDA search completed", "results_count", len(searchResp.Foods))
	return &searchResp, nil
}

// getFoodDetails gets detailed nutrition information for a specific food.
func getFoodDetails(ctx context.Context, logger *slog.Logger, fdcID int) (*USDAFoodResponse, error) {
	apiKey := os.Getenv("USDA_API_KEY")
	
	detailURL := fmt.Sprintf("%s/food/%d?api_key=%s", USDABaseURL, fdcID, apiKey)

	logger.Info("Getting food details", "fdcId", fdcID)

	httpReq, err := http.NewRequestWithContext(ctx, "GET", detailURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		logger.Error("USDA API error", "status", resp.StatusCode, "body", string(body))
		return nil, fmt.Errorf("USDA API returned status %d", resp.StatusCode)
	}

	var foodResp USDAFoodResponse
	if err := json.NewDecoder(resp.Body).Decode(&foodResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	logger.Info("USDA food details retrieved", "fdcId", fdcID, "nutrients_count", len(foodResp.FoodNutrients))
	return &foodResp, nil
}

// handleRequest processes the incoming request from Bedrock Agent.
func handleRequest(ctx context.Context, logger *slog.Logger, request LambdaRequest) (LambdaResponse, error) {
	logger.Info("Processing USDA MCP request", "method", request.HTTPMethod, "path", request.Path)

	if err := validateConfig(ctx, logger); err != nil {
		return LambdaResponse{
			StatusCode: http.StatusInternalServerError,
			Headers:    map[string]string{"Content-Type": "application/json"},
			Body:       `{"error": "Configuration error"}`,
		}, nil
	}

	switch request.Path {
	case "/search":
		if request.HTTPMethod != "POST" {
			return LambdaResponse{
				StatusCode: http.StatusMethodNotAllowed,
				Headers:    map[string]string{"Content-Type": "application/json"},
				Body:       `{"error": "Method not allowed"}`,
			}, nil
		}

		var searchReq USDASearchRequest
		if err := json.Unmarshal([]byte(request.Body), &searchReq); err != nil {
			logger.Error("Failed to unmarshal search request", "error", err)
			return LambdaResponse{
				StatusCode: http.StatusBadRequest,
				Headers:    map[string]string{"Content-Type": "application/json"},
				Body:       `{"error": "Invalid request body"}`,
			}, nil
		}

		if searchReq.Query == "" {
			return LambdaResponse{
				StatusCode: http.StatusBadRequest,
				Headers:    map[string]string{"Content-Type": "application/json"},
				Body:       `{"error": "Query is required"}`,
			}, nil
		}

		searchResp, err := searchFoods(ctx, logger, searchReq)
		if err != nil {
			logger.Error("Failed to search foods", "error", err)
			return LambdaResponse{
				StatusCode: http.StatusInternalServerError,
				Headers:    map[string]string{"Content-Type": "application/json"},
				Body:       `{"error": "Failed to search foods"}`,
			}, nil
		}

		body, _ := json.Marshal(searchResp)
		return LambdaResponse{
			StatusCode: http.StatusOK,
			Headers:    map[string]string{"Content-Type": "application/json"},
			Body:       string(body),
		}, nil

	case "/food":
		// Extract fdcId from query parameters or path
		fdcIDStr := request.Headers["fdcId"]
		if fdcIDStr == "" {
			// Try to extract from path like /food/{fdcId}
			if len(request.Path) > 6 && request.Path[:6] == "/food/" {
				fdcIDStr = request.Path[6:]
			}
		}

		if fdcIDStr == "" {
			return LambdaResponse{
				StatusCode: http.StatusBadRequest,
				Headers:    map[string]string{"Content-Type": "application/json"},
				Body:       `{"error": "fdcId is required"}`,
			}, nil
		}

		fdcID, err := strconv.Atoi(fdcIDStr)
		if err != nil {
			return LambdaResponse{
				StatusCode: http.StatusBadRequest,
				Headers:    map[string]string{"Content-Type": "application/json"},
				Body:       `{"error": "Invalid fdcId"}`,
			}, nil
		}

		foodResp, err := getFoodDetails(ctx, logger, fdcID)
		if err != nil {
			logger.Error("Failed to get food details", "error", err)
			return LambdaResponse{
				StatusCode: http.StatusInternalServerError,
				Headers:    map[string]string{"Content-Type": "application/json"},
				Body:       `{"error": "Failed to get food details"}`,
			}, nil
		}

		body, _ := json.Marshal(foodResp)
		return LambdaResponse{
			StatusCode: http.StatusOK,
			Headers:    map[string]string{"Content-Type": "application/json"},
			Body:       string(body),
		}, nil

	default:
		return LambdaResponse{
			StatusCode: http.StatusNotFound,
			Headers:    map[string]string{"Content-Type": "application/json"},
			Body:       `{"error": "Not found"}`,
		}, nil
	}
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	lambda.Start(func(ctx context.Context, request LambdaRequest) (LambdaResponse, error) {
		return handleRequest(ctx, logger, request)
	})
}