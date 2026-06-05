//go:build integrationTest

package usda_test

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/nutrition/providers/usda"
)

func TestLive_AppleSearch(t *testing.T) {
	key := os.Getenv("USDA_API_KEY")
	if key == "" {
		t.Skip("USDA_API_KEY not set; skipping")
	}
	c := usda.NewClient(usda.Config{APIKey: key, Timeout: 5 * time.Second})
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	results, err := c.Search(context.Background(), logger, "apple, raw", "", 1)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected ≥1 result for 'apple, raw'")
	}
	if results[0].Nutrition.Kcal == nil {
		t.Fatal("expected populated kcal")
	}
}
