package usda_test

import (
	"context"
	"io"
	"log/slog"
	"math"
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
	// labelNutrients.calories.value=71.8, servingSize=20g => per-100g = 71.8*100/20 = 359.0
	approx(t, "Kcal per-100g (cheerios)", top.Nutrition.Kcal, 359.0)
}

func approx(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil {
		t.Errorf("%s: expected non-nil", name)
		return
	}
	if math.Abs(*got-want) > 0.5 {
		t.Errorf("%s: got %f, want ≈%f", name, *got, want)
	}
}

func TestSearch_FNDDSApple(t *testing.T) {
	t.Parallel()

	search := mustRead(t, "testdata/search_apple.json")
	detail := mustRead(t, "testdata/food_fndds_apple_detail.json")

	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/foods/search"):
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
	if top.FoodType != nutrition.FoodTypeGeneric {
		t.Errorf("FoodType=%v want FoodTypeGeneric", top.FoodType)
	}
	approx(t, "Kcal", top.Nutrition.Kcal, 61.0)
	approx(t, "ProteinG", top.Nutrition.ProteinG, 0.17)
	approx(t, "CarbsG", top.Nutrition.CarbsG, 14.8)
	approx(t, "FatG", top.Nutrition.FatG, 0.15)
	approx(t, "FiberG", top.Nutrition.FiberG, 2.1)
	approx(t, "SugarsG", top.Nutrition.SugarsG, 12.1)
	if top.Nutrition.SodiumMg == nil {
		t.Errorf("SodiumMg: expected non-nil (value is 0 but pointer should be set)")
	}
	if top.Confidence != nutrition.ConfidenceHigh {
		t.Errorf("Confidence=%v want ConfidenceHigh", top.Confidence)
	}
}

func TestLookupBarcode_Found(t *testing.T) {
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
	result, err := c.LookupBarcode(context.Background(), quietLogger(), "00016000275287")
	if err != nil {
		t.Fatalf("LookupBarcode: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result for matching barcode")
	}
	if result.Source != nutrition.SourceUSDA {
		t.Errorf("Source=%q want usda", result.Source)
	}
	if result.Barcode != "00016000275287" {
		t.Errorf("Barcode=%q want 00016000275287", result.Barcode)
	}
	if result.Name == "" {
		t.Error("expected non-empty Name")
	}
}

func TestLookupBarcode_NoMatch(t *testing.T) {
	t.Parallel()

	const body = `{"foods":[{"fdcId":2517161,"description":"Cheerios Cereal","dataType":"Branded","gtinUpc":"999999"}]}`

	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	})

	c := usda.NewClient(usda.Config{BaseURL: srv.URL, APIKey: "k", Timeout: time.Second})
	result, err := c.LookupBarcode(context.Background(), quietLogger(), "00016000275287")
	if err != nil {
		t.Fatalf("LookupBarcode: %v", err)
	}
	if result != nil {
		t.Fatal("expected nil result when gtinUpc does not match barcode")
	}
}

func TestLookupBarcode_MatchOnSecondRanking(t *testing.T) {
	t.Parallel()

	const targetBarcode = "00016000275287"

	// Search returns 2 results: first has a different gtinUpc (won't match),
	// second has the target barcode.
	const searchBody = `{"foods":[` +
		`{"fdcId":9999001,"description":"Some Other Cereal","dataType":"Branded","gtinUpc":"000000000000"},` +
		`{"fdcId":2517161,"description":"Cheerios Cereal","dataType":"Branded","gtinUpc":"` + targetBarcode + `"}` +
		`]}`

	detail := mustRead(t, "testdata/food_branded_cheerios_detail.json")

	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/foods/search") {
			_, _ = w.Write([]byte(searchBody))
			return
		}
		// Both fdcIds use the same detail fixture; we only care about the one
		// that follows a match on gtinUpc.
		_, _ = w.Write(detail)
	})

	c := usda.NewClient(usda.Config{BaseURL: srv.URL, APIKey: "k", Timeout: time.Second})
	result, err := c.LookupBarcode(context.Background(), quietLogger(), targetBarcode)
	if err != nil {
		t.Fatalf("LookupBarcode: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result when target barcode is second in ranking")
	}
	if result.Barcode != targetBarcode {
		t.Errorf("Barcode=%q want %q", result.Barcode, targetBarcode)
	}
}

func TestLookupBarcode_Empty(t *testing.T) {
	t.Parallel()

	const body = `{"foods":[]}`

	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	})

	c := usda.NewClient(usda.Config{BaseURL: srv.URL, APIKey: "k", Timeout: time.Second})
	result, err := c.LookupBarcode(context.Background(), quietLogger(), "00016000275287")
	if err != nil {
		t.Fatalf("LookupBarcode: %v", err)
	}
	if result != nil {
		t.Fatal("expected nil result for empty search result")
	}
}
