// Package main implements a USDA MCP bridge Lambda function.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/aws/aws-lambda-go/lambda"
)

// ErrUSDAAPIKeyNotSet indicates the USDA API key environment variable is not configured.
var ErrUSDAAPIKeyNotSet = errors.New("USDA_API_KEY not set")

const (
	// USDABaseURL is the base URL for USDA Food Data Central API.
	USDABaseURL = "https://api.nal.usda.gov/fdc/v1"
	// DefaultPageSize is the default number of search results to return.
	DefaultPageSize = 10
	// MaxPageSize is the maximum number of search results to return.
	MaxPageSize = 50
)

// BedrockAgentRequest represents the incoming request from Bedrock Agent.
type BedrockAgentRequest struct {
	MessageVersion string                            `json:"messageVersion"`
	InputText      string                            `json:"inputText"`
	SessionID      string                            `json:"sessionId"`
	ActionGroup    string                            `json:"actionGroup"`
	APIPath        string                            `json:"apiPath"`
	HTTPMethod     string                            `json:"httpMethod"`
	Parameters     []BedrockParameter                `json:"parameters"`
	RequestBody    map[string]map[string]interface{} `json:"requestBody"`
}

// BedrockParameter represents a parameter in the Bedrock Agent request.
type BedrockParameter struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Value string `json:"value"`
}

// BedrockAgentResponse represents the Lambda response to Bedrock Agent.
type BedrockAgentResponse struct {
	MessageVersion string                 `json:"messageVersion"`
	Response       BedrockResponseDetails `json:"response"`
}

// BedrockResponseDetails contains the response details.
type BedrockResponseDetails struct {
	ActionGroup    string                            `json:"actionGroup"`
	APIPath        string                            `json:"apiPath"`
	HTTPMethod     string                            `json:"httpMethod"`
	HTTPStatusCode int                               `json:"httpStatusCode"`
	ResponseBody   map[string]BedrockResponseContent `json:"responseBody"`
}

// BedrockResponseContent contains the actual response body.
type BedrockResponseContent struct {
	Body string `json:"body"`
}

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

// validateConfig checks that all required environment variables are set.
func validateConfig(logger *slog.Logger) error {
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

	// Use query parameters without API key (key goes in header)
	searchURL := fmt.Sprintf("%s/foods/search?query=%s&pageSize=%d",
		USDABaseURL, url.QueryEscape(req.Query), req.PageSize)

	logger.Info("Searching USDA database", "query", req.Query, "pageSize", req.PageSize)

	httpReq, err := http.NewRequestWithContext(ctx, "GET", searchURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Use X-Api-Key header instead of query parameter for security
	httpReq.Header.Set("X-Api-Key", apiKey)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		// Don't log full body to avoid leaking sensitive information
		logger.Error("USDA API error", "status", resp.StatusCode)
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

	// URL without API key (key goes in header)
	detailURL := fmt.Sprintf("%s/food/%d", USDABaseURL, fdcID)

	logger.Info("Getting food details", "fdcId", fdcID)

	httpReq, err := http.NewRequestWithContext(ctx, "GET", detailURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Use X-Api-Key header instead of query parameter for security
	httpReq.Header.Set("X-Api-Key", apiKey)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		// Don't log full body to avoid leaking sensitive information
		logger.Error("USDA API error", "status", resp.StatusCode)
		return nil, fmt.Errorf("USDA API returned status %d", resp.StatusCode)
	}

	var foodResp USDAFoodResponse
	if err := json.NewDecoder(resp.Body).Decode(&foodResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	logger.Info("USDA food details retrieved", "fdcId", fdcID, "nutrients_count", len(foodResp.FoodNutrients))
	return &foodResp, nil
}

// createResponse creates a Bedrock Agent response.
func createResponse(request BedrockAgentRequest, statusCode int, body string) BedrockAgentResponse {
	return BedrockAgentResponse{
		MessageVersion: "1.0",
		Response: BedrockResponseDetails{
			ActionGroup:    request.ActionGroup,
			APIPath:        request.APIPath,
			HTTPMethod:     request.HTTPMethod,
			HTTPStatusCode: statusCode,
			ResponseBody: map[string]BedrockResponseContent{
				"application/json": {
					Body: body,
				},
			},
		},
	}
}

// handleRequest processes the incoming request from Bedrock Agent.
func handleRequest(ctx context.Context, logger *slog.Logger, request BedrockAgentRequest) (BedrockAgentResponse, error) {
	logger.Info("Processing USDA MCP request",
		"method", request.HTTPMethod,
		"apiPath", request.APIPath,
		"actionGroup", request.ActionGroup)

	if err := validateConfig(logger); err != nil {
		return createResponse(request, http.StatusInternalServerError, `{"error": "Configuration error"}`), nil
	}

	switch request.APIPath {
	case "/search":
		// Extract request body - Bedrock sends parameters in different formats depending on version
		var searchReq USDASearchRequest

		// Try multiple request body formats that Bedrock might send
		// Format 1: content.application/json.properties (array)
		if content, ok := request.RequestBody["content"]; ok {
			if appJSON, ok := content["application/json"]; ok {
				if appJSONMap, ok := appJSON.(map[string]interface{}); ok {
					if properties, ok := appJSONMap["properties"].([]interface{}); ok {
						for _, p := range properties {
							if paramMap, ok := p.(map[string]interface{}); ok {
								name, _ := paramMap["name"].(string)
								value := paramMap["value"]

								switch name {
								case "query":
									if queryStr, ok := value.(string); ok {
										searchReq.Query = queryStr
									}
								case "pageSize":
									// Handle both string and numeric pageSize
									switch v := value.(type) {
									case string:
										if size, err := strconv.Atoi(v); err == nil {
											searchReq.PageSize = size
										}
									case float64:
										searchReq.PageSize = int(v)
									case int:
										searchReq.PageSize = v
									}
								}
							}
						}
					}
				}
			}
		}

		// Format 2: Content.application/json (array) - try this if Format 1 didn't work
		if searchReq.Query == "" {
			if content, ok := request.RequestBody["Content"]; ok {
				if appJSON, ok := content["application/json"]; ok {
					if params, ok := appJSON.([]interface{}); ok {
						for _, p := range params {
							if paramMap, ok := p.(map[string]interface{}); ok {
								name, _ := paramMap["Name"].(string)
								value := paramMap["Value"]

								switch name {
								case "query":
									if queryStr, ok := value.(string); ok {
										searchReq.Query = queryStr
									}
								case "pageSize":
									switch v := value.(type) {
									case string:
										if size, err := strconv.Atoi(v); err == nil {
											searchReq.PageSize = size
										}
									case float64:
										searchReq.PageSize = int(v)
									case int:
										searchReq.PageSize = v
									}
								}
							}
						}
					}
				}
			}
		}

		if searchReq.Query == "" {
			logger.Warn("Query parameter not found in request", "requestBody", request.RequestBody)
			return createResponse(request, http.StatusBadRequest, `{"error": "Query is required"}`), nil
		}

		searchResp, err := searchFoods(ctx, logger, searchReq)
		if err != nil {
			logger.Error("Failed to search foods", "error", err)
			return createResponse(request, http.StatusInternalServerError, `{"error": "Failed to search foods"}`), nil
		}

		body, _ := json.Marshal(searchResp)
		return createResponse(request, http.StatusOK, string(body)), nil

	case "/food":
		// Extract fdcId from parameters
		var fdcIDStr string
		for _, param := range request.Parameters {
			if param.Name == "fdcId" {
				fdcIDStr = param.Value
				break
			}
		}

		if fdcIDStr == "" {
			return createResponse(request, http.StatusBadRequest, `{"error": "fdcId is required"}`), nil
		}

		fdcID, err := strconv.Atoi(fdcIDStr)
		if err != nil {
			return createResponse(request, http.StatusBadRequest, `{"error": "Invalid fdcId"}`), nil
		}

		foodResp, err := getFoodDetails(ctx, logger, fdcID)
		if err != nil {
			logger.Error("Failed to get food details", "error", err)
			return createResponse(request, http.StatusInternalServerError, `{"error": "Failed to get food details"}`), nil
		}

		body, _ := json.Marshal(foodResp)
		return createResponse(request, http.StatusOK, string(body)), nil

	default:
		return createResponse(request, http.StatusNotFound, `{"error": "Not found"}`), nil
	}
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	lambda.Start(func(ctx context.Context, request BedrockAgentRequest) (BedrockAgentResponse, error) {
		return handleRequest(ctx, logger, request)
	})
}
