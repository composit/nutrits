package off_test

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
	"github.com/mr_mattr/nutrits/server/internal/nutrition/providers/off"
)

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func mustRead(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return b
}

func approxEqual(t *testing.T, label string, got *float64, want, tol float64) {
	t.Helper()
	if got == nil {
		t.Errorf("%s: got nil, want ~%.2f", label, want)
		return
	}
	if math.Abs(*got-want) > tol {
		t.Errorf("%s: got %.4f, want ~%.2f (tol %.2f)", label, *got, want, tol)
	}
}

func TestBarcode_Hit(t *testing.T) {
	t.Parallel()
	body := mustRead(t, "testdata/barcode_nutella.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/v2/product/") {
			http.NotFound(w, r)
			return
		}
		if !strings.HasPrefix(r.Header.Get("User-Agent"), "nutrits-nutrition-mcp/") {
			t.Errorf("missing polite User-Agent: %q", r.Header.Get("User-Agent"))
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)

	c := off.NewClient(off.Config{ProductBaseURL: srv.URL, Timeout: 2 * time.Second})
	got, err := c.LookupBarcode(context.Background(), quietLogger(), "3017620422003")
	if err != nil {
		t.Fatalf("LookupBarcode: %v", err)
	}
	if got == nil {
		t.Fatal("expected hit")
	}
	if got.Source != nutrition.SourceOFF {
		t.Errorf("Source=%q want off", got.Source)
	}
	if got.Barcode != "3017620422003" {
		t.Errorf("Barcode=%q", got.Barcode)
	}
	if got.Nutrition.Kcal == nil || *got.Nutrition.Kcal == 0 {
		t.Fatal("expected populated kcal")
	}

	// Nutella fixture: ~539 kcal, 6.3g protein, 57.5g carbs, 30.9g fat, 56.3g sugars, 10.6g sat-fat
	// sodium_100g = 0.0428 g → 42.8 mg
	approxEqual(t, "Kcal", got.Nutrition.Kcal, 539.0, 1.0)
	approxEqual(t, "ProteinG", got.Nutrition.ProteinG, 6.3, 0.1)
	approxEqual(t, "CarbsG", got.Nutrition.CarbsG, 57.5, 0.1)
	approxEqual(t, "FatG", got.Nutrition.FatG, 30.9, 0.1)
	approxEqual(t, "SugarsG", got.Nutrition.SugarsG, 56.3, 0.1)
	approxEqual(t, "SaturatedFatG", got.Nutrition.SaturatedFatG, 10.6, 0.1)
	approxEqual(t, "SodiumMg", got.Nutrition.SodiumMg, 42.8, 0.5)

	// Nutella has no fiber in fixture — nil is expected
	if got.Nutrition.FiberG != nil {
		t.Errorf("FiberG: expected nil (not in fixture), got %v", *got.Nutrition.FiberG)
	}

	if got.Brand != "Nutella, Yum yum" {
		t.Errorf("Brand=%q want %q", got.Brand, "Nutella, Yum yum")
	}
}

func TestUserAgent(t *testing.T) {
	t.Parallel()
	body := mustRead(t, "testdata/barcode_notfound.json")
	for _, tc := range []struct {
		name, contact, want string
	}{
		{"no contact", "", off.BaseUserAgent},
		{"blank contact", "  ", off.BaseUserAgent},
		{"with contact", "ops@example.org", off.BaseUserAgent + " (ops@example.org)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var got string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = r.Header.Get("User-Agent")
				_, _ = w.Write(body)
			}))
			t.Cleanup(srv.Close)
			c := off.NewClient(off.Config{ProductBaseURL: srv.URL, Timeout: time.Second, Contact: tc.contact})
			if _, err := c.LookupBarcode(context.Background(), quietLogger(), "000000000000"); err != nil {
				t.Fatalf("LookupBarcode: %v", err)
			}
			if got != tc.want {
				t.Errorf("User-Agent=%q want %q", got, tc.want)
			}
		})
	}
}

func TestBarcode_NotFound(t *testing.T) {
	t.Parallel()
	body := mustRead(t, "testdata/barcode_notfound.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	c := off.NewClient(off.Config{ProductBaseURL: srv.URL, Timeout: time.Second})
	got, err := c.LookupBarcode(context.Background(), quietLogger(), "000000000000")
	if err != nil {
		t.Fatalf("LookupBarcode: %v", err)
	}
	if got != nil {
		t.Fatalf("expected nil for not-found, got %+v", got)
	}
}

func TestSearch_Hit(t *testing.T) {
	t.Parallel()
	body := mustRead(t, "testdata/search_chicken.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	c := off.NewClient(off.Config{SearchBaseURL: srv.URL, Timeout: time.Second})
	got, err := c.Search(context.Background(), quietLogger(), "chicken breast", nutrition.HintNone, 3)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got) == 0 {
		t.Fatal("expected results")
	}
	if got[0].Source != nutrition.SourceOFF {
		t.Errorf("source=%q", got[0].Source)
	}

	if got[0].Brand != "Chicken Breast" {
		t.Errorf("Brand[0]=%q want %q", got[0].Brand, "Chicken Breast")
	}

	approxEqual(t, "Kcal", got[0].Nutrition.Kcal, 181.0, 0.5)
}

func TestSearch_NoMatch(t *testing.T) {
	t.Parallel()
	// Inline fixture: modern search endpoint with empty hits array.
	emptyBody := []byte(`{"count":0,"hits":[],"page":1,"page_size":3,"page_count":0}`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(emptyBody)
	}))
	t.Cleanup(srv.Close)
	c := off.NewClient(off.Config{SearchBaseURL: srv.URL, Timeout: time.Second})
	got, err := c.Search(context.Background(), quietLogger(), "zzznomatch", nutrition.HintNone, 3)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected 0 results, got %d", len(got))
	}
}
