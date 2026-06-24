// Package mcp implements a Model Context Protocol server exposing a log_meal tool that
// persists a caller-supplied meal directly, without any Bedrock analysis.
package mcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mr_mattr/nutrits/server/internal/middleware"
	"github.com/mr_mattr/nutrits/server/models"
)

const maxDescriptionLength = 2000

// mealLogger is the subset of db.MealsStore the log_meal tool depends on.
type mealLogger interface {
	InsertCompleted(ctx context.Context, userID int, correlationID, description string, eatenAt time.Time, n models.NutritionalData) (int, error)
}

// LogMealInput is the typed argument schema for the log_meal tool. Nutrient fields are plain
// float64 so the SDK infers them as required (and validates presence before the handler);
// eaten_at is a pointer with ",omitempty" so it is inferred as optional.
type LogMealInput struct {
	Description    string  `json:"description" jsonschema:"the meal description, stored verbatim and never analyzed"`
	Calories       float64 `json:"calories" jsonschema:"total calories (kcal)"`
	ProteinG       float64 `json:"protein_g" jsonschema:"protein in grams"`
	CarbohydratesG float64 `json:"carbohydrates_g" jsonschema:"carbohydrates in grams"`
	FatG           float64 `json:"fat_g" jsonschema:"fat in grams"`
	FiberG         float64 `json:"fiber_g" jsonschema:"fiber in grams"`
	SugarG         float64 `json:"sugar_g" jsonschema:"sugar in grams"`
	SaturatedFatG  float64 `json:"saturated_fat_g" jsonschema:"saturated fat in grams"`
	SodiumMg       float64 `json:"sodium_mg" jsonschema:"sodium in milligrams"`
	CholesterolMg  float64 `json:"cholesterol_mg" jsonschema:"cholesterol in milligrams"`
	VitaminAMcg    float64 `json:"vitamin_a_mcg" jsonschema:"vitamin A in micrograms"`
	VitaminCMg     float64 `json:"vitamin_c_mg" jsonschema:"vitamin C in milligrams"`
	VitaminDMcg    float64 `json:"vitamin_d_mcg" jsonschema:"vitamin D in micrograms"`
	CalciumMg      float64 `json:"calcium_mg" jsonschema:"calcium in milligrams"`
	IronMg         float64 `json:"iron_mg" jsonschema:"iron in milligrams"`
	PotassiumMg    float64 `json:"potassium_mg" jsonschema:"potassium in milligrams"`
	EatenAt        *string `json:"eaten_at,omitempty" jsonschema:"RFC3339 timestamp when the meal was eaten; defaults to now"`
}

// LogMealOutput is the structured result of the log_meal tool.
type LogMealOutput struct {
	MealID int    `json:"meal_id"`
	Status string `json:"status"`
}

type logMealTool struct {
	meals mealLogger
}

func (t *logMealTool) handle(ctx context.Context, _ *mcp.CallToolRequest, in LogMealInput) (*mcp.CallToolResult, LogMealOutput, error) {
	userID := middleware.GetUserID(ctx)
	if userID == 0 {
		return nil, LogMealOutput{}, errors.New("unauthenticated: no user in context")
	}
	if err := validateInput(in); err != nil {
		return nil, LogMealOutput{}, err
	}

	eatenAt := time.Now()
	if in.EatenAt != nil && *in.EatenAt != "" {
		parsed, err := time.Parse(time.RFC3339, *in.EatenAt)
		if err != nil {
			return nil, LogMealOutput{}, fmt.Errorf("invalid eaten_at: must be an RFC3339 timestamp (%v)", err)
		}
		eatenAt = parsed
	}

	correlationID := newCorrelationID()
	mealID, err := t.meals.InsertCompleted(ctx, userID, correlationID, in.Description, eatenAt, toNutritionalData(in))
	if err != nil {
		// The DB error detail is not surfaced to the MCP client; log it server-side for tracing.
		middleware.GetLogger(ctx).Error("log_meal: failed to save meal",
			"error", err, "user_id", userID, "correlation_id", correlationID)
		return nil, LogMealOutput{}, errors.New("failed to save meal")
	}

	out := LogMealOutput{MealID: mealID, Status: "completed"}
	text := fmt.Sprintf("Logged: %s — %.0f kcal", in.Description, in.Calories)
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, out, nil
}

func validateInput(in LogMealInput) error {
	if in.Description == "" {
		return errors.New("description is required")
	}
	if len(in.Description) > maxDescriptionLength {
		return fmt.Errorf("description must be at most %d characters", maxDescriptionLength)
	}
	for _, f := range []struct {
		name string
		val  float64
	}{
		{"calories", in.Calories}, {"protein_g", in.ProteinG}, {"carbohydrates_g", in.CarbohydratesG},
		{"fat_g", in.FatG}, {"fiber_g", in.FiberG}, {"sugar_g", in.SugarG},
		{"saturated_fat_g", in.SaturatedFatG}, {"sodium_mg", in.SodiumMg}, {"cholesterol_mg", in.CholesterolMg},
		{"vitamin_a_mcg", in.VitaminAMcg}, {"vitamin_c_mg", in.VitaminCMg}, {"vitamin_d_mcg", in.VitaminDMcg},
		{"calcium_mg", in.CalciumMg}, {"iron_mg", in.IronMg}, {"potassium_mg", in.PotassiumMg},
	} {
		if f.val < 0 {
			return fmt.Errorf("%s must be >= 0", f.name)
		}
	}
	return nil
}

func toNutritionalData(in LogMealInput) models.NutritionalData {
	return models.NutritionalData{
		Calories:      in.Calories,
		Protein:       in.ProteinG,
		Carbohydrates: in.CarbohydratesG,
		Fat:           in.FatG,
		Fiber:         in.FiberG,
		Sugar:         in.SugarG,
		SaturatedFat:  in.SaturatedFatG,
		Sodium:        in.SodiumMg,
		Cholesterol:   in.CholesterolMg,
		VitaminA:      in.VitaminAMcg,
		VitaminC:      in.VitaminCMg,
		VitaminD:      in.VitaminDMcg,
		Calcium:       in.CalciumMg,
		Iron:          in.IronMg,
		Potassium:     in.PotassiumMg,
	}
}

func newCorrelationID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "mcp-unknown"
	}
	return "mcp-" + hex.EncodeToString(b)
}

// NewServer builds an MCP server exposing the single log_meal tool.
func NewServer(meals mealLogger) *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "nutrits-meal-logger", Version: "1.0.0"}, nil)
	tool := &logMealTool{meals: meals}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "log_meal",
		Description: "Save a meal with its nutrition directly to the user's history. The description is stored verbatim and is NOT analyzed or modified.",
	}, tool.handle)
	return srv
}
