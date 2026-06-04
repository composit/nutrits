//go:build integrationTest

package fatsecret_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/nutrition"
	"github.com/mr_mattr/nutrits/server/internal/nutrition/providers/fatsecret"
)

func TestLive_AppleSearch(t *testing.T) {
	id, secret := os.Getenv("FS_CLIENT_ID"), os.Getenv("FS_CLIENT_SECRET")
	if id == "" || secret == "" {
		t.Skip("FS_CLIENT_ID/FS_CLIENT_SECRET not set; skipping")
	}
	c := fatsecret.NewClient(fatsecret.Config{ClientID: id, ClientSecret: secret, Timeout: 5 * time.Second})
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	results, err := c.Search(context.Background(), logger, "apple", nutrition.HintNone, 1)
	if err != nil {
		if errors.Is(err, fatsecret.ErrIPNotAllowlisted) {
			t.Fatalf("FatSecret IP not allowlisted — add this host's egress IP in the FatSecret developer console")
		}
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected ≥1 result")
	}
}
