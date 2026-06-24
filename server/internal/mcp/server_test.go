package mcp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/mr_mattr/nutrits/server/internal/middleware"
	"github.com/mr_mattr/nutrits/server/models"
)

type fakeMealLogger struct {
	called           bool
	gotUserID        int
	gotCorrelationID string
	gotDescription   string
	gotEatenAt       time.Time
	gotNutrition     models.NutritionalData
	mealID           int
	err              error
}

func (f *fakeMealLogger) InsertCompleted(ctx context.Context, userID int, correlationID, description string, eatenAt time.Time, n models.NutritionalData) (int, error) {
	f.called = true
	f.gotUserID = userID
	f.gotCorrelationID = correlationID
	f.gotDescription = description
	f.gotEatenAt = eatenAt
	f.gotNutrition = n
	return f.mealID, f.err
}

func validInput() LogMealInput {
	return LogMealInput{
		Description: "oatmeal", Calories: 300, ProteinG: 10, CarbohydratesG: 50, FatG: 5,
		FiberG: 8, SugarG: 1, SaturatedFatG: 1, SodiumMg: 0, CholesterolMg: 0,
		VitaminAMcg: 0, VitaminCMg: 0, VitaminDMcg: 0, CalciumMg: 20, IronMg: 2, PotassiumMg: 150,
	}
}

func ctxWithUser(id int) context.Context {
	return middleware.WithUserID(context.Background(), id)
}

func TestLogMeal_Success(t *testing.T) {
	fake := &fakeMealLogger{mealID: 42}
	tool := &logMealTool{meals: fake}
	res, out, err := tool.handle(ctxWithUser(7), nil, validInput())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.MealID != 42 || out.Status != "completed" {
		t.Fatalf("unexpected output: %+v", out)
	}
	if !fake.called || fake.gotUserID != 7 || fake.gotDescription != "oatmeal" {
		t.Fatalf("InsertCompleted not called correctly: %+v", fake)
	}
	if !strings.HasPrefix(fake.gotCorrelationID, "mcp-") {
		t.Fatalf("expected mcp- correlation id, got %q", fake.gotCorrelationID)
	}
	if res == nil || len(res.Content) == 0 {
		t.Fatal("expected text content in result")
	}
}

func TestLogMeal_DefaultsEatenAtToNow(t *testing.T) {
	fake := &fakeMealLogger{mealID: 1}
	tool := &logMealTool{meals: fake}
	before := time.Now().Add(-time.Second)
	if _, _, err := tool.handle(ctxWithUser(1), nil, validInput()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fake.gotEatenAt.Before(before) {
		t.Fatalf("expected eaten_at defaulted to ~now, got %v", fake.gotEatenAt)
	}
}

func TestLogMeal_UsesProvidedEatenAt(t *testing.T) {
	fake := &fakeMealLogger{mealID: 1}
	tool := &logMealTool{meals: fake}
	in := validInput()
	ts := "2026-01-02T15:04:05Z"
	in.EatenAt = &ts
	if _, _, err := tool.handle(ctxWithUser(1), nil, in); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fake.gotEatenAt.UTC().Format(time.RFC3339) != ts {
		t.Fatalf("want eaten_at %s, got %v", ts, fake.gotEatenAt)
	}
}

func TestLogMeal_Unauthenticated(t *testing.T) {
	fake := &fakeMealLogger{}
	tool := &logMealTool{meals: fake}
	if _, _, err := tool.handle(context.Background(), nil, validInput()); err == nil {
		t.Fatal("expected error when no user id in context")
	}
	if fake.called {
		t.Fatal("InsertCompleted must not be called when unauthenticated")
	}
}

func TestLogMeal_NegativeNutrientRejected(t *testing.T) {
	in := validInput()
	in.SodiumMg = -1
	fake := &fakeMealLogger{}
	tool := &logMealTool{meals: fake}
	if _, _, err := tool.handle(ctxWithUser(1), nil, in); err == nil {
		t.Fatal("expected validation error for negative nutrient")
	}
	if fake.called {
		t.Fatal("InsertCompleted must not be called on invalid input")
	}
}

func TestLogMeal_EmptyDescriptionRejected(t *testing.T) {
	in := validInput()
	in.Description = ""
	tool := &logMealTool{meals: &fakeMealLogger{}}
	if _, _, err := tool.handle(ctxWithUser(1), nil, in); err == nil {
		t.Fatal("expected validation error for empty description")
	}
}

func TestLogMeal_BadEatenAtRejected(t *testing.T) {
	in := validInput()
	bad := "not-a-date"
	in.EatenAt = &bad
	tool := &logMealTool{meals: &fakeMealLogger{}}
	if _, _, err := tool.handle(ctxWithUser(1), nil, in); err == nil {
		t.Fatal("expected validation error for bad eaten_at")
	}
}

func TestLogMeal_ZeroNutrientsAccepted(t *testing.T) {
	in := validInput()
	in.Calories = 0
	in.VitaminDMcg = 0
	fake := &fakeMealLogger{mealID: 5}
	tool := &logMealTool{meals: fake}
	if _, _, err := tool.handle(ctxWithUser(1), nil, in); err != nil {
		t.Fatalf("zero nutrient values should be accepted: %v", err)
	}
}

func TestLogMeal_DBErrorReturnsError(t *testing.T) {
	fake := &fakeMealLogger{err: errors.New("db down")}
	tool := &logMealTool{meals: fake}
	_, _, err := tool.handle(ctxWithUser(1), nil, validInput())
	if err == nil {
		t.Fatal("expected error when InsertCompleted fails")
	}
	if strings.Contains(err.Error(), "db down") {
		t.Fatalf("internal DB error leaked to caller: %v", err)
	}
}

func TestLogMeal_TooLongDescriptionRejected(t *testing.T) {
	in := validInput()
	in.Description = strings.Repeat("x", maxDescriptionLength+1)
	fake := &fakeMealLogger{}
	tool := &logMealTool{meals: fake}
	if _, _, err := tool.handle(ctxWithUser(1), nil, in); err == nil {
		t.Fatal("expected validation error for over-long description")
	}
	if fake.called {
		t.Fatal("InsertCompleted must not be called on invalid input")
	}
}

// Locks the core contract: description + all 15 nutrients required; eaten_at optional.
func TestLogMealInput_SchemaRequiredFields(t *testing.T) {
	schema, err := jsonschema.For[LogMealInput](nil)
	if err != nil {
		t.Fatalf("infer schema: %v", err)
	}
	required := map[string]bool{}
	for _, r := range schema.Required {
		required[r] = true
	}
	for _, f := range []string{
		"description", "calories", "protein_g", "carbohydrates_g", "fat_g", "fiber_g",
		"sugar_g", "saturated_fat_g", "sodium_mg", "cholesterol_mg", "vitamin_a_mcg",
		"vitamin_c_mg", "vitamin_d_mcg", "calcium_mg", "iron_mg", "potassium_mg",
	} {
		if !required[f] {
			t.Errorf("expected %q to be required", f)
		}
	}
	if required["eaten_at"] {
		t.Error("eaten_at should be optional")
	}
}
