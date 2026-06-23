package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/mr_mattr/nutrits/server/internal/db"
	"github.com/mr_mattr/nutrits/server/internal/middleware"
	"github.com/mr_mattr/nutrits/server/models"
)

const maxGoalsLength = 2000

const (
	maxCalorieTarget = 20000
	maxMacroTarget   = 2000
)

// validateTargets rejects negative or implausibly large target values.
func validateTargets(t *models.GoalTargets) error {
	if t == nil {
		return nil
	}
	check := func(p *int, max int) error {
		if p == nil {
			return nil
		}
		if *p < 0 || *p > max {
			return fmt.Errorf("target out of range")
		}
		return nil
	}
	if err := check(t.Calories, maxCalorieTarget); err != nil {
		return err
	}
	if err := check(t.ProteinG, maxMacroTarget); err != nil {
		return err
	}
	if err := check(t.CarbsG, maxMacroTarget); err != nil {
		return err
	}
	if err := check(t.FatG, maxMacroTarget); err != nil {
		return err
	}
	return nil
}

// GoalsHandler handles user goals operations.
type GoalsHandler struct {
	usersStore *db.UsersStore
}

// NewGoalsHandler creates a new GoalsHandler.
func NewGoalsHandler(usersStore *db.UsersStore) *GoalsHandler {
	return &GoalsHandler{
		usersStore: usersStore,
	}
}

// GetGoals retrieves the current user's goals.
func (h *GoalsHandler) GetGoals(w http.ResponseWriter, r *http.Request) {
	logger := middleware.GetLogger(r.Context())
	userID := middleware.GetUserID(r.Context())

	logger.Info("Fetching user goals", "user_id", userID)

	goals, err := h.usersStore.GetGoals(userID)
	if err != nil {
		if err == sql.ErrNoRows {
			logger.Warn("User not found", "user_id", userID)
			Error(w, http.StatusNotFound, "User not found")
			return
		}
		logger.Error("Failed to get goals", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to retrieve goals")
		return
	}

	targets, err := h.usersStore.GetGoalTargets(r.Context(), userID)
	if err != nil && err != sql.ErrNoRows {
		logger.Error("Failed to get goal targets", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to retrieve goals")
		return
	}
	JSON(w, http.StatusOK, models.GoalsResponse{Goals: goals, Targets: targets})
}

// UpdateGoals updates the current user's goals.
func (h *GoalsHandler) UpdateGoals(w http.ResponseWriter, r *http.Request) {
	logger := middleware.GetLogger(r.Context())
	userID := middleware.GetUserID(r.Context())

	logger.Info("Updating user goals", "user_id", userID)

	var req models.GoalsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		logger.Error("Failed to decode goals request", "error", err)
		Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if len(req.Goals) > maxGoalsLength {
		logger.Warn("Goals text too long", "length", len(req.Goals))
		Error(w, http.StatusBadRequest, "Goals must be less than 2000 characters")
		return
	}

	if err := validateTargets(req.Targets); err != nil {
		logger.Warn("Invalid goal targets", "error", err)
		Error(w, http.StatusBadRequest, "Targets must be non-negative and within range")
		return
	}

	if err := h.usersStore.UpdateGoals(userID, req.Goals); err != nil {
		if err == sql.ErrNoRows {
			logger.Warn("User not found", "user_id", userID)
			Error(w, http.StatusNotFound, "User not found")
			return
		}
		logger.Error("Failed to update goals", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to update goals")
		return
	}

	if req.Targets != nil {
		if err := h.usersStore.UpdateGoalTargets(r.Context(), userID, req.Targets); err != nil {
			logger.Error("Failed to update goal targets", "error", err)
			Error(w, http.StatusInternalServerError, "Failed to update goals")
			return
		}
	}

	logger.Info("Goals updated successfully", "user_id", userID)
	JSON(w, http.StatusOK, models.GoalsResponse{Goals: req.Goals, Targets: req.Targets})
}
