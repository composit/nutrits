package usda_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/nutrition"
	"github.com/mr_mattr/nutrits/server/internal/nutrition/providers/usda"
)

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return b
}

func newServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(handler)
	t.Cleanup(s.Close)
	return s
}

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestSearch_GenericApple(t *testing.T) {
	t.Parallel()

	search := mustRead(t, "testdata/search_apple.json")
	detail := mustRead(t, "testdata/food_apple_detail.json")

	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/foods/search"):
			if r.Header.Get("X-Api-Key") != "test-key" {
				t.Errorf("missing X-Api-Key header")
			}
			_, _ = w.Write(search)
		case strings.HasPrefix(r.URL.Path, "/food/"):
			_, _ = w.Write(detail)
		default:
			http.NotFound(w, r)
		}
	})

	c := usda.NewClient(usda.Config{
		BaseURL: srv.URL,
		APIKey:  "test-key",
		Timeout: 2 * time.Second,
	})

	results, err := c.Search(context.Background(), quietLogger(), "apple", nutrition.HintNone, 3)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least one result")
	}
	top := results[0]
	if top.Source != nutrition.SourceUSDA {
		t.Errorf("Source=%q want usda", top.Source)
	}
	if top.Name == "" {
		t.Error("empty Name")
	}
	if top.Nutrition.Kcal == nil || *top.Nutrition.Kcal <= 0 {
		t.Errorf("expected populated Kcal, got %v", top.Nutrition.Kcal)
	}
	if top.Nutrition.ProteinG == nil {
		t.Error("expected populated ProteinG")
	}
}

func TestSearch_Empty(t *testing.T) {
	t.Parallel()
	empty := mustRead(t, "testdata/search_empty.json")
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(empty)
	})
	c := usda.NewClient(usda.Config{BaseURL: srv.URL, APIKey: "k", Timeout: time.Second})
	results, err := c.Search(context.Background(), quietLogger(), "zzz", nutrition.HintNone, 3)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("expected 0 results, got %d", len(results))
	}
}

func TestSearch_BrandedScaledToPer100g(t *testing.T) {
	t.Parallel()
	search := mustRead(t, "testdata/search_branded_cheerios.json")
	detail := mustRead(t, "testdata/food_branded_cheerios_detail.json")
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/foods/search") {
			_, _ = w.Write(search)
			return
		}
		_, _ = w.Write(detail)
	})
	c := usda.NewClient(usda.Config{BaseURL: srv.URL, APIKey: "k", Timeout: time.Second})
	results, err := c.Search(context.Background(), quietLogger(), "cheerios", nutrition.HintBranded, 1)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected branded result")
	}
	top := results[0]
	if top.Serving == nil {
		t.Fatal("expected branded result to carry a Serving")
	}
	if top.Nutrition.Kcal == nil {
		t.Fatal("expected per-100g kcal to be populated by scaling")
	}
}
