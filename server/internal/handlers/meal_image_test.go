package handlers_test

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/handlers"
	"github.com/mr_mattr/nutrits/server/internal/middleware"
	"github.com/mr_mattr/nutrits/server/models"
)

type stubMealLookup struct {
	meal *models.MealAnalysis
}

func (s *stubMealLookup) GetByID(mealID, userID int) (*models.MealAnalysis, error) {
	return s.meal, nil
}

type stubGetPresigner struct{ url string }

func (s *stubGetPresigner) PresignGet(_ context.Context, _ string, _ time.Duration) (string, error) {
	return s.url, nil
}

func TestMealImageURL_HappyPath(t *testing.T) {
	lookup := &stubMealLookup{meal: &models.MealAnalysis{
		ID: 5, UserID: 7,
		ImageS3Key: sql.NullString{String: "meal-images/7/abc.jpg", Valid: true},
	}}
	h := handlers.NewMealImageHandler(lookup, &stubGetPresigner{url: "https://signed/abc.jpg"})

	req := httptest.NewRequest(http.MethodGet, "/meals/5/image-url", nil).
		WithContext(middleware.WithUserID(context.Background(), 7))
	req.SetPathValue("id", "5")
	w := httptest.NewRecorder()
	h.GetImageURL(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestMealImageURL_NotFoundForMealWithoutImage(t *testing.T) {
	lookup := &stubMealLookup{meal: &models.MealAnalysis{ID: 5, UserID: 7}}
	h := handlers.NewMealImageHandler(lookup, &stubGetPresigner{url: "x"})
	req := httptest.NewRequest(http.MethodGet, "/meals/5/image-url", nil).
		WithContext(middleware.WithUserID(context.Background(), 7))
	req.SetPathValue("id", "5")
	w := httptest.NewRecorder()
	h.GetImageURL(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("status=%d, want 404", w.Code)
	}
}
