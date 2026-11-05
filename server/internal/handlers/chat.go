// Package handlers provides HTTP request handlers for API endpoints.
package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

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
	usersStore *db.UsersStore
	daysStore  completeDaysStore
	aiAgent    *ai.NutritionAgent
}

// NewChatHandler creates a new ChatHandler.
func NewChatHandler(mealsStore *db.MealsStore, usersStore *db.UsersStore, daysStore completeDaysStore, aiAgent *ai.NutritionAgent) *ChatHandler {
	return &ChatHandler{
		mealsStore: mealsStore,
		usersStore: usersStore,
		daysStore:  daysStore,
		aiAgent:    aiAgent,
	}
}

// ChatMealHistory allows users to chat with their meal history data.
func (h *ChatHandler) ChatMealHistory(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	logger.Info("Processing meal history chat request")

	userID := middleware.GetUserID(ctx)

	var chatReq models.ChatMealRequest
	if err := json.NewDecoder(r.Body).Decode(&chatReq); err != nil {
		logger.Error("Failed to unmarshal chat request body", "error", err)
		Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if chatReq.Question == "" {
		logger.Warn("Empty question provided")
		Error(w, http.StatusBadRequest, "Question is required")
		return
	}

	if len(chatReq.Question) > maxChatQuestionLength {
		logger.Warn("Chat question too long", "length", len(chatReq.Question))
		Error(w, http.StatusBadRequest, "Question must be less than 1000 characters")
		return
	}

	meals, err := h.mealsStore.GetUserMeals(userID, MealHistoryLimit)
	if err != nil {
		logger.Error("Failed to query meal history for chat", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to query meal history")
		return
	}

	// Load user's timezone, default to UTC if not provided or invalid
	var userLoc *time.Location = time.UTC
	if chatReq.Timezone != "" {
		loc, err := time.LoadLocation(chatReq.Timezone)
		if err != nil {
			logger.Warn("Invalid timezone provided, using UTC", "timezone", chatReq.Timezone, "error", err)
		} else {
			userLoc = loc
		}
	}

	mealSummary := make([]map[string]any, len(meals))
	for i, meal := range meals {
		// Convert eaten_at to user's timezone and format as human-readable string
		localTime := meal.EatenAt.In(userLoc)
		mealSummary[i] = map[string]any{
			"description": meal.MealDescription,
			"eaten_at":    localTime.Format("2006-01-02 3:04 PM (Mon)"),
			"nutrition":   meal.Nutrition,
			"analysis":    meal.Analysis,
		}
	}

	// Fetch user goals for context
	userGoals, err := h.usersStore.GetGoals(userID)
	if err != nil {
		logger.Warn("Failed to fetch user goals, continuing without them", "error", err)
	}

	// Build goals context if available
	var goalsContext string
	if userGoals != "" {
		goalsContext = fmt.Sprintf(`
USER'S NUTRITION GOALS AND PRIORITIES:
%s

`, userGoals)
	}

	// Fetch days the user marked complete within the meal history's date range.
	// The context is left out entirely if they can't be loaded, rather than
	// telling the agent that no day is complete.
	var completeDays []time.Time
	completeContext := ""
	if from, to, ok := completeDaysWindow(ctx, meals, userLoc, time.Now()); ok {
		completeDays, err = h.daysStore.ListComplete(ctx, userID, from, to)
		if err != nil {
			logger.Warn("Failed to fetch complete days, continuing without them", "error", err)
			completeDays = nil
		} else {
			completeContext = completeDaysContext(ctx, completeDays)
		}
	}

	// Build timezone context
	timezoneContext := ""
	if chatReq.Timezone != "" {
		timezoneContext = fmt.Sprintf("All times shown are in the user's local timezone (%s).\n", chatReq.Timezone)
	}

	mealData, _ := json.MarshalIndent(mealSummary, "", "  ")
	prompt := fmt.Sprintf(`Here is a user's meal history data followed by their question about it:
%s%s%s
MEAL HISTORY (%d meals):
%s

USER QUESTION: %s

Please analyze the meal history and provide helpful insights to answer the user's question. Be specific and reference actual data from the meals when possible. If you can identify patterns, trends, or make recommendations based on the data, please include them. When relevant, consider the user's goals and priorities in your response. Focus on being helpful and informative.`, goalsContext, timezoneContext, completeContext, len(meals), string(mealData), chatReq.Question)

	logger.Info("Invoking nutrition agent for meal history chat analysis", "question_length", len(chatReq.Question), "meals_count", len(meals))
	response, err := h.aiAgent.InvokeAgent(ctx, logger, prompt)
	if err != nil {
		logger.Error("Failed to invoke agent for chat", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to analyze meal history")
		return
	}

	logger.Info("Agent meal history chat analysis completed successfully")

	JSON(w, http.StatusOK, map[string]any{
		"question":       chatReq.Question,
		"response":       response,
		"meals_analyzed": len(meals),
		"complete_days":  len(completeDays),
	})
}

// completeDaysWindow returns the local calendar dates spanned by the meal
// history: from the oldest meal's date to today, both in loc. Dates are returned
// as midnight UTC so their YYYY-MM-DD matches the local date. ok is false when
// there are no meals.
func completeDaysWindow(ctx context.Context, meals []models.MealAnalysis, loc *time.Location, now time.Time) (from, to time.Time, ok bool) {
	if len(meals) == 0 {
		return time.Time{}, time.Time{}, false
	}
	oldest := meals[0].EatenAt
	for _, m := range meals[1:] {
		if m.EatenAt.Before(oldest) {
			oldest = m.EatenAt
		}
	}
	return localDate(ctx, oldest, loc), localDate(ctx, now, loc), true
}

// localDate returns t's calendar date in loc as midnight UTC.
func localDate(ctx context.Context, t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// completeDaysContext builds the prompt block listing days the user marked as
// complete. Days are incomplete by default, so with none marked the block says
// that no day's totals can be taken as full-day intake.
func completeDaysContext(ctx context.Context, days []time.Time) string {
	if len(days) == 0 {
		return "\nCOMPLETE DAYS: none. The user has not marked any day as fully logged, so no day's logged totals are known to be full-day intake. Caveat any daily averages or weekly totals accordingly and do not infer under-eating from them.\n"
	}
	var b strings.Builder
	b.WriteString("\nCOMPLETE DAYS (the user confirmed every meal was logged on these days; only their totals are full-day intake):\n")
	for _, d := range days {
		fmt.Fprintf(&b, "- %s\n", d.Format("2006-01-02 (Mon)"))
	}
	b.WriteString("Any other day may be missing meals. Base daily averages and weekly totals on the complete days, or clearly caveat other days; do not infer under-eating from days not listed.\n")
	return b.String()
}
