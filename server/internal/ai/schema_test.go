package ai

import (
	"encoding/json"
	"testing"
)

func TestGetNutritionMCPSchema_IsValidOpenAPIWithBothPaths(t *testing.T) {
	t.Parallel()
	raw := getNutritionMCPSchema()
	var s struct {
		OpenAPI string                    `json:"openapi"`
		Paths   map[string]map[string]any `json:"paths"`
	}
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatalf("schema not valid JSON: %v", err)
	}
	if s.OpenAPI != "3.0.0" {
		t.Errorf("openapi=%q want 3.0.0", s.OpenAPI)
	}
	for _, p := range []string{"/barcode", "/search"} {
		if _, ok := s.Paths[p]; !ok {
			t.Errorf("missing path %s", p)
		}
	}
}
