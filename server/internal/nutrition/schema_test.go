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

func TestScoreConfidence(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		n    nutrition.Nutrients
		want nutrition.Confidence
	}{
		{
			name: "all four macros plus two micros → high",
			n: nutrition.Nutrients{
				Kcal: ptr(50.0), ProteinG: ptr(1.0), CarbsG: ptr(10.0), FatG: ptr(0.5),
				FiberG: ptr(2.0), SugarsG: ptr(8.0),
			},
			want: nutrition.ConfidenceHigh,
		},
		{
			name: "all four macros, only one micro → medium",
			n: nutrition.Nutrients{
				Kcal: ptr(50.0), ProteinG: ptr(1.0), CarbsG: ptr(10.0), FatG: ptr(0.5),
				FiberG: ptr(2.0),
			},
			want: nutrition.ConfidenceMedium,
		},
		{
			name: "two macros only → medium",
			n: nutrition.Nutrients{
				Kcal: ptr(50.0), ProteinG: ptr(1.0),
			},
			want: nutrition.ConfidenceMedium,
		},
		{
			name: "one macro → low",
			n:    nutrition.Nutrients{Kcal: ptr(50.0)},
			want: nutrition.ConfidenceLow,
		},
		{
			name: "nothing → low",
			n:    nutrition.Nutrients{},
			want: nutrition.ConfidenceLow,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := nutrition.ScoreConfidence(tc.n)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
