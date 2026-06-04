// Package handlers provides HTTP request handlers for API endpoints.
package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/async"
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
	mealsStore    *db.MealsStore
	jobsStore     *jobs.Store
	lambdaInvoker *LambdaInvoker
}

// NewMealsHandler creates a new MealsHandler.
func NewMealsHandler(mealsStore *db.MealsStore, jobsStore *jobs.Store, lambdaInvoker *LambdaInvoker) *MealsHandler {
	return &MealsHandler{
		mealsStore:    mealsStore,
		jobsStore:     jobsStore,
		lambdaInvoker: lambdaInvoker,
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

	userID := middleware.GetUserID(ctx)

	if mealReq.ImageS3Key != "" {
		if !ownsKey(mealReq.ImageS3Key, userID) {
			logger.Warn("analyze-meal rejected: image_s3_key not owned by caller",
				"s3_key", mealReq.ImageS3Key, "user_id", userID)
			Error(w, http.StatusBadRequest, "Invalid image_s3_key")
			return
		}
	}

	if mealReq.EatenAt.IsZero() {
		mealReq.EatenAt = time.Now()
		logger.Info("No eaten_at provided, using current time")
	}

	correlationID := middleware.GetCorrelationID(ctx)

	logger.Info("Meal description received",
		"description_length", len(mealReq.Description),
		"eaten_at", mealReq.EatenAt.Format(time.RFC3339),
		"user_id", userID)

	// Insert meal immediately with pending status - this ensures durability
	mealID, err := h.mealsStore.InsertPendingWithImage(ctx, userID, correlationID, mealReq.Description, mealReq.ImageS3Key, mealReq.EatenAt)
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

	// Invoke Lambda asynchronously for meal processing.
	// This creates a separate Lambda execution that runs to completion,
	// unlike goroutines which die when Lambda freezes between invocations.
	event := async.MealProcessEvent{
		Action:        async.ActionProcessMeal,
		MealID:        mealID,
		UserID:        userID,
		JobID:         jobID,
		CorrelationID: correlationID,
		Description:   mealReq.Description,
		EatenAt:       mealReq.EatenAt,
	}

	if err := h.lambdaInvoker.InvokeMealProcessing(ctx, event); err != nil {
		logger.Error("Failed to invoke async meal processing", "error", err)
		// Mark the meal as failed since processing won't happen
		_ = h.mealsStore.UpdateFailed(mealID, "Failed to start analysis: "+err.Error())
		if jobID != "" {
			_ = h.jobsStore.Fail(ctx, jobID, "Failed to start analysis")
		}
		Error(w, http.StatusInternalServerError, "Failed to start meal analysis")
		return
	}

	// Return immediately with pending status - the async Lambda will process the meal
	JSON(w, http.StatusAccepted, map[string]any{
		"meal_id": mealID,
		"job_id":  jobID,
		"status":  "pending",
		"message": "Meal analysis started. Check your meal history for the result.",
	})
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

	// Invoke Lambda asynchronously for meal processing
	event := async.MealProcessEvent{
		Action:        async.ActionProcessMeal,
		MealID:        mealID,
		UserID:        userID,
		JobID:         jobID,
		CorrelationID: correlationID,
		Description:   meal.MealDescription,
		EatenAt:       meal.EatenAt,
	}

	if err := h.lambdaInvoker.InvokeMealProcessing(ctx, event); err != nil {
		logger.Error("Failed to invoke async meal processing for reanalysis", "error", err)
		_ = h.mealsStore.UpdateFailed(mealID, "Failed to start reanalysis: "+err.Error())
		if jobID != "" {
			_ = h.jobsStore.Fail(ctx, jobID, "Failed to start reanalysis")
		}
		Error(w, http.StatusInternalServerError, "Failed to start reanalysis")
		return
	}

	// Return immediately with pending status
	JSON(w, http.StatusAccepted, map[string]any{
		"meal_id": mealID,
		"job_id":  jobID,
		"status":  "pending",
		"message": "Reanalysis started. Check your meal history for the result.",
	})
}
