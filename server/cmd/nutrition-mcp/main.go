// Package main is the nutrition-mcp Lambda: a Bedrock action group executor
// that exposes lookupByBarcode and searchByName tools backed by a multi-provider
// router with DynamoDB caching.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"

	"github.com/mr_mattr/nutrits/server/internal/nutrition"
	"github.com/mr_mattr/nutrits/server/internal/nutrition/providers/fatsecret"
	"github.com/mr_mattr/nutrits/server/internal/nutrition/providers/off"
	"github.com/mr_mattr/nutrits/server/internal/nutrition/providers/usda"
)

// bedrockRequest is the shape Bedrock sends to action-group Lambdas.
type bedrockRequest struct {
	MessageVersion string                    `json:"messageVersion"`
	ActionGroup    string                    `json:"actionGroup"`
	APIPath        string                    `json:"apiPath"`
	HTTPMethod     string                    `json:"httpMethod"`
	Parameters     []bedrockParam            `json:"parameters"`
	RequestBody    map[string]map[string]any `json:"requestBody"`
	SessionID      string                    `json:"sessionId"`
}

type bedrockParam struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Value string `json:"value"`
}

type bedrockResponse struct {
	MessageVersion string                 `json:"messageVersion"`
	Response       bedrockResponseDetails `json:"response"`
}

type bedrockResponseDetails struct {
	ActionGroup    string                            `json:"actionGroup"`
	APIPath        string                            `json:"apiPath"`
	HTTPMethod     string                            `json:"httpMethod"`
	HTTPStatusCode int                               `json:"httpStatusCode"`
	ResponseBody   map[string]bedrockResponseContent `json:"responseBody"`
}

type bedrockResponseContent struct {
	Body string `json:"body"`
}

// handler holds the wired dependencies.
type handler struct {
	router *nutrition.Router
	cache  *nutrition.Cache
	logger *slog.Logger
}

func (h *handler) handle(ctx context.Context, req bedrockRequest) (bedrockResponse, error) {
	switch req.APIPath {
	case "/barcode":
		return h.barcode(ctx, req)
	case "/search":
		return h.search(ctx, req)
	default:
		return makeResp(req, http.StatusNotFound, `{"error":"not found"}`), nil
	}
}

func (h *handler) barcode(ctx context.Context, req bedrockRequest) (bedrockResponse, error) {
	barcode := extractStringParam(req, "barcode")
	if barcode == "" {
		return makeResp(req, http.StatusBadRequest, `{"error":"barcode required"}`), nil
	}
	h.logger.Info("nutrition barcode lookup", "barcode", barcode)
	if h.cache != nil {
		if cached, ok, err := h.cache.GetBarcode(ctx, h.logger, barcode); err != nil {
			h.logger.Warn("nutrition cache get failed; falling through to router", "key_kind", "barcode", "error", err)
		} else if ok {
			body, _ := json.Marshal(cached)
			return makeResp(req, http.StatusOK, string(body)), nil
		}
	}
	resp, err := h.router.LookupByBarcode(ctx, h.logger, barcode)
	if err != nil {
		h.logger.Error("nutrition: barcode router error", "error", err)
		return makeResp(req, http.StatusInternalServerError, `{"error":"internal"}`), nil
	}
	if h.cache != nil {
		_ = h.cache.PutBarcode(ctx, h.logger, barcode, resp, 30*24*time.Hour)
	}
	body, _ := json.Marshal(resp)
	return makeResp(req, http.StatusOK, string(body)), nil
}

func (h *handler) search(ctx context.Context, req bedrockRequest) (bedrockResponse, error) {
	query := extractStringParam(req, "query")
	if query == "" {
		return makeResp(req, http.StatusBadRequest, `{"error":"query required"}`), nil
	}
	hint := nutrition.Hint(extractStringParam(req, "hint"))
	max := extractIntParam(req, "maxResults", 3)
	h.logger.Info("nutrition name search", "query", query, "hint", string(hint), "max_results", max)
	if h.cache != nil {
		if cached, ok, err := h.cache.GetSearch(ctx, h.logger, query, hint); err != nil {
			h.logger.Warn("nutrition cache get failed; falling through to router", "key_kind", "search", "error", err)
		} else if ok {
			body, _ := json.Marshal(cached)
			return makeResp(req, http.StatusOK, string(body)), nil
		}
	}
	resp, err := h.router.SearchByName(ctx, h.logger, query, hint, max)
	if err != nil {
		h.logger.Error("nutrition: search router error", "error", err)
		return makeResp(req, http.StatusInternalServerError, `{"error":"internal"}`), nil
	}
	if h.cache != nil {
		_ = h.cache.PutSearch(ctx, h.logger, query, hint, resp, 7*24*time.Hour)
	}
	body, _ := json.Marshal(resp)
	return makeResp(req, http.StatusOK, string(body)), nil
}

func makeResp(req bedrockRequest, status int, body string) bedrockResponse {
	return bedrockResponse{
		MessageVersion: "1.0",
		Response: bedrockResponseDetails{
			ActionGroup:    req.ActionGroup,
			APIPath:        req.APIPath,
			HTTPMethod:     req.HTTPMethod,
			HTTPStatusCode: status,
			ResponseBody:   map[string]bedrockResponseContent{"application/json": {Body: body}},
		},
	}
}

// extractStringParam handles two Bedrock body shapes:
//
//  1. Lowercase "content" key with "properties" array: each element has
//     "name" and "value" fields (lowercase).
//
//  2. PascalCase "Content" key with an array directly under the content-type:
//     each element has "Name" and "Value" fields (uppercase first letter).
//
// It also falls back to top-level Parameters if neither body format yields a value.
func extractStringParam(req bedrockRequest, name string) string {
	// Format 1: content["application/json"]["properties"] = [{name, value}]
	if v := propertyValue(req.RequestBody, name); v != nil {
		if s, ok := v.(string); ok {
			return s
		}
	}

	// Format 2: Content["application/json"] = [{Name, Value}] (PascalCase)
	if content, ok := req.RequestBody["Content"]; ok {
		for _, raw := range content {
			if params, ok := raw.([]any); ok {
				for _, p := range params {
					if pm, ok := p.(map[string]any); ok {
						if n, _ := pm["Name"].(string); n == name {
							if s, ok := pm["Value"].(string); ok {
								return s
							}
						}
					}
				}
			}
		}
	}

	// Fallback: top-level Parameters list.
	for _, p := range req.Parameters {
		if p.Name == name {
			return p.Value
		}
	}
	return ""
}

func extractIntParam(req bedrockRequest, name string, def int) int {
	// Format 1: lowercase "content" with "properties" array.
	if v := propertyValue(req.RequestBody, name); v != nil {
		switch x := v.(type) {
		case float64:
			return int(x)
		case int:
			return x
		}
	}

	// Format 2: PascalCase "Content" with [{Name, Value}] array.
	if content, ok := req.RequestBody["Content"]; ok {
		for _, raw := range content {
			if params, ok := raw.([]any); ok {
				for _, p := range params {
					if pm, ok := p.(map[string]any); ok {
						if n, _ := pm["Name"].(string); n == name {
							switch x := pm["Value"].(type) {
							case float64:
								return int(x)
							case int:
								return x
							case string:
								var i int
								if _, err := fmt.Sscanf(x, "%d", &i); err == nil {
									return i
								}
							}
						}
					}
				}
			}
		}
	}

	// Fallback: top-level Parameters list.
	for _, p := range req.Parameters {
		if p.Name == name {
			var i int
			if _, err := fmt.Sscanf(p.Value, "%d", &i); err == nil {
				return i
			}
		}
	}
	return def
}

// propertyValue searches the lowercase "content" format for a named property.
//
// The real Bedrock shape is requestBody.content["application/json"].properties,
// i.e. body = {"content": {"application/json": {"properties": [{name,value}]}}}.
// We must traverse the content wrapper and the content-type level to reach
// properties (matching the proven-working usda-mcp Format 1).
func propertyValue(body map[string]map[string]any, name string) any {
	for _, contentTypes := range body {
		for _, appJSON := range contentTypes {
			appMap, ok := appJSON.(map[string]any)
			if !ok {
				continue
			}
			props, ok := appMap["properties"].([]any)
			if !ok {
				continue
			}
			for _, p := range props {
				if pm, ok := p.(map[string]any); ok {
					if n, _ := pm["name"].(string); n == name {
						return pm["value"]
					}
				}
			}
		}
	}
	return nil
}

// --- main / wiring ------------------------------------------------------------

func main() {
	ctx := context.Background()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	h, err := buildHandler(ctx, logger)
	if err != nil {
		logger.Error("nutrition-mcp: failed to initialize", "error", err)
		os.Exit(1)
	}
	lambda.Start(func(ctx context.Context, req bedrockRequest) (bedrockResponse, error) {
		return h.handle(ctx, req)
	})
}

func buildHandler(ctx context.Context, logger *slog.Logger) (*handler, error) {
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("aws config: %w", err)
	}

	usdaKey := os.Getenv("USDA_API_KEY")
	if usdaKey == "" {
		return nil, errors.New("USDA_API_KEY not set")
	}

	fsClientID, fsClientSecret, err := loadFSSecret(ctx, awsCfg, os.Getenv("FS_SECRET_ARN"))
	if err != nil {
		return nil, fmt.Errorf("fatsecret secret: %w", err)
	}

	apiBase := fatsecret.DefaultAPIBaseURL
	oauthBase := fatsecret.DefaultOAuthBaseURL
	if mock := os.Getenv("FS_MOCK_URL"); mock != "" {
		apiBase, oauthBase = mock, mock
	}

	router := nutrition.NewRouter(nutrition.RouterConfig{
		USDA: usda.NewClient(usda.Config{APIKey: usdaKey}),
		OFF:  off.NewClient(off.Config{Contact: os.Getenv("OFF_CONTACT")}),
		FS:   fatsecret.NewClient(fatsecret.Config{ClientID: fsClientID, ClientSecret: fsClientSecret, APIBaseURL: apiBase, OAuthBaseURL: oauthBase}),
	})

	var cache *nutrition.Cache
	if tbl := os.Getenv("NUTRITION_CACHE_TABLE"); tbl != "" {
		cache = nutrition.NewCache(dynamodb.NewFromConfig(awsCfg), tbl)
	}

	return &handler{router: router, cache: cache, logger: logger}, nil
}

func loadFSSecret(ctx context.Context, awsCfg aws.Config, arn string) (string, string, error) {
	// Allow plain env vars for local dev (and tests).
	if cid := os.Getenv("FS_CLIENT_ID"); cid != "" {
		return cid, os.Getenv("FS_CLIENT_SECRET"), nil
	}
	if arn == "" {
		return "", "", errors.New("FS_SECRET_ARN not set and no FS_CLIENT_ID env var")
	}
	sm := secretsmanager.NewFromConfig(awsCfg)
	out, err := sm.GetSecretValue(ctx, &secretsmanager.GetSecretValueInput{SecretId: &arn})
	if err != nil {
		return "", "", err
	}
	if out.SecretString == nil {
		return "", "", errors.New("empty secret")
	}
	var s struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
	}
	if err := json.Unmarshal([]byte(*out.SecretString), &s); err != nil {
		return "", "", err
	}
	if s.ClientID == "" || s.ClientSecret == "" {
		return "", "", errors.New("missing client_id or client_secret in secret payload")
	}
	return s.ClientID, s.ClientSecret, nil
}
