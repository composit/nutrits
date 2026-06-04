package nutrition_test

import (
	"encoding/json"
	"testing"

	"github.com/mr_mattr/nutrits/server/internal/nutrition"
)

func TestNormalizedFood_JSONRoundTrip(t *testing.T) {
	t.Parallel()

	in := nutrition.NormalizedFood{
		Source:     nutrition.SourceUSDA,
		SourceID:   "171688",
		Name:       "Apple, raw",
		FoodType:   nutrition.FoodTypeGeneric,
		Nutrition:  nutrition.Nutrients{Kcal: ptr(52.0), ProteinG: ptr(0.26), CarbsG: ptr(13.8), FatG: ptr(0.17)},
		Confidence: nutrition.ConfidenceMedium,
		MatchScore: 0.85,
	}

	b, err := json.Marshal(in)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var out nutrition.NormalizedFood
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out.SourceID != in.SourceID || *out.Nutrition.Kcal != 52.0 {
		t.Fatalf("round-trip mismatch: got %+v", out)
	}
}

func ptr[T any](v T) *T { return &v }
