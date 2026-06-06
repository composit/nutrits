// Package ai provides AI integration for nutrition analysis using AWS Bedrock.
package ai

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

// NutritionAgent handles AI-powered nutrition analysis via AWS Bedrock.
type NutritionAgent struct {
	client *bedrockagentruntime.Client
}

// NewNutritionAgent creates a new NutritionAgent.
func NewNutritionAgent(client *bedrockagentruntime.Client) *NutritionAgent {
	return &NutritionAgent{client: client}
}

// InvokeAgent invokes the Bedrock inline agent for nutrition analysis.
func (a *NutritionAgent) InvokeAgent(ctx context.Context, logger *slog.Logger, prompt string) (string, error) {
	if mockURL := os.Getenv("BEDROCK_MOCK_URL"); mockURL != "" {
		return a.invokeAgentHTTP(ctx, logger, prompt, mockURL)
	}

	logger.Info("Invoking inline nutrition agent for analysis")

	modelID := os.Getenv("BEDROCK_MODEL_ID")
	logger.Info("Using model ID for inline agent", "model_id", modelID)

	agentInstruction := os.Getenv("AGENT_INSTRUCTION")
	if agentInstruction == "" {
		agentInstruction = "You are a nutrition analysis agent with access to the USDA Food Data Central database. Analyze meal descriptions and provide accurate nutritional information using the available tools."
	}

	// Pick the action group from MCP_LAMBDA_ARN. The env var carries the
	// executor ARN; the schema is selected by inspecting the function name in
	// the ARN. This lets staging/prod cut over (and roll back) by flipping a
	// single Lambda env var — no code redeploy.
	mcpARN := os.Getenv("MCP_LAMBDA_ARN")
	if mcpARN == "" {
		// Legacy default for environments that haven't been migrated yet.
		mcpARN = "arn:aws:lambda:" + os.Getenv("AWS_REGION") + ":" + os.Getenv("AWS_ACCOUNT_ID") + ":function:" + os.Getenv("PROJECT_NAME") + "-" + os.Getenv("ENVIRONMENT") + "-usda-nutrition-mcp"
	}
	groupName, description, schema := selectActionGroup(mcpARN)
	actionGroups := []types.AgentActionGroup{
		{
			ActionGroupName:     stringPtr(groupName),
			Description:         stringPtr(description),
			ActionGroupExecutor: &types.ActionGroupExecutorMemberLambda{Value: mcpARN},
			ApiSchema:           &types.APISchemaMemberPayload{Value: schema},
		},
	}

	knowledgeBases := []types.KnowledgeBase{}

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

	resp, err := a.client.InvokeInlineAgent(ctx, input)
	if err != nil {
		logger.Error("Failed to invoke inline agent",
			"error", err,
			"model_id", modelID)
		return "", fmt.Errorf("failed to invoke inline agent: %w", err)
	}

	// Process the response stream
	var responseText strings.Builder
	var rawResponseContent string // Capture full response from trace
	eventCount := 0
	chunkCount := 0

	stream := resp.GetStream()
	logger.Info("Stream obtained, processing events")

	for {
		event, ok := <-stream.Events()
		if !ok {
			// Check for stream error
			if err := stream.Err(); err != nil {
				logger.Error("Stream error occurred", "error", err)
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
			// Log detailed trace information and extract raw response content
			traceJSON, _ := json.Marshal(v.Value)
			logger.Info("Agent trace event", "msg", string(traceJSON))

			// Try to extract the full response content from the trace
			// The RawResponse contains the complete agent output including JSON
			if content := extractRawResponseContent(v.Value); content != "" {
				rawResponseContent = content
				logger.Info("Extracted raw response content from trace", "content_length", len(content))
			}
		case *types.InlineAgentResponseStreamMemberReturnControl:
			logger.Info("Agent return control event", "invocation_id", v.Value.InvocationId)
		case *types.InlineAgentResponseStreamMemberFiles:
			logger.Info("Agent files event")
		default:
			logger.Info("Unknown response event type", "type", fmt.Sprintf("%T", v))
		}
	}

	// Prefer raw response content from trace (contains JSON), fall back to chunks
	result := rawResponseContent
	if result == "" {
		result = responseText.String()
	}

	if result == "" {
		logger.Error("Received empty response from inline agent")
		return "", errors.New("inline agent returned empty response")
	}

	logger.Info("Inline agent response received successfully", "source", map[bool]string{true: "trace", false: "chunks"}[rawResponseContent != ""])
	return result, nil
}

// invokeAgentHTTP invokes a mock nutrition agent via HTTP for local development.
// It delegates to the shared invokeMockHTTP helper.
func (a *NutritionAgent) invokeAgentHTTP(ctx context.Context, logger *slog.Logger, prompt string, mockURL string) (string, error) {
	return invokeMockHTTP(ctx, logger, mockURL, prompt)
}

// invokeMockHTTP POSTs {"prompt": "..."} to mockURL and expects {"response": "..."}.
// Shared between NutritionAgent and VisionAgent.
func invokeMockHTTP(ctx context.Context, logger *slog.Logger, mockURL, prompt string) (string, error) {
	logger.Info("Invoking mock agent via HTTP", "url", mockURL)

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

// extractRawResponseContent extracts the full text content from a trace event's RawResponse.
// The RawResponse contains the complete agent output including any JSON blocks.
func extractRawResponseContent(trace types.InlineAgentTracePart) string {
	// The trace structure is complex - we need to navigate to the RawResponse
	// Marshal to JSON and parse to navigate the nested structure
	traceJSON, err := json.Marshal(trace)
	if err != nil {
		return ""
	}

	// Parse the trace to find RawResponse.Content
	var traceData map[string]interface{}
	if err := json.Unmarshal(traceJSON, &traceData); err != nil {
		return ""
	}

	// Navigate: Trace.Value.Value.RawResponse.Content
	traceWrapper, ok := traceData["Trace"].(map[string]interface{})
	if !ok {
		return ""
	}
	value1, ok := traceWrapper["Value"].(map[string]interface{})
	if !ok {
		return ""
	}
	value2, ok := value1["Value"].(map[string]interface{})
	if !ok {
		return ""
	}
	rawResponse, ok := value2["RawResponse"].(map[string]interface{})
	if !ok {
		return ""
	}
	content, ok := rawResponse["Content"].(string)
	if !ok || content == "" {
		return ""
	}

	// The content is a JSON string containing the model's output
	// Parse it to extract the actual text content
	var modelOutput struct {
		Output struct {
			Message struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"message"`
		} `json:"output"`
	}

	if err := json.Unmarshal([]byte(content), &modelOutput); err != nil {
		return ""
	}

	if len(modelOutput.Output.Message.Content) > 0 {
		return modelOutput.Output.Message.Content[0].Text
	}

	return ""
}

// stringPtr returns a pointer to a string.
func stringPtr(s string) *string {
	return &s
}

// boolPtr returns a pointer to a bool.
func boolPtr(b bool) *bool {
	return &b
}

// selectActionGroup returns (group name, description, OpenAPI schema string)
// based on the Lambda function name embedded in the provided ARN.
//
// Matching strategy: the new multi-provider function is named *-nutrition-mcp
// (without the usda- prefix). The legacy function is *-usda-nutrition-mcp.
// Because both end with "-nutrition-mcp" we must check the more-specific
// "-usda-nutrition-mcp" suffix first so the legacy function falls through to
// the USDA branch.
//
// Adding a new MCP variant: add a case here that matches its function-name
// suffix and supplies the schema.
func selectActionGroup(lambdaARN string) (string, string, string) {
	if strings.HasSuffix(lambdaARN, "-nutrition-mcp") && !strings.HasSuffix(lambdaARN, "-usda-nutrition-mcp") {
		return "NutritionMCP", "Multi-provider nutrition lookup (USDA, OFF, FatSecret) for the agent.", getNutritionMCPSchema()
	}
	return "USDANutritionTools", "Tools for accessing USDA Food Data Central nutrition data", getUSDAActionSchema()
}
