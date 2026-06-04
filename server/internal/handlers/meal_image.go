package handlers

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/middleware"
	"github.com/mr_mattr/nutrits/server/models"
)

const presignGetTTL = 10 * time.Minute

// MealLookup is the subset of MealsStore used here.
type MealLookup interface {
	GetByID(mealID, userID int) (*models.MealAnalysis, error)
}

// GetPresigner is the subset of storage.S3 used here.
type GetPresigner interface {
	PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
}

// MealImageHandler issues presigned GET URLs for an existing meal's image.
type MealImageHandler struct {
	meals   MealLookup
	presign GetPresigner
}

func NewMealImageHandler(meals MealLookup, presign GetPresigner) *MealImageHandler {
	return &MealImageHandler{meals: meals, presign: presign}
}

// GetImageURL handles GET /meals/{id}/image-url.
func (h *MealImageHandler) GetImageURL(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	userID := middleware.GetUserID(ctx)

	mealID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || mealID <= 0 {
		Error(w, http.StatusBadRequest, "Invalid meal id")
		return
	}

	meal, err := h.meals.GetByID(mealID, userID)
	if err != nil {
		logger.Error("lookup meal failed", "error", err, "meal_id", mealID)
		Error(w, http.StatusInternalServerError, "Failed to load meal")
		return
	}
	if meal == nil || !meal.ImageS3Key.Valid || meal.ImageS3Key.String == "" {
		Error(w, http.StatusNotFound, "Meal has no image")
		return
	}

	url, err := h.presign.PresignGet(ctx, meal.ImageS3Key.String, presignGetTTL)
	if err != nil {
		logger.Error("presign get failed", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to create image URL")
		return
	}

	expiresAt := time.Now().Add(presignGetTTL).UTC().Format(time.RFC3339)
	JSON(w, http.StatusOK, map[string]string{"url": url, "expires_at": expiresAt})
}
