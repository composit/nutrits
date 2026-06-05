//go:build integrationTest

package off_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/nutrition/providers/off"
)

func TestLive_NutellaBarcode(t *testing.T) {
	c := off.NewClient(off.Config{Timeout: 5 * time.Second})
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	got, err := c.LookupBarcode(context.Background(), logger, "3017620422003")
	if err != nil {
		t.Fatalf("LookupBarcode: %v", err)
	}
	if got == nil {
		t.Fatal("expected Nutella hit")
	}
	if got.Nutrition.Kcal == nil {
		t.Fatal("expected kcal populated")
	}
}
