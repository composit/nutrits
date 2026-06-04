package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/mr_mattr/nutrits/server/internal/middleware"
)

// ObjectStore is the subset of storage.S3 the describe handler uses. Defined as an
// interface for testability.
type ObjectStore interface {
	GetObject(ctx context.Context, key string) (body []byte, contentType string, err error)
}

// VisionDescriber is the subset of ai.VisionAgent the handler depends on.
type VisionDescriber interface {
	DescribeMeal(ctx context.Context, logger *slog.Logger, imageBytes []byte, contentType, userText string) (string, error)
}

// DescribeHandler handles POST /describe-meal-image.
type DescribeHandler struct {
	objects ObjectStore
	vision  VisionDescriber
}

// NewDescribeHandler constructs a DescribeHandler.
func NewDescribeHandler(objects ObjectStore, vision VisionDescriber) *DescribeHandler {
	return &DescribeHandler{objects: objects, vision: vision}
}

type describeRequest struct {
	S3Key    string `json:"s3_key"`
	UserText string `json:"user_text,omitempty"`
}

// Describe handles POST /describe-meal-image.
func (h *DescribeHandler) Describe(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)

	var req describeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	userID := middleware.GetUserID(ctx)
	if !ownsKey(req.S3Key, userID) {
		logger.Warn("describe rejected: s3_key not owned by caller", "s3_key", req.S3Key, "user_id", userID)
		Error(w, http.StatusBadRequest, "Invalid s3_key")
		return
	}

	imageBytes, contentType, err := h.objects.GetObject(ctx, req.S3Key)
	if err != nil {
		logger.Error("failed to read image from S3", "error", err, "s3_key", req.S3Key)
		Error(w, http.StatusBadRequest, "Image not found")
		return
	}

	desc, err := h.vision.DescribeMeal(ctx, logger, imageBytes, contentType, req.UserText)
	if err != nil {
		logger.Error("vision call failed", "error", err)
		Error(w, http.StatusBadGateway, "Failed to analyze image")
		return
	}

	JSON(w, http.StatusOK, map[string]string{"description": desc})
}

// ownsKey returns true iff key has the form "meal-images/<userID>/...".
// Reused by AnalyzeMeal to validate image_s3_key ownership.
func ownsKey(key string, userID int) bool {
	prefix := fmt.Sprintf("meal-images/%d/", userID)
	return strings.HasPrefix(key, prefix)
}
