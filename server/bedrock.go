// bedrock.go contains AWS Bedrock agent integration for nutrition analysis.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/bedrockagentruntime"
	"github.com/aws/aws-sdk-go-v2/service/bedrockagentruntime/types"
)

// invokeNutritionAgent invokes the Bedrock inline agent for nutrition analysis.
func (h *Handler) invokeNutritionAgent(ctx context.Context, logger *slog.Logger, prompt string) (string, error) {
	if mockURL := os.Getenv("BEDROCK_MOCK_URL"); mockURL != "" {
		return h.invokeNutritionAgentHTTP(ctx, logger, prompt, mockURL)
	}

	logger.Info("Invoking inline nutrition agent for analysis")

	// Use the cross-region inference profile for inline agents
	// Keep the full model ID (e.g., us.anthropic.claude-sonnet-4-5-20250929-v1:0)
	modelID := os.Getenv("BEDROCK_MODEL_ID")

	logger.Info("Using model ID for inline agent", "model_id", modelID)

	agentInstruction := os.Getenv("AGENT_INSTRUCTION")
	if agentInstruction == "" {
		agentInstruction = "You are a nutrition analysis agent with access to the USDA Food Data Central database. Analyze meal descriptions and provide accurate nutritional information using the available tools."
	}

	// Define the action group for USDA nutrition lookup
	actionGroups := []types.AgentActionGroup{
		{
			ActionGroupName: stringPtr("USDANutritionTools"),
			Description:     stringPtr("Tools for accessing USDA Food Data Central nutrition data"),
			ActionGroupExecutor: &types.ActionGroupExecutorMemberLambda{
				Value: "arn:aws:lambda:" + os.Getenv("AWS_REGION") + ":" + os.Getenv("AWS_ACCOUNT_ID") + ":function:" + os.Getenv("PROJECT_NAME") + "-usda-nutrition-mcp",
			},
			ApiSchema: &types.APISchemaMemberPayload{
				Value: getUSDAActionSchema(),
			},
		},
	}

	// Create knowledge bases if needed (empty for now)
	knowledgeBases := []types.KnowledgeBase{}

	// Invoke the inline agent
	input := &bedrockagentruntime.InvokeInlineAgentInput{
		FoundationModel: &modelID,
		Instruction:     &agentInstruction,
		ActionGroups:    actionGroups,
		KnowledgeBases:  knowledgeBases,
		InputText:       &prompt,
		SessionId:       stringPtr("nutrition-session-" + time.Now().Format("20060102150405")),
		EnableTrace:     boolPtr(true),
	}

	logger.Info("Invoking inline agent with configuration",
		"model_id", modelID,
		"action_group_count", len(actionGroups),
		"session_id", *input.SessionId)

	resp, err := h.bedrockAgentClient.InvokeInlineAgent(ctx, input)
	if err != nil {
		logger.Error("Failed to invoke inline agent",
			"error", err,
			"model_id", modelID)
		return "", fmt.Errorf("failed to invoke inline agent: %w", err)
	}

	// Process the response stream
	var responseText strings.Builder
	eventCount := 0
	chunkCount := 0

	stream := resp.GetStream()
	logger.Info("Stream obtained, processing events")

	for {
		event, ok := <-stream.Events()
		if !ok {
			// Check for stream error
			if err := stream.Err(); err != nil {
				logger.Error("Stream error occurred",
					"error", err)
				return "", fmt.Errorf("stream error: %w", err)
			}
			logger.Info("Event stream closed", "total_events", eventCount, "chunks_received", chunkCount)
			break
		}
		eventCount++

		switch v := event.(type) {
		case *types.InlineAgentResponseStreamMemberChunk:
			chunkCount++
			if v.Value.Bytes != nil {
				logger.Info("Received chunk", "chunk_number", chunkCount, "bytes_length", len(v.Value.Bytes), "content", string(v.Value.Bytes))
				responseText.Write(v.Value.Bytes)
			} else {
				logger.Warn("Received chunk with nil bytes", "chunk_number", chunkCount)
			}
		case *types.InlineAgentResponseStreamMemberTrace:
			// Log detailed trace information
			traceJSON, _ := json.Marshal(v.Value)
			logger.Info("Agent trace event", "msg", string(traceJSON))
		case *types.InlineAgentResponseStreamMemberReturnControl:
			logger.Info("Agent return control event", "invocation_id", v.Value.InvocationId)
		case *types.InlineAgentResponseStreamMemberFiles:
			logger.Info("Agent files event")
		default:
			logger.Info("Unknown response event type", "type", fmt.Sprintf("%T", v))
		}
	}

	result := responseText.String()
	if result == "" {
		logger.Error("Received empty response from inline agent")
		return "", errors.New("inline agent returned empty response")
	}

	logger.Info("Inline agent response received successfully")
	return result, nil
}

// invokeNutritionAgentHTTP invokes a mock nutrition agent via HTTP for local development
func (h *Handler) invokeNutritionAgentHTTP(ctx context.Context, logger *slog.Logger, prompt string, mockURL string) (string, error) {
	logger.Info("Invoking mock nutrition agent via HTTP", "url", mockURL)

	requestBody := map[string]interface{}{
		"prompt": prompt,
	}

	jsonBody, err := json.Marshal(requestBody)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", mockURL, bytes.NewBuffer(jsonBody))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{
		Timeout: 60 * time.Second,
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to call mock agent: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("mock agent returned status %d: %s", resp.StatusCode, string(bodyBytes))
	}

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(bodyBytes, &result); err != nil {
		return "", fmt.Errorf("failed to unmarshal response: %w", err)
	}

	response, ok := result["response"].(string)
	if !ok {
		return "", fmt.Errorf("response field not found or not a string")
	}

	logger.Info("Mock agent response received successfully")
	return response, nil
}

// getUSDAActionSchema returns the OpenAPI schema for USDA nutrition tools
func getUSDAActionSchema() string {
	return `{
		"openapi": "3.0.0",
		"info": {
			"title": "USDA Nutrition API",
			"version": "1.0.0",
			"description": "API for accessing USDA Food Data Central nutrition database"
		},
		"paths": {
			"/search": {
				"post": {
					"operationId": "searchFoods",
					"summary": "Search for food items in USDA database",
					"description": "Search for food items by name or keyword in the USDA Food Data Central database",
					"requestBody": {
						"required": true,
						"content": {
							"application/json": {
								"schema": {
									"type": "object",
									"properties": {
										"query": {
											"type": "string",
											"description": "Food search query (e.g., 'chicken breast', 'apple', 'brown rice')"
										},
										"pageSize": {
											"type": "integer",
											"description": "Number of results to return (default: 5)"
										}
									},
									"required": ["query"]
								}
							}
						}
					},
					"responses": {
						"200": {
							"description": "Search results containing matching food items",
							"content": {
								"application/json": {
									"schema": {
										"type": "object",
										"properties": {
											"foods": {
												"type": "array",
												"items": {
													"type": "object",
													"properties": {
														"fdcId": {"type": "integer", "description": "FDC ID of the food item"},
														"description": {"type": "string", "description": "Description of the food item"},
														"dataType": {"type": "string", "description": "Type of food data"}
													}
												}
											}
										}
									}
								}
							}
						}
					}
				}
			},
			"/food": {
				"get": {
					"operationId": "getFoodDetails",
					"summary": "Get detailed nutrition information for a food item",
					"description": "Retrieve complete nutritional data for a specific food item by its FDC ID",
					"parameters": [
						{
							"name": "fdcId",
							"in": "header",
							"required": true,
							"description": "The FDC ID of the food item to retrieve",
							"schema": {
								"type": "string"
							}
						}
					],
					"responses": {
						"200": {
							"description": "Detailed nutrition information for the food item",
							"content": {
								"application/json": {
									"schema": {
										"type": "object",
										"properties": {
											"fdcId": {"type": "integer", "description": "FDC ID of the food item"},
											"description": {"type": "string", "description": "Description of the food item"},
											"foodNutrients": {
												"type": "array",
												"description": "List of nutrients and their amounts",
												"items": {
													"type": "object",
													"properties": {
														"nutrient": {
															"type": "object",
															"description": "Nutrient information",
															"properties": {
																"name": {"type": "string", "description": "Name of the nutrient"},
																"unitName": {"type": "string", "description": "Unit of measurement"}
															}
														},
														"amount": {"type": "number", "description": "Amount of the nutrient"}
													}
												}
											}
										}
									}
								}
							}
						}
					}
				}
			}
		}
	}`
}
