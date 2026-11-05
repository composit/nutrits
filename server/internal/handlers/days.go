package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/middleware"
)

// dayLayout is the wire format for calendar dates (the client's local date).
const dayLayout = "2006-01-02"

// completeDaysStore is the DaysStore subset the handlers depend on.
type completeDaysStore interface {
	ListComplete(ctx context.Context, userID int, from, to time.Time) ([]time.Time, error)
	SetComplete(ctx context.Context, userID int, day time.Time, complete bool) error
}

// DaysHandler handles per-day flags such as marking a day complete.
type DaysHandler struct {
	store completeDaysStore
}

// NewDaysHandler creates a DaysHandler.
func NewDaysHandler(store completeDaysStore) *DaysHandler {
	return &DaysHandler{store: store}
}

type setCompleteRequest struct {
	Date     string `json:"date"`
	Complete *bool  `json:"complete"`
}

type completeDaysResponse struct {
	Days []string `json:"days"`
}

// ListComplete returns every day the user has marked complete.
func (h *DaysHandler) ListComplete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	userID := middleware.GetUserID(ctx)

	resp, err := h.listResponse(ctx, userID)
	if err != nil {
		logger.Error("Failed to list complete days", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to list complete days")
		return
	}
	JSON(w, http.StatusOK, resp)
}

// SetComplete marks or unmarks a day as complete and returns the updated list.
func (h *DaysHandler) SetComplete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	userID := middleware.GetUserID(ctx)

	var req setCompleteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		logger.Warn("Failed to decode complete day request", "error", err)
		Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	day, err := time.Parse(dayLayout, req.Date)
	if err != nil {
		logger.Warn("Invalid complete day date", "date", req.Date)
		Error(w, http.StatusBadRequest, "date must be YYYY-MM-DD")
		return
	}
	if req.Complete == nil {
		Error(w, http.StatusBadRequest, "complete is required")
		return
	}

	if err := h.store.SetComplete(ctx, userID, day, *req.Complete); err != nil {
		logger.Error("Failed to set complete day", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to update day")
		return
	}
	logger.Info("Complete day updated", "user_id", userID, "date", req.Date, "complete", *req.Complete)

	resp, err := h.listResponse(ctx, userID)
	if err != nil {
		logger.Error("Failed to list complete days", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to list complete days")
		return
	}
	JSON(w, http.StatusOK, resp)
}

// listResponse loads all of the user's complete days as wire-format dates.
func (h *DaysHandler) listResponse(ctx context.Context, userID int) (completeDaysResponse, error) {
	days, err := h.store.ListComplete(ctx, userID, time.Time{}, time.Time{})
	if err != nil {
		return completeDaysResponse{}, err
	}
	out := make([]string, len(days))
	for i, d := range days {
		out[i] = d.Format(dayLayout)
	}
	return completeDaysResponse{Days: out}, nil
}
