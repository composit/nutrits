// Package handlers provides HTTP request handlers for API endpoints.
package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/ai"
	"github.com/mr_mattr/nutrits/server/internal/db"
	"github.com/mr_mattr/nutrits/server/internal/jobs"
	"github.com/mr_mattr/nutrits/server/internal/middleware"
	"github.com/mr_mattr/nutrits/server/models"
)

// Input length limits
const (
	maxMealDescriptionLength = 2000
)

// MealsHandler handles meal-related operations.
type MealsHandler struct {
	mealsStore *db.MealsStore
	usersStore *db.UsersStore
	aiAgent    *ai.NutritionAgent
	jobsStore  *jobs.Store
}

// NewMealsHandler creates a new MealsHandler.
func NewMealsHandler(mealsStore *db.MealsStore, usersStore *db.UsersStore, aiAgent *ai.NutritionAgent, jobsStore *jobs.Store) *MealsHandler {
	return &MealsHandler{
		mealsStore: mealsStore,
		usersStore: usersStore,
		aiAgent:    aiAgent,
		jobsStore:  jobsStore,
	}
}

// AnalyzeMeal creates a pending meal and starts async analysis.
// The meal is immediately persisted so users don't lose it if they navigate away.
func (h *MealsHandler) AnalyzeMeal(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	logger.Info("Starting meal analysis")

	var mealReq models.MealRequest
	if err := json.NewDecoder(r.Body).Decode(&mealReq); err != nil {
		logger.Error("Failed to unmarshal request body", "error", err)
		Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if mealReq.Description == "" {
		logger.Warn("Empty meal description provided")
		Error(w, http.StatusBadRequest, "Meal description is required")
		return
	}

	if len(mealReq.Description) > maxMealDescriptionLength {
		logger.Warn("Meal description too long", "length", len(mealReq.Description))
		Error(w, http.StatusBadRequest, "Meal description must be less than 2000 characters")
		return
	}

	if mealReq.EatenAt.IsZero() {
		mealReq.EatenAt = time.Now()
		logger.Info("No eaten_at provided, using current time")
	}

	userID := middleware.GetUserID(ctx)
	correlationID := middleware.GetCorrelationID(ctx)

	logger.Info("Meal description received",
		"description_length", len(mealReq.Description),
		"eaten_at", mealReq.EatenAt.Format(time.RFC3339),
		"user_id", userID)

	// Insert meal immediately with pending status - this ensures durability
	mealID, err := h.mealsStore.InsertPending(userID, correlationID, mealReq.Description, mealReq.EatenAt)
	if err != nil {
		logger.Error("Failed to insert pending meal", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to create meal")
		return
	}

	logger.Info("Pending meal created, starting async analysis", "meal_id", mealID)

	// Also create a job for backwards compatibility with job polling
	inputData := map[string]any{
		"description":    mealReq.Description,
		"eaten_at":       mealReq.EatenAt,
		"correlation_id": correlationID,
		"meal_id":        mealID,
	}
	inputJSON, _ := json.Marshal(inputData)

	job, err := h.jobsStore.Create(ctx, userID, "analyze_meal", inputJSON)
	if err != nil {
		logger.Warn("Failed to create job, meal will still be processed", "error", err)
		// Don't fail the request - the meal is already saved
	}

	var jobID string
	if job != nil {
		jobID = job.JobID
	}

	// Start async processing
	go h.processAnalyzeMealJob(context.Background(), logger, jobID, mealID, userID, correlationID, mealReq)

	JSON(w, http.StatusAccepted, map[string]any{
		"meal_id": mealID,
		"job_id":  jobID,
		"status":  "pending",
		"message": "Meal saved and analysis started. The meal will appear in your history when analysis completes.",
	})
}

// processAnalyzeMealJob processes the meal analysis in the background.
// It updates an existing pending meal with analysis results.
func (h *MealsHandler) processAnalyzeMealJob(ctx context.Context, logger *slog.Logger, jobID string, mealID, userID int, correlationID string, mealReq models.MealRequest) {
	logger = logger.With("job_id", jobID, "meal_id", mealID)
	logger.Info("Processing meal analysis job")

	// Update meal status to analyzing
	if err := h.mealsStore.UpdateStatus(mealID, db.MealStatusAnalyzing); err != nil {
		logger.Error("Failed to update meal status to analyzing", "error", err)
	}

	// Update job status if we have a job ID
	if jobID != "" {
		if err := h.jobsStore.UpdateStatus(ctx, jobID, jobs.StatusProcessing); err != nil {
			logger.Error("Failed to update job status to processing", "error", err)
		}
	}

	// Fetch user goals to include in analysis
	userGoals, err := h.usersStore.GetGoals(userID)
	if err != nil {
		logger.Warn("Failed to fetch user goals, continuing without them", "error", err)
	}

	// Build the prompt with optional goals context
	var goalsContext string
	if userGoals != "" {
		goalsContext = fmt.Sprintf(`The user has the following nutrition goals and priorities:
%s

Please consider these goals when analyzing the meal and providing your analysis. Comment on how the meal aligns with or could be adjusted to better meet these goals.

`, userGoals)
	}

	prompt := fmt.Sprintf(`%sAnalyze the nutritional content of the following meal: "%s"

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

Make your best estimate based on typical serving sizes and common preparations if exact details aren't provided.`, goalsContext, mealReq.Description)

	logger.Info("Invoking nutrition agent for analysis")
	response, err := h.aiAgent.InvokeAgent(ctx, logger, prompt)
	if err != nil {
		logger.Error("Failed to invoke agent", "error", err)
		h.failMealAnalysis(ctx, logger, jobID, mealID, "Failed to analyze meal: "+err.Error())
		return
	}

	logger.Info("Agent analysis completed successfully")

	var analysisResult struct {
		Analysis    string                 `json:"analysis"`
		Nutrition   models.NutritionalData `json:"nutrition"`
		RawUSDAData json.RawMessage        `json:"raw_usda_data,omitempty"`
	}

	jsonResponse := extractJSON(response)
	nonJSONText := extractNonJSON(response, jsonResponse)

	if jsonResponse == "" {
		logger.Error("No JSON found in agent response", "response", response)
		h.failMealAnalysis(ctx, logger, jobID, mealID, "Agent did not return structured data")
		return
	}

	logger.Info("Extracted JSON from agent response")
	if nonJSONText != "" {
		logger.Info("Non-JSON text from agent", "text", nonJSONText)
	}

	if unmarshalErr := json.Unmarshal([]byte(jsonResponse), &analysisResult); unmarshalErr != nil {
		logger.Error("Failed to parse nutritional data", "error", unmarshalErr)
		h.failMealAnalysis(ctx, logger, jobID, mealID, "Failed to parse nutritional data")
		return
	}

	// Update the existing meal with analysis results
	logger.Info("Updating meal with analysis results")
	if err := h.mealsStore.UpdateWithAnalysis(mealID, analysisResult.Analysis, analysisResult.Nutrition, analysisResult.RawUSDAData); err != nil {
		logger.Error("Failed to update meal with analysis", "error", err)
		h.failMealAnalysis(ctx, logger, jobID, mealID, "Failed to save meal analysis")
		return
	}

	logger.Info("Meal analysis completed successfully", "meal_id", mealID)

	// Complete the job if we have one
	if jobID != "" {
		resultData := map[string]any{
			"id":               mealID,
			"correlation_id":   correlationID,
			"meal_description": mealReq.Description,
			"eaten_at":         mealReq.EatenAt,
			"timestamp":        time.Now(),
			"analysis":         analysisResult.Analysis,
			"nutrition":        analysisResult.Nutrition,
			"status":           "completed",
		}
		if nonJSONText != "" {
			resultData["agent_message"] = nonJSONText
		}

		resultJSON, _ := json.Marshal(resultData)
		if err := h.jobsStore.Complete(ctx, jobID, resultJSON); err != nil {
			logger.Error("Failed to complete job", "error", err)
		}
	}

	logger.Info("Job completed successfully", "job_id", jobID, "meal_id", mealID)
}

// failMealAnalysis marks both the meal and job as failed.
func (h *MealsHandler) failMealAnalysis(ctx context.Context, logger *slog.Logger, jobID string, mealID int, errorMessage string) {
	if err := h.mealsStore.UpdateFailed(mealID, errorMessage); err != nil {
		logger.Error("Failed to mark meal as failed", "error", err)
	}
	if jobID != "" {
		_ = h.jobsStore.Fail(ctx, jobID, errorMessage)
	}
}

// GetMealHistory retrieves a user's meal history.
func (h *MealsHandler) GetMealHistory(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	logger.Info("Fetching meal history")

	userID := middleware.GetUserID(ctx)

	meals, err := h.mealsStore.GetUserMeals(userID, MealHistoryLimit)
	if err != nil {
		logger.Error("Failed to query meal history", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to query meal history")
		return
	}

	logger.Info("Meal history retrieved successfully", "count", len(meals))
	JSON(w, http.StatusOK, meals)
}

// DeleteMeal deletes a meal from the user's history.
func (h *MealsHandler) DeleteMeal(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	logger.Info("Deleting meal")

	userID := middleware.GetUserID(ctx)
	mealID := r.URL.Query().Get("id")

	if mealID == "" {
		logger.Warn("Missing meal ID in delete request")
		Error(w, http.StatusBadRequest, "Meal ID is required")
		return
	}

	logger.Info("Attempting to delete meal", "meal_id", mealID, "user_id", userID)

	found, err := h.mealsStore.Delete(mealID, userID)
	if err != nil {
		logger.Error("Failed to delete meal", "error", err, "meal_id", mealID)
		Error(w, http.StatusInternalServerError, "Failed to delete meal")
		return
	}

	if !found {
		logger.Warn("Meal not found or does not belong to user", "meal_id", mealID, "user_id", userID)
		Error(w, http.StatusNotFound, "Meal not found")
		return
	}

	logger.Info("Meal deleted successfully", "meal_id", mealID)
	JSON(w, http.StatusOK, map[string]string{"message": "Meal deleted successfully"})
}

// ReanalyzeMeal retries analysis for a failed meal.
func (h *MealsHandler) ReanalyzeMeal(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	logger.Info("Reanalyzing meal")

	userID := middleware.GetUserID(ctx)
	mealIDStr := r.URL.Query().Get("id")

	if mealIDStr == "" {
		logger.Warn("Missing meal ID in reanalyze request")
		Error(w, http.StatusBadRequest, "Meal ID is required")
		return
	}

	mealID, err := strconv.Atoi(mealIDStr)
	if err != nil {
		logger.Warn("Invalid meal ID", "meal_id", mealIDStr)
		Error(w, http.StatusBadRequest, "Invalid meal ID")
		return
	}

	// Get the meal to verify ownership and check it can be reanalyzed
	meal, err := h.mealsStore.GetByID(mealID, userID)
	if err != nil {
		logger.Error("Failed to get meal", "error", err, "meal_id", mealID)
		Error(w, http.StatusInternalServerError, "Failed to get meal")
		return
	}

	if meal == nil {
		logger.Warn("Meal not found or does not belong to user", "meal_id", mealID, "user_id", userID)
		Error(w, http.StatusNotFound, "Meal not found")
		return
	}

	// Only allow reanalysis of failed or pending meals
	if meal.Status != db.MealStatusFailed && meal.Status != db.MealStatusPending {
		logger.Warn("Cannot reanalyze meal with status", "status", meal.Status, "meal_id", mealID)
		Error(w, http.StatusBadRequest, "Only failed or pending meals can be reanalyzed")
		return
	}

	logger.Info("Starting reanalysis", "meal_id", mealID, "description", meal.MealDescription)

	// Reset to pending status
	if err := h.mealsStore.UpdateStatus(mealID, db.MealStatusPending); err != nil {
		logger.Error("Failed to reset meal status", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to start reanalysis")
		return
	}

	// Create a job for tracking (optional, for backwards compatibility)
	correlationID := middleware.GetCorrelationID(ctx)
	inputData := map[string]any{
		"description":    meal.MealDescription,
		"eaten_at":       meal.EatenAt,
		"correlation_id": correlationID,
		"meal_id":        mealID,
		"reanalysis":     true,
	}
	inputJSON, _ := json.Marshal(inputData)

	job, err := h.jobsStore.Create(ctx, userID, "analyze_meal", inputJSON)
	if err != nil {
		logger.Warn("Failed to create job for reanalysis", "error", err)
	}

	var jobID string
	if job != nil {
		jobID = job.JobID
	}

	// Build the meal request from existing data
	mealReq := models.MealRequest{
		Description: meal.MealDescription,
		EatenAt:     meal.EatenAt,
	}

	// Start async processing
	go h.processAnalyzeMealJob(context.Background(), logger, jobID, mealID, userID, correlationID, mealReq)

	JSON(w, http.StatusAccepted, map[string]any{
		"meal_id": mealID,
		"job_id":  jobID,
		"status":  "pending",
		"message": "Reanalysis started.",
	})
}
