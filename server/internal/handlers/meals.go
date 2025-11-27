// Package handlers provides HTTP request handlers for API endpoints.
package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/mr_mattr/nutrits/server/internal/ai"
	"github.com/mr_mattr/nutrits/server/internal/db"
	"github.com/mr_mattr/nutrits/server/internal/middleware"
	"github.com/mr_mattr/nutrits/server/models"
)

// MealsHandler handles meal-related operations.
type MealsHandler struct {
	mealsStore *db.MealsStore
	aiAgent    *ai.NutritionAgent
}

// NewMealsHandler creates a new MealsHandler.
func NewMealsHandler(mealsStore *db.MealsStore, aiAgent *ai.NutritionAgent) *MealsHandler {
	return &MealsHandler{
		mealsStore: mealsStore,
		aiAgent:    aiAgent,
	}
}

// AnalyzeMeal analyzes a meal's nutritional content.
func (h *MealsHandler) AnalyzeMeal(ctx context.Context, logger *slog.Logger, request *events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	logger.Info("Starting meal analysis")

	var mealReq models.MealRequest
	if err := json.Unmarshal([]byte(request.Body), &mealReq); err != nil {
		logger.Error("Failed to unmarshal request body", "error", err)
		return errorResponse(StatusBadRequest, "Invalid request body"), nil
	}

	if mealReq.Description == "" {
		logger.Warn("Empty meal description provided")
		return errorResponse(StatusBadRequest, "Meal description is required"), nil
	}

	// Validate and set eaten_at time
	if mealReq.EatenAt.IsZero() {
		mealReq.EatenAt = time.Now()
		logger.Info("No eaten_at provided, using current time")
	}

	logger.Info("Meal description received",
		"description_length", len(mealReq.Description),
		"eaten_at", mealReq.EatenAt.Format(time.RFC3339))

	prompt := fmt.Sprintf(`Analyze the nutritional content of the following meal: "%s"

Please provide a detailed nutritional analysis. You should use the USDA nutrition database (via MCP if available) to get accurate nutritional information for the ingredients.

Return your response in the following JSON format:
{
  "analysis": "A brief analysis of the meal and its nutritional value",
  "nutrition": {
    "calories": 0,
    "protein_g": 0,
    "carbohydrates_g": 0,
    "fat_g": 0,
    "fiber_g": 0,
    "sugar_g": 0,
    "saturated_fat_g": 0,
    "sodium_mg": 0,
    "cholesterol_mg": 0,
    "vitamin_a_mcg": 0,
    "vitamin_c_mg": 0,
    "vitamin_d_mcg": 0,
    "calcium_mg": 0,
    "iron_mg": 0,
    "potassium_mg": 0
  },
  "raw_usda_data": []
}

IMPORTANT: In the raw_usda_data field, include an array of all the complete USDA food detail responses you retrieved using get_food_details. Include the full foodNutrients array for each food so we preserve all nutrient data points.

Make your best estimate based on typical serving sizes and common preparations if exact details aren't provided.`, mealReq.Description)

	logger.Info("Invoking nutrition agent for analysis")
	response, err := h.aiAgent.InvokeAgent(ctx, logger, prompt)
	if err != nil {
		logger.Error("Failed to invoke agent", "error", err)
		return errorResponse(StatusInternalError, "Failed to analyze meal"), nil
	}

	logger.Info("Agent analysis completed successfully")
	logger.Info("Full agent response", "response", response)

	var analysisResult struct {
		Analysis    string                 `json:"analysis"`
		Nutrition   models.NutritionalData `json:"nutrition"`
		RawUSDAData json.RawMessage        `json:"raw_usda_data,omitempty"`
	}

	// Extract JSON from agent's response
	jsonResponse := extractJSON(response)
	nonJSONText := extractNonJSON(response, jsonResponse)

	if jsonResponse == "" {
		logger.Error("No JSON found in agent response", "response", response)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusOK,
			Headers:    corsHeaders(),
			Body: jsonString(map[string]any{
				"error":         "Agent did not return structured data",
				"agent_message": response,
			}),
		}, nil
	}

	logger.Info("Extracted JSON from agent response", "json", jsonResponse)
	if nonJSONText != "" {
		logger.Info("Non-JSON text from agent", "text", nonJSONText)
	}

	if unmarshalErr := json.Unmarshal([]byte(jsonResponse), &analysisResult); unmarshalErr != nil {
		logger.Error("Failed to parse nutritional data", "error", unmarshalErr, "response", jsonResponse)
		return errorResponse(StatusInternalError, "Failed to parse nutritional data"), nil
	}

	logger.Info("Saving meal analysis to database")
	correlationID := getCorrelationID(ctx)
	userID := middleware.GetUserID(ctx)

	mealID, err := h.mealsStore.Insert(userID, correlationID, mealReq.Description, analysisResult.Analysis, analysisResult.Nutrition, analysisResult.RawUSDAData, mealReq.EatenAt)
	if err != nil {
		logger.Error("Failed to save meal analysis", "error", err)
		return errorResponse(StatusInternalError, "Failed to save meal analysis"), nil
	}

	logger.Info("Meal analysis completed successfully", "meal_id", mealID)

	responseBody := map[string]any{
		"id":             mealID,
		"correlation_id": correlationID,
		"eaten_at":       mealReq.EatenAt,
		"analysis":       analysisResult.Analysis,
		"nutrition":      analysisResult.Nutrition,
	}

	// Include agent's non-JSON message if present
	if nonJSONText != "" {
		responseBody["agent_message"] = nonJSONText
	}

	return events.APIGatewayProxyResponse{
		StatusCode: StatusOK,
		Headers:    corsHeaders(),
		Body:       jsonString(responseBody),
	}, nil
}

// GetMealHistory retrieves a user's meal history.
func (h *MealsHandler) GetMealHistory(ctx context.Context, logger *slog.Logger, _ *events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	logger.Info("Fetching meal history")
	userID := middleware.GetUserID(ctx)

	meals, err := h.mealsStore.GetUserMeals(userID, MealHistoryLimit)
	if err != nil {
		logger.Error("Failed to query meal history", "error", err)
		return errorResponse(StatusInternalError, "Failed to query meal history"), nil
	}

	logger.Info("Meal history retrieved successfully", "count", len(meals))
	return events.APIGatewayProxyResponse{
		StatusCode: StatusOK,
		Headers:    corsHeaders(),
		Body:       jsonString(meals),
	}, nil
}

// DeleteMeal deletes a meal from the user's history.
func (h *MealsHandler) DeleteMeal(ctx context.Context, logger *slog.Logger, request *events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	logger.Info("Deleting meal")
	userID := middleware.GetUserID(ctx)

	mealID := request.QueryStringParameters["id"]
	if mealID == "" {
		logger.Warn("Missing meal ID in delete request")
		return errorResponse(StatusBadRequest, "Meal ID is required"), nil
	}

	logger.Info("Attempting to delete meal", "meal_id", mealID, "user_id", userID)

	found, err := h.mealsStore.Delete(mealID, userID)
	if err != nil {
		logger.Error("Failed to delete meal", "error", err, "meal_id", mealID)
		return errorResponse(StatusInternalError, "Failed to delete meal"), nil
	}

	if !found {
		logger.Warn("Meal not found or does not belong to user", "meal_id", mealID, "user_id", userID)
		return errorResponse(StatusNotFound, "Meal not found"), nil
	}

	logger.Info("Meal deleted successfully", "meal_id", mealID)
	return events.APIGatewayProxyResponse{
		StatusCode: StatusOK,
		Headers:    corsHeaders(),
		Body:       jsonString(map[string]string{"message": "Meal deleted successfully"}),
	}, nil
}
