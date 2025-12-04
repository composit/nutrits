// Package handlers provides HTTP request handlers for API endpoints.
package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/aws/aws-lambda-go/events"
	"github.com/mr_mattr/nutrits/server/internal/ai"
	"github.com/mr_mattr/nutrits/server/internal/db"
	"github.com/mr_mattr/nutrits/server/internal/middleware"
	"github.com/mr_mattr/nutrits/server/models"
)

// Input length limits
const (
	maxChatQuestionLength = 1000
)

// ChatHandler handles chat-related operations.
type ChatHandler struct {
	mealsStore *db.MealsStore
	aiAgent    *ai.NutritionAgent
}

// NewChatHandler creates a new ChatHandler.
func NewChatHandler(mealsStore *db.MealsStore, aiAgent *ai.NutritionAgent) *ChatHandler {
	return &ChatHandler{
		mealsStore: mealsStore,
		aiAgent:    aiAgent,
	}
}

// ChatMealHistory allows users to chat with their meal history data.
func (h *ChatHandler) ChatMealHistory(ctx context.Context, logger *slog.Logger, request *events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	logger.Info("Processing meal history chat request")
	userID := middleware.GetUserID(ctx)

	var chatReq models.ChatMealRequest
	if err := json.Unmarshal([]byte(request.Body), &chatReq); err != nil {
		logger.Error("Failed to unmarshal chat request body", "error", err)
		return errorResponse(StatusBadRequest, "Invalid request body"), nil
	}

	if chatReq.Question == "" {
		logger.Warn("Empty question provided")
		return errorResponse(StatusBadRequest, "Question is required"), nil
	}

	if len(chatReq.Question) > maxChatQuestionLength {
		logger.Warn("Chat question too long", "length", len(chatReq.Question))
		return errorResponse(StatusBadRequest, "Question must be less than 1000 characters"), nil
	}

	// Get user's meal history
	meals, err := h.mealsStore.GetUserMeals(userID, MealHistoryLimit)
	if err != nil {
		logger.Error("Failed to query meal history for chat", "error", err)
		return errorResponse(StatusInternalError, "Failed to query meal history"), nil
	}

	// Create meal summary for agent
	mealSummary := make([]map[string]any, len(meals))
	for i, meal := range meals {
		mealSummary[i] = map[string]any{
			"description": meal.MealDescription,
			"eaten_at":    meal.EatenAt,
			"nutrition":   meal.Nutrition,
			"analysis":    meal.Analysis,
		}
	}

	// Create comprehensive prompt for agent
	mealData, _ := json.MarshalIndent(mealSummary, "", "  ")
	prompt := fmt.Sprintf(`Here is a user's meal history data followed by their question about it:

MEAL HISTORY (%d meals):
%s

USER QUESTION: %s

Please analyze the meal history and provide helpful insights to answer the user's question. Be specific and reference actual data from the meals when possible. If you can identify patterns, trends, or make recommendations based on the data, please include them. Focus on being helpful and informative.`, len(meals), string(mealData), chatReq.Question)

	logger.Info("Invoking nutrition agent for meal history chat analysis", "question_length", len(chatReq.Question), "meals_count", len(meals))
	response, err := h.aiAgent.InvokeAgent(ctx, logger, prompt)
	if err != nil {
		logger.Error("Failed to invoke agent for chat", "error", err)
		return errorResponse(StatusInternalError, "Failed to analyze meal history"), nil
	}

	logger.Info("Agent meal history chat analysis completed successfully")

	return events.APIGatewayProxyResponse{
		StatusCode: StatusOK,
		Headers:    corsHeaders(),
		Body: jsonString(map[string]any{
			"question":       chatReq.Question,
			"response":       response,
			"meals_analyzed": len(meals),
		}),
	}, nil
}
