package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mr_mattr/nutrits/server/internal/handlers"
	"github.com/mr_mattr/nutrits/server/internal/middleware"
)

// TestAnalyzeMeal_OwnershipCheck verifies that AnalyzeMeal rejects image_s3_key values
// that do not belong to the authenticated user, before making any DB calls.
// The handler is constructed with nil stores because the ownership check (an early-return
// path) is guaranteed to fire before any store method is invoked.
func TestAnalyzeMeal_OwnershipCheck(t *testing.T) {
	// nil stores are safe here: the ownership-check early-return fires before any store call.
	h := handlers.NewMealsHandler(nil, nil, nil)

	tests := []struct {
		name       string
		userID     int
		imageS3Key string
		wantStatus int
	}{
		{
			name:       "rejects key owned by another user",
			userID:     42,
			imageS3Key: "meal-images/99/abc.jpg",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "rejects key with malformed path",
			userID:     42,
			imageS3Key: "other-bucket/42/abc.jpg",
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			body, _ := json.Marshal(map[string]any{
				"description":  "Chicken and rice",
				"image_s3_key": tc.imageS3Key,
			})
			req := httptest.NewRequest(http.MethodPost, "/analyze-meal", bytes.NewReader(body)).
				WithContext(middleware.WithUserID(context.Background(), tc.userID))
			w := httptest.NewRecorder()

			h.AnalyzeMeal(w, req)

			if w.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d; body=%s", w.Code, tc.wantStatus, w.Body.String())
			}
		})
	}
}
