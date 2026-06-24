//go:build integrationTest

package db_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/mr_mattr/nutrits/server/internal/db"
	"github.com/mr_mattr/nutrits/server/models"
)

func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	sqlDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	if err := sqlDB.Ping(); err != nil {
		t.Fatalf("db.Ping: %v", err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	return sqlDB
}

func createTestUser(t *testing.T, sqlDB *sql.DB) int {
	t.Helper()
	email := fmt.Sprintf("test-%d@example.com", time.Now().UnixNano())
	var userID int
	err := sqlDB.QueryRow(`
		INSERT INTO users (email, password_hash)
		VALUES ($1, $2)
		RETURNING id`,
		email, "not-a-real-hash",
	).Scan(&userID)
	if err != nil {
		t.Fatalf("createTestUser: %v", err)
	}
	t.Cleanup(func() {
		sqlDB.Exec(`DELETE FROM users WHERE id = $1`, userID)
	})
	return userID
}

func TestMealsStore_ImageS3KeyRoundTrip(t *testing.T) {
	ctx := context.Background()
	sqlDB := newTestDB(t)
	store := db.NewMealsStore(sqlDB)

	userID := createTestUser(t, sqlDB)
	mealID, err := store.InsertPendingWithImage(ctx, userID, "corr-1", "test meal", "meal-images/1/abc.jpg", time.Now())
	if err != nil {
		t.Fatalf("InsertPendingWithImage: %v", err)
	}

	meal, err := store.GetByID(mealID, userID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if meal == nil {
		t.Fatal("meal not found")
	}
	if meal.ImageS3Key.String != "meal-images/1/abc.jpg" {
		t.Errorf("image_s3_key = %q, want %q", meal.ImageS3Key.String, "meal-images/1/abc.jpg")
	}
}

func TestMealsStore_InsertCompleted(t *testing.T) {
	ctx := context.Background()
	sqlDB := newTestDB(t)
	store := db.NewMealsStore(sqlDB)
	userID := createTestUser(t, sqlDB)

	n := models.NutritionalData{
		Calories: 250, Protein: 12, Carbohydrates: 30, Fat: 8,
		Fiber: 4, Sugar: 2, SaturatedFat: 1, Sodium: 0, Cholesterol: 0,
		VitaminA: 0, VitaminC: 0, VitaminD: 0, Calcium: 100, Iron: 1, Potassium: 200,
	}
	mealID, err := store.InsertCompleted(ctx, userID, "mcp-test", "grilled chicken", time.Now(), n)
	if err != nil {
		t.Fatalf("InsertCompleted: %v", err)
	}

	meal, err := store.GetByID(mealID, userID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if meal == nil {
		t.Fatal("expected meal to exist")
	}
	if meal.Status != db.MealStatusCompleted {
		t.Fatalf("want status completed, got %s", meal.Status)
	}
	if meal.Analysis.String != db.MealAnalysisMarkerMCP {
		t.Fatalf("want analysis marker, got %q", meal.Analysis.String)
	}
	if meal.Nutrition.Calories != 250 || meal.Nutrition.Calcium != 100 {
		t.Fatalf("nutrients not persisted: %+v", meal.Nutrition)
	}
}

// TestMealsStore_GetByID_NullNutrition reproduces the production bug where
// GetByID failed on meals with NULL nutrition columns (pending/failed meals never
// get nutrition written). Symptom observed in prod:
//
//	Scan error on column index 7, name "calories": converting NULL to float64 is unsupported
//
// GetByID must COALESCE the nutrition columns (like GetUserMeals) so a
// not-yet-analysed meal reads back with zeroed nutrition instead of erroring.
func TestMealsStore_GetByID_NullNutrition(t *testing.T) {
	sqlDB := newTestDB(t)
	store := db.NewMealsStore(sqlDB)

	userID := createTestUser(t, sqlDB)
	// A pending meal has NULL calories/protein/etc. — none of the nutrition
	// columns have been populated yet.
	mealID, err := store.InsertPending(userID, "corr-null", "unanalysed meal", time.Now())
	if err != nil {
		t.Fatalf("InsertPending: %v", err)
	}

	meal, err := store.GetByID(mealID, userID)
	if err != nil {
		t.Fatalf("GetByID on meal with NULL nutrition: %v", err)
	}
	if meal == nil {
		t.Fatal("meal not found")
	}
	if meal.Nutrition.Calories != 0 {
		t.Errorf("Calories = %v, want 0 for unanalysed meal", meal.Nutrition.Calories)
	}
}
