// handlers.go contains HTTP request handlers for the API endpoints.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/aws/aws-lambda-go/events"
)

// handleRequest routes incoming requests to the appropriate handler.
func (h *Handler) handleRequest(ctx context.Context, logger *slog.Logger, request *events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	// Extract correlation ID from headers
	correlationID := request.Headers["X-Correlation-ID"]
	if correlationID == "" {
		correlationID = request.Headers["x-correlation-id"] // case insensitive fallback
	}
	if correlationID == "" {
		correlationID = "unknown"
	}

	// Add correlation ID to context and create logger with correlation ID
	ctx = withCorrelationID(ctx, correlationID)
	logger = loggerWithCorrelationID(logger, ctx)

	logger.Info("Request received", "path", request.Path, "method", request.HTTPMethod)

	switch request.Path {
	case "/register":
		return h.register(ctx, logger, request)
	case "/login":
		return h.login(ctx, logger, request)
	case "/analyze-meal":
		return h.withAuth(ctx, logger, request, h.analyzeMeal)
	case "/meals":
		if request.HTTPMethod == "DELETE" {
			return h.withAuth(ctx, logger, request, h.deleteMeal)
		}
		return h.withAuth(ctx, logger, request, h.getMealHistory)
	case "/chat-meals":
		return h.withAuth(ctx, logger, request, h.chatMealHistory)
	default:
		logger.Warn("Unknown path requested", "path", request.Path)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusNotFound,
			Body:       jsonString(map[string]string{"error": "Not found"}),
		}, nil
	}
}

// analyzeMeal analyzes a meal's nutritional content.
func (h *Handler) analyzeMeal(ctx context.Context, logger *slog.Logger, request *events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	logger.Info("Starting meal analysis")

	var mealReq MealRequest
	if err := json.Unmarshal([]byte(request.Body), &mealReq); err != nil {
		logger.Error("Failed to unmarshal request body", "error", err)

		return events.APIGatewayProxyResponse{
			StatusCode: StatusBadRequest,
			Body:       jsonString(map[string]string{"error": "Invalid request body"}),
		}, nil
	}

	if mealReq.Description == "" {
		logger.Warn("Empty meal description provided")

		return events.APIGatewayProxyResponse{
			StatusCode: StatusBadRequest,
			Body:       jsonString(map[string]string{"error": "Meal description is required"}),
		}, nil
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
	response, err := h.invokeNutritionAgent(ctx, logger, prompt)
	if err != nil {
		logger.Error("Failed to invoke agent", "error", err)

		return events.APIGatewayProxyResponse{
			StatusCode: StatusInternalError,
			Body:       jsonString(map[string]string{"error": "Failed to analyze meal"}),
		}, nil
	}

	logger.Info("Agent analysis completed successfully")
	logger.Info("Full agent response", "response", response)

	var analysisResult struct {
		Analysis    string          `json:"analysis"`
		Nutrition   NutritionalData `json:"nutrition"`
		RawUSDAData json.RawMessage `json:"raw_usda_data,omitempty"`
	}

	// Extract JSON from agent's response (it might include explanatory text before the JSON)
	jsonResponse := extractJSON(response)
	nonJSONText := extractNonJSON(response, jsonResponse)

	if jsonResponse == "" {
		logger.Error("No JSON found in agent response", "response", response)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusOK,
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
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
		return events.APIGatewayProxyResponse{
			StatusCode: StatusInternalError,
			Body:       jsonString(map[string]string{"error": "Failed to parse nutritional data"}),
		}, nil
	}

	logger.Info("Saving meal analysis to database")
	correlationID := getCorrelationID(ctx)
	userID := getUserID(ctx)

	var mealID int
	err = h.db.QueryRow(`
		INSERT INTO meals (user_id, correlation_id, description, analysis, calories, protein_g, carbohydrates_g, fat_g,
			fiber_g, sugar_g, saturated_fat_g, sodium_mg, cholesterol_mg, vitamin_a_mcg,
			vitamin_c_mg, vitamin_d_mcg, calcium_mg, iron_mg, potassium_mg, raw_usda_data, eaten_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21)
		RETURNING id`,
		userID,
		correlationID,
		mealReq.Description,
		analysisResult.Analysis,
		analysisResult.Nutrition.Calories,
		analysisResult.Nutrition.Protein,
		analysisResult.Nutrition.Carbohydrates,
		analysisResult.Nutrition.Fat,
		analysisResult.Nutrition.Fiber,
		analysisResult.Nutrition.Sugar,
		analysisResult.Nutrition.SaturatedFat,
		analysisResult.Nutrition.Sodium,
		analysisResult.Nutrition.Cholesterol,
		analysisResult.Nutrition.VitaminA,
		analysisResult.Nutrition.VitaminC,
		analysisResult.Nutrition.VitaminD,
		analysisResult.Nutrition.Calcium,
		analysisResult.Nutrition.Iron,
		analysisResult.Nutrition.Potassium,
		analysisResult.RawUSDAData,
		mealReq.EatenAt,
	).Scan(&mealID)
	if err != nil {
		logger.Error("Failed to save meal analysis", "error", err)

		return events.APIGatewayProxyResponse{
			StatusCode: StatusInternalError,
			Body:       jsonString(map[string]string{"error": "Failed to save meal analysis"}),
		}, nil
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
		Headers: map[string]string{
			"Access-Control-Allow-Origin": "*",
			"Content-Type":                "application/json",
		},
		Body: jsonString(responseBody),
	}, nil
}

// getMealHistory retrieves a user's meal history.
func (h *Handler) getMealHistory(ctx context.Context, logger *slog.Logger, _ *events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	logger.Info("Fetching meal history")
	userID := getUserID(ctx)

	rows, err := h.db.Query(`
		SELECT id, user_id, correlation_id, description, analysis, calories, protein_g, carbohydrates_g, fat_g,
			fiber_g, sugar_g, saturated_fat_g, sodium_mg, cholesterol_mg, vitamin_a_mcg,
			vitamin_c_mg, vitamin_d_mcg, calcium_mg, iron_mg, potassium_mg, raw_usda_data, eaten_at, created_at
		FROM meals
		WHERE user_id = $1
		ORDER BY eaten_at DESC
		LIMIT $2`, userID, MealHistoryLimit)
	if err != nil {
		logger.Error("Failed to query meal history", "error", err)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusInternalError,
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]string{"error": "Failed to query meal history"}),
		}, nil
	}

	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			logger.Error("Failed to close rows", "error", closeErr)
		}
	}()

	var meals []MealAnalysis

	for rows.Next() {
		var m MealAnalysis
		scanErr := rows.Scan(
			&m.ID,
			&m.UserID,
			&m.CorrelationID,
			&m.MealDescription,
			&m.Analysis,
			&m.Nutrition.Calories,
			&m.Nutrition.Protein,
			&m.Nutrition.Carbohydrates,
			&m.Nutrition.Fat,
			&m.Nutrition.Fiber,
			&m.Nutrition.Sugar,
			&m.Nutrition.SaturatedFat,
			&m.Nutrition.Sodium,
			&m.Nutrition.Cholesterol,
			&m.Nutrition.VitaminA,
			&m.Nutrition.VitaminC,
			&m.Nutrition.VitaminD,
			&m.Nutrition.Calcium,
			&m.Nutrition.Iron,
			&m.Nutrition.Potassium,
			&m.RawUSDAData,
			&m.EatenAt,
			&m.Timestamp,
		)

		if scanErr != nil {
			continue
		}

		meals = append(meals, m)
	}

	if rowsErr := rows.Err(); rowsErr != nil {
		logger.Error("Error iterating rows", "error", rowsErr)

		return events.APIGatewayProxyResponse{
			StatusCode: StatusInternalError,
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]string{"error": "Failed to process meal history"}),
		}, nil
	}

	logger.Info("Meal history retrieved successfully", "count", len(meals))
	return events.APIGatewayProxyResponse{
		StatusCode: StatusOK,
		Headers: map[string]string{
			"Access-Control-Allow-Origin": "*",
			"Content-Type":                "application/json",
		},
		Body: jsonString(meals),
	}, nil
}

// deleteMeal deletes a meal from the user's history.
func (h *Handler) deleteMeal(ctx context.Context, logger *slog.Logger, request *events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	logger.Info("Deleting meal")
	userID := getUserID(ctx)

	// Get meal ID from query parameters
	mealID := request.QueryStringParameters["id"]
	if mealID == "" {
		logger.Warn("Missing meal ID in delete request")
		return events.APIGatewayProxyResponse{
			StatusCode: StatusBadRequest,
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]string{"error": "Meal ID is required"}),
		}, nil
	}

	logger.Info("Attempting to delete meal", "meal_id", mealID, "user_id", userID)

	// Delete the meal, ensuring it belongs to the authenticated user
	result, err := h.db.Exec(`
		DELETE FROM meals
		WHERE id = $1 AND user_id = $2`,
		mealID, userID)

	if err != nil {
		logger.Error("Failed to delete meal", "error", err, "meal_id", mealID)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusInternalError,
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]string{"error": "Failed to delete meal"}),
		}, nil
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		logger.Error("Failed to get rows affected", "error", err)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusInternalError,
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]string{"error": "Failed to verify deletion"}),
		}, nil
	}

	if rowsAffected == 0 {
		logger.Warn("Meal not found or does not belong to user", "meal_id", mealID, "user_id", userID)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusNotFound,
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]string{"error": "Meal not found"}),
		}, nil
	}

	logger.Info("Meal deleted successfully", "meal_id", mealID)
	return events.APIGatewayProxyResponse{
		StatusCode: StatusOK,
		Headers: map[string]string{
			"Access-Control-Allow-Origin": "*",
			"Content-Type":                "application/json",
		},
		Body: jsonString(map[string]string{"message": "Meal deleted successfully"}),
	}, nil
}

// chatMealHistory allows users to chat with their meal history data.
func (h *Handler) chatMealHistory(ctx context.Context, logger *slog.Logger, request *events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	logger.Info("Processing meal history chat request")
	userID := getUserID(ctx)

	var chatReq ChatMealRequest
	if err := json.Unmarshal([]byte(request.Body), &chatReq); err != nil {
		logger.Error("Failed to unmarshal chat request body", "error", err)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusBadRequest,
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]string{"error": "Invalid request body"}),
		}, nil
	}

	if chatReq.Question == "" {
		logger.Warn("Empty question provided")
		return events.APIGatewayProxyResponse{
			StatusCode: StatusBadRequest,
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]string{"error": "Question is required"}),
		}, nil
	}

	// Get user's meal history
	rows, err := h.db.Query(`
		SELECT id, user_id, correlation_id, description, analysis, calories, protein_g, carbohydrates_g, fat_g,
			fiber_g, sugar_g, saturated_fat_g, sodium_mg, cholesterol_mg, vitamin_a_mcg,
			vitamin_c_mg, vitamin_d_mcg, calcium_mg, iron_mg, potassium_mg, raw_usda_data, eaten_at, created_at
		FROM meals
		WHERE user_id = $1
		ORDER BY eaten_at DESC
		LIMIT $2`, userID, MealHistoryLimit)
	if err != nil {
		logger.Error("Failed to query meal history for chat", "error", err)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusInternalError,
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]string{"error": "Failed to query meal history"}),
		}, nil
	}

	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			logger.Error("Failed to close rows", "error", closeErr)
		}
	}()

	var meals []MealAnalysis
	for rows.Next() {
		var m MealAnalysis
		scanErr := rows.Scan(
			&m.ID,
			&m.UserID,
			&m.CorrelationID,
			&m.MealDescription,
			&m.Analysis,
			&m.Nutrition.Calories,
			&m.Nutrition.Protein,
			&m.Nutrition.Carbohydrates,
			&m.Nutrition.Fat,
			&m.Nutrition.Fiber,
			&m.Nutrition.Sugar,
			&m.Nutrition.SaturatedFat,
			&m.Nutrition.Sodium,
			&m.Nutrition.Cholesterol,
			&m.Nutrition.VitaminA,
			&m.Nutrition.VitaminC,
			&m.Nutrition.VitaminD,
			&m.Nutrition.Calcium,
			&m.Nutrition.Iron,
			&m.Nutrition.Potassium,
			&m.RawUSDAData,
			&m.EatenAt,
			&m.Timestamp,
		)

		if scanErr != nil {
			continue
		}

		meals = append(meals, m)
	}

	if rowsErr := rows.Err(); rowsErr != nil {
		logger.Error("Error iterating rows", "error", rowsErr)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusInternalError,
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]string{"error": "Failed to process meal history"}),
		}, nil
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
	response, err := h.invokeNutritionAgent(ctx, logger, prompt)
	if err != nil {
		logger.Error("Failed to invoke agent for chat", "error", err)
		return events.APIGatewayProxyResponse{
			StatusCode: StatusInternalError,
			Headers: map[string]string{
				"Access-Control-Allow-Origin": "*",
				"Content-Type":                "application/json",
			},
			Body: jsonString(map[string]string{"error": "Failed to analyze meal history"}),
		}, nil
	}

	logger.Info("Agent meal history chat analysis completed successfully")

	return events.APIGatewayProxyResponse{
		StatusCode: StatusOK,
		Headers: map[string]string{
			"Access-Control-Allow-Origin": "*",
			"Content-Type":                "application/json",
		},
		Body: jsonString(map[string]any{
			"question":       chatReq.Question,
			"response":       response,
			"meals_analyzed": len(meals),
		}),
	}, nil
}
