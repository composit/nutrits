// Package async provides async event handling for Lambda invocations.
package async

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/mr_mattr/nutrits/server/internal/ai"
	"github.com/mr_mattr/nutrits/server/internal/db"
	"github.com/mr_mattr/nutrits/server/internal/jobs"
	"github.com/mr_mattr/nutrits/server/internal/util"
	"github.com/mr_mattr/nutrits/server/models"
)

// Processor handles async meal processing events.
type Processor struct {
	mealsStore *db.MealsStore
	usersStore *db.UsersStore
	aiAgent    *ai.NutritionAgent
	jobsStore  *jobs.Store
	logger     *slog.Logger
}

// NewProcessor creates a new async processor.
func NewProcessor(mealsStore *db.MealsStore, usersStore *db.UsersStore, aiAgent *ai.NutritionAgent, jobsStore *jobs.Store, logger *slog.Logger) *Processor {
	return &Processor{
		mealsStore: mealsStore,
		usersStore: usersStore,
		aiAgent:    aiAgent,
		jobsStore:  jobsStore,
		logger:     logger,
	}
}

// ProcessMealEvent processes a meal analysis event.
func (p *Processor) ProcessMealEvent(ctx context.Context, event MealProcessEvent) error {
	logger := p.logger.With(
		"action", event.Action,
		"meal_id", event.MealID,
		"user_id", event.UserID,
		"job_id", event.JobID,
		"correlation_id", event.CorrelationID,
	)
	logger.Info("Processing async meal event")

	// Update meal status to analyzing
	if err := p.mealsStore.UpdateStatus(event.MealID, db.MealStatusAnalyzing); err != nil {
		logger.Error("Failed to update meal status to analyzing", "error", err)
	}

	// Update job status if we have a job ID
	if event.JobID != "" {
		if err := p.jobsStore.UpdateStatus(ctx, event.JobID, jobs.StatusProcessing); err != nil {
			logger.Error("Failed to update job status to processing", "error", err)
		}
	}

	// Fetch user goals to include in analysis
	userGoals, err := p.usersStore.GetGoals(event.UserID)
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

	targets, terr := p.usersStore.GetGoalTargets(ctx, event.UserID)
	if terr != nil {
		logger.Warn("Failed to fetch goal targets, continuing without them", "error", terr)
	} else if targets != nil {
		var parts []string
		if targets.Calories != nil {
			parts = append(parts, fmt.Sprintf("%d kcal/day", *targets.Calories))
		}
		if targets.ProteinG != nil {
			parts = append(parts, fmt.Sprintf("%dg protein", *targets.ProteinG))
		}
		if targets.CarbsG != nil {
			parts = append(parts, fmt.Sprintf("%dg carbs", *targets.CarbsG))
		}
		if targets.FatG != nil {
			parts = append(parts, fmt.Sprintf("%dg fat", *targets.FatG))
		}
		if len(parts) > 0 {
			goalsContext += fmt.Sprintf("\nDaily targets: %s.\n", strings.Join(parts, ", "))
		}
	}

	prompt := fmt.Sprintf(`%sAnalyze the nutritional content of the following meal: "%s"

Please provide a detailed nutritional analysis. You should use the USDA nutrition database (via MCP if available) to get accurate nutritional information for the ingredients.

If the meal text contains a line of the form "barcode: <digits>", call the lookupByBarcode tool with those digits first to identify the packaged food, and base your analysis on the result.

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

Make your best estimate based on typical serving sizes and common preparations if exact details aren't provided.`, goalsContext, event.Description)

	logger.Info("Invoking nutrition agent for analysis")
	response, err := p.aiAgent.InvokeAgent(ctx, logger, prompt)
	if err != nil {
		logger.Error("Failed to invoke agent", "error", err)
		p.failMealAnalysis(ctx, logger, event.JobID, event.MealID, "Failed to analyze meal: "+err.Error())
		return fmt.Errorf("failed to invoke agent: %w", err)
	}

	logger.Info("Agent analysis completed successfully")

	var analysisResult struct {
		Analysis    string                 `json:"analysis"`
		Nutrition   models.NutritionalData `json:"nutrition"`
		RawUSDAData json.RawMessage        `json:"raw_usda_data,omitempty"`
	}

	jsonResponse := util.ExtractJSON(response)
	nonJSONText := util.ExtractNonJSON(response, jsonResponse)

	if jsonResponse == "" {
		// The agent produced prose instead of structured data — typically a
		// legitimate "I couldn't identify this item" (e.g. a barcode no provider
		// recognises), not a system fault. Surface the agent's own explanation to
		// the user and treat the event as handled: re-invoking the agent with the
		// same input would deterministically fail again, so we return nil to avoid
		// pointless (and costly) Lambda async retries.
		logger.Warn("Agent returned no structured data; marking meal analysis as unavailable", "response", response)
		p.failMealAnalysis(ctx, logger, event.JobID, event.MealID, analysisUnavailableMessage(nonJSONText))
		return nil
	}

	logger.Info("Extracted JSON from agent response")
	if nonJSONText != "" {
		logger.Info("Non-JSON text from agent", "text", nonJSONText)
	}

	if unmarshalErr := json.Unmarshal([]byte(jsonResponse), &analysisResult); unmarshalErr != nil {
		logger.Error("Failed to parse nutritional data", "error", unmarshalErr)
		p.failMealAnalysis(ctx, logger, event.JobID, event.MealID, "Failed to parse nutritional data")
		return fmt.Errorf("failed to parse nutritional data: %w", unmarshalErr)
	}

	// Update the existing meal with analysis results
	logger.Info("Updating meal with analysis results")
	if err := p.mealsStore.UpdateWithAnalysis(event.MealID, analysisResult.Analysis, analysisResult.Nutrition, analysisResult.RawUSDAData); err != nil {
		logger.Error("Failed to update meal with analysis", "error", err)
		p.failMealAnalysis(ctx, logger, event.JobID, event.MealID, "Failed to save meal analysis")
		return fmt.Errorf("failed to update meal: %w", err)
	}

	logger.Info("Meal analysis completed successfully")

	// Complete the job if we have one
	if event.JobID != "" {
		resultData := map[string]any{
			"id":               event.MealID,
			"correlation_id":   event.CorrelationID,
			"meal_description": event.Description,
			"eaten_at":         event.EatenAt,
			"analysis":         analysisResult.Analysis,
			"nutrition":        analysisResult.Nutrition,
			"status":           "completed",
		}
		if nonJSONText != "" {
			resultData["agent_message"] = nonJSONText
		}

		resultJSON, _ := json.Marshal(resultData)
		if err := p.jobsStore.Complete(ctx, event.JobID, resultJSON); err != nil {
			logger.Error("Failed to complete job", "error", err)
		}
	}

	logger.Info("Async meal processing completed successfully")
	return nil
}

// analysisUnavailableMessage builds the user-facing failure reason for when the
// agent could not produce structured nutrition data. It prefers the agent's own
// natural-language explanation (e.g. "barcode not found, try entering details
// manually") over a generic fallback so the UI can tell the user what to do next.
func analysisUnavailableMessage(agentText string) string {
	msg := strings.TrimSpace(agentText)
	// The agent emits its user-facing reply inside <answer>…</answer>, preceded by
	// internal reasoning. Surface only the answer text — not the reasoning or the
	// raw tags.
	if start := strings.Index(msg, "<answer>"); start != -1 {
		inner := msg[start+len("<answer>"):]
		if end := strings.Index(inner, "</answer>"); end != -1 {
			inner = inner[:end]
		}
		msg = strings.TrimSpace(inner)
	}
	if msg == "" {
		return "We couldn't identify this item. Try entering the food name and serving size manually."
	}
	return msg
}

// failMealAnalysis marks both the meal and job as failed.
func (p *Processor) failMealAnalysis(ctx context.Context, logger *slog.Logger, jobID string, mealID int, errorMessage string) {
	if err := p.mealsStore.UpdateFailed(mealID, errorMessage); err != nil {
		logger.Error("Failed to mark meal as failed", "error", err)
	}
	if jobID != "" {
		_ = p.jobsStore.Fail(ctx, jobID, errorMessage)
	}
}
