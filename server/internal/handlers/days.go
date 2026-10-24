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

// incompleteDaysStore is the DaysStore subset the handlers depend on.
type incompleteDaysStore interface {
	ListIncomplete(ctx context.Context, userID int, from, to time.Time) ([]time.Time, error)
	SetIncomplete(ctx context.Context, userID int, day time.Time, incomplete bool) error
}

// DaysHandler handles per-day flags such as marking a day incomplete.
type DaysHandler struct {
	store incompleteDaysStore
}

// NewDaysHandler creates a DaysHandler.
func NewDaysHandler(store incompleteDaysStore) *DaysHandler {
	return &DaysHandler{store: store}
}

type setIncompleteRequest struct {
	Date       string `json:"date"`
	Incomplete *bool  `json:"incomplete"`
}

type incompleteDaysResponse struct {
	Days []string `json:"days"`
}

// ListIncomplete returns every day the user has marked incomplete.
func (h *DaysHandler) ListIncomplete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	userID := middleware.GetUserID(ctx)

	resp, err := h.listResponse(ctx, userID)
	if err != nil {
		logger.Error("Failed to list incomplete days", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to list incomplete days")
		return
	}
	JSON(w, http.StatusOK, resp)
}

// SetIncomplete marks or unmarks a day as incomplete and returns the updated list.
func (h *DaysHandler) SetIncomplete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	userID := middleware.GetUserID(ctx)

	var req setIncompleteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		logger.Warn("Failed to decode incomplete day request", "error", err)
		Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	day, err := time.Parse(dayLayout, req.Date)
	if err != nil {
		logger.Warn("Invalid incomplete day date", "date", req.Date)
		Error(w, http.StatusBadRequest, "date must be YYYY-MM-DD")
		return
	}
	if req.Incomplete == nil {
		Error(w, http.StatusBadRequest, "incomplete is required")
		return
	}

	if err := h.store.SetIncomplete(ctx, userID, day, *req.Incomplete); err != nil {
		logger.Error("Failed to set incomplete day", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to update day")
		return
	}
	logger.Info("Incomplete day updated", "user_id", userID, "date", req.Date, "incomplete", *req.Incomplete)

	resp, err := h.listResponse(ctx, userID)
	if err != nil {
		logger.Error("Failed to list incomplete days", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to list incomplete days")
		return
	}
	JSON(w, http.StatusOK, resp)
}

// listResponse loads all of the user's incomplete days as wire-format dates.
func (h *DaysHandler) listResponse(ctx context.Context, userID int) (incompleteDaysResponse, error) {
	days, err := h.store.ListIncomplete(ctx, userID, time.Time{}, time.Time{})
	if err != nil {
		return incompleteDaysResponse{}, err
	}
	out := make([]string, len(days))
	for i, d := range days {
		out[i] = d.Format(dayLayout)
	}
	return incompleteDaysResponse{Days: out}, nil
}
