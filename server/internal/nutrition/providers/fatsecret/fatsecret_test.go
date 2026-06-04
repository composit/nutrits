package fatsecret_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/nutrition"
	"github.com/mr_mattr/nutrits/server/internal/nutrition/providers/fatsecret"
)

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func mustRead(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("%s: %v", p, err)
	}
	return b
}

// helpers to set up a fake FS server that serves OAuth + API on one host.
type fakeFS struct {
	oauth    []byte
	search   []byte
	detail   []byte
	tokenHit int32
}

func newFakeFS(t *testing.T) (*fakeFS, *httptest.Server) {
	ff := &fakeFS{
		oauth:  mustRead(t, "testdata/oauth_token.json"),
		search: mustRead(t, "testdata/search_apple.json"),
		detail: mustRead(t, "testdata/food_detail.json"),
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/connect/token"):
			atomic.AddInt32(&ff.tokenHit, 1)
			_, _ = w.Write(ff.oauth)
		case r.URL.Query().Get("method") == "foods.search":
			_, _ = w.Write(ff.search)
		case r.URL.Query().Get("method") == "food.get.v4":
			_, _ = w.Write(ff.detail)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return ff, srv
}

// approx asserts that got is within tolerance of want.
func approx(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s: got %.4f, want %.4f (tol=%.4f)", name, got, want, tol)
	}
}

// TestSearch_HappyPath verifies the happy-path end-to-end: OAuth is fetched,
// search result is normalized from fixture, and the token is cached on second call.
//
// Expected per-100g values (serving: 138g):
//
//	kcal = 72 / 138 * 100 ≈ 52.17
//	carbs = 19.06 / 138 * 100 ≈ 13.81
//	protein = 0.36 / 138 * 100 ≈ 0.26
//	fat = 0.23 / 138 * 100 ≈ 0.17
func TestSearch_HappyPath(t *testing.T) {
	t.Parallel()
	ff, srv := newFakeFS(t)
	c := fatsecret.NewClient(fatsecret.Config{
		APIBaseURL:   srv.URL,
		OAuthBaseURL: srv.URL,
		ClientID:     "id",
		ClientSecret: "secret",
		Timeout:      2 * time.Second,
	})

	got, err := c.Search(context.Background(), quietLogger(), "apple", nutrition.HintNone, 3)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got) == 0 {
		t.Fatal("no results")
	}
	top := got[0]
	if top.Source != nutrition.SourceFatSecret {
		t.Errorf("source=%q, want fatsecret", top.Source)
	}
	if top.Name != "Apples" {
		t.Errorf("Name=%q, want Apples", top.Name)
	}
	if atomic.LoadInt32(&ff.tokenHit) != 1 {
		t.Errorf("expected 1 oauth hit, got %d", ff.tokenHit)
	}

	// Assert specific nutrient values (per-100g, scaled from 138g serving).
	if top.Nutrition.Kcal == nil {
		t.Fatal("Kcal is nil")
	}
	approx(t, "Kcal", *top.Nutrition.Kcal, 52.17, 0.5)

	if top.Nutrition.CarbsG == nil {
		t.Fatal("CarbsG is nil")
	}
	approx(t, "CarbsG", *top.Nutrition.CarbsG, 13.81, 0.5)

	if top.Nutrition.ProteinG == nil {
		t.Fatal("ProteinG is nil")
	}
	approx(t, "ProteinG", *top.Nutrition.ProteinG, 0.26, 0.5)

	if top.Nutrition.FatG == nil {
		t.Fatal("FatG is nil")
	}
	approx(t, "FatG", *top.Nutrition.FatG, 0.17, 0.5)

	// Second call should reuse the cached token.
	_, _ = c.Search(context.Background(), quietLogger(), "apple", nutrition.HintNone, 3)
	if atomic.LoadInt32(&ff.tokenHit) != 1 {
		t.Errorf("expected token cache reuse, got %d hits", ff.tokenHit)
	}
}

func TestInvalidIPError_IsSurfacedDistinctly(t *testing.T) {
	t.Parallel()
	oauth := mustRead(t, "testdata/oauth_token.json")
	ipErr := mustRead(t, "testdata/error_invalid_ip.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/connect/token") {
			_, _ = w.Write(oauth)
			return
		}
		_, _ = w.Write(ipErr)
	}))
	t.Cleanup(srv.Close)

	c := fatsecret.NewClient(fatsecret.Config{
		APIBaseURL:   srv.URL,
		OAuthBaseURL: srv.URL,
		ClientID:     "id",
		ClientSecret: "secret",
		Timeout:      time.Second,
	})
	_, err := c.Search(context.Background(), quietLogger(), "apple", nutrition.HintNone, 1)
	if err == nil {
		t.Fatal("expected error for invalid IP")
	}
	if !errors.Is(err, fatsecret.ErrIPNotAllowlisted) {
		t.Fatalf("expected ErrIPNotAllowlisted, got %v", err)
	}
}

func TestBarcode_NotFound(t *testing.T) {
	t.Parallel()
	oauth := mustRead(t, "testdata/oauth_token.json")
	body := mustRead(t, "testdata/barcode_notfound.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/connect/token") {
			_, _ = w.Write(oauth)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	c := fatsecret.NewClient(fatsecret.Config{
		APIBaseURL:   srv.URL,
		OAuthBaseURL: srv.URL,
		ClientID:     "id",
		ClientSecret: "secret",
		Timeout:      time.Second,
	})
	got, err := c.LookupBarcode(context.Background(), quietLogger(), "0000000000000")
	if err != nil {
		t.Fatalf("LookupBarcode: %v", err)
	}
	if got != nil {
		t.Fatalf("expected nil, got %+v", got)
	}
}

// TestErrorOtherThanIP_IsRegularError verifies that error code 14 (missing scope)
// returns a regular error (not ErrIPNotAllowlisted) containing "Missing scope".
func TestErrorOtherThanIP_IsRegularError(t *testing.T) {
	t.Parallel()
	oauth := mustRead(t, "testdata/oauth_token.json")
	scopeErr := mustRead(t, "testdata/error_missing_scope.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/connect/token") {
			_, _ = w.Write(oauth)
			return
		}
		_, _ = w.Write(scopeErr)
	}))
	t.Cleanup(srv.Close)

	c := fatsecret.NewClient(fatsecret.Config{
		APIBaseURL:   srv.URL,
		OAuthBaseURL: srv.URL,
		ClientID:     "id",
		ClientSecret: "secret",
		Timeout:      time.Second,
	})
	_, err := c.Search(context.Background(), quietLogger(), "anything", nutrition.HintNone, 1)
	if err == nil {
		t.Fatal("expected an error")
	}
	if errors.Is(err, fatsecret.ErrIPNotAllowlisted) {
		t.Fatal("error should NOT be ErrIPNotAllowlisted")
	}
	if !strings.Contains(err.Error(), "Missing scope") {
		t.Errorf("error message should contain 'Missing scope', got: %v", err)
	}
}
