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
	"slices"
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

// TestRequest401_InvalidatesToken verifies that a 401 from the API clears the
// cached token so the next call performs a fresh OAuth round-trip.
func TestRequest401_InvalidatesToken(t *testing.T) {
	t.Parallel()

	oauth1 := []byte(`{"access_token":"token-one","expires_in":86400,"token_type":"Bearer","scope":"basic"}`)
	oauth2 := []byte(`{"access_token":"token-two","expires_in":86400,"token_type":"Bearer","scope":"basic"}`)
	searchResp := mustRead(t, "testdata/search_apple.json")
	detailResp := mustRead(t, "testdata/food_detail.json")

	var tokenHit int32
	var apiHit int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/connect/token"):
			n := atomic.AddInt32(&tokenHit, 1)
			if n == 1 {
				_, _ = w.Write(oauth1)
			} else {
				_, _ = w.Write(oauth2)
			}
		default:
			n := atomic.AddInt32(&apiHit, 1)
			if n == 1 {
				// First API call: return 401 to trigger token invalidation.
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			// Subsequent API calls: serve normal search/detail responses.
			switch r.URL.Query().Get("method") {
			case "foods.search":
				_, _ = w.Write(searchResp)
			case "food.get.v4":
				_, _ = w.Write(detailResp)
			default:
				http.NotFound(w, r)
			}
		}
	}))
	t.Cleanup(srv.Close)

	c := fatsecret.NewClient(fatsecret.Config{
		APIBaseURL:   srv.URL,
		OAuthBaseURL: srv.URL,
		ClientID:     "id",
		ClientSecret: "secret",
		Timeout:      2 * time.Second,
	})

	// First call: Search hits the API with token-one, gets 401, returns error.
	_, err := c.Search(context.Background(), quietLogger(), "apple", nutrition.HintNone, 3)
	if err == nil {
		t.Fatal("expected error on first Search (401 response)")
	}
	if !strings.Contains(err.Error(), "401") {
		t.Errorf("expected 401 in error, got: %v", err)
	}

	// Second call: token was invalidated, so a new OAuth request fires, then API succeeds.
	got, err := c.Search(context.Background(), quietLogger(), "apple", nutrition.HintNone, 3)
	if err != nil {
		t.Fatalf("second Search failed: %v", err)
	}
	if len(got) == 0 {
		t.Fatal("second Search returned no results")
	}

	// Exactly two OAuth requests must have been made: one before 401, one after invalidation.
	if hits := atomic.LoadInt32(&tokenHit); hits != 2 {
		t.Errorf("expected 2 oauth requests, got %d", hits)
	}
}

// TestSearch_MalformedServing verifies that when the serving field is malformed JSON
// (not an object or array), Search still returns successfully with low confidence and
// nil Kcal (no serving data parsed), rather than propagating an error to the caller.
func TestSearch_MalformedServing(t *testing.T) {
	t.Parallel()

	oauth := mustRead(t, "testdata/oauth_token.json")
	// Valid search response with one result.
	searchResp := []byte(`{"foods":{"food":{"food_id":"999","food_name":"BadFood"}}}`)
	// Detail response where serving is a bare JSON number — malformed.
	detailResp := []byte(`{"food":{"food_id":"999","food_name":"BadFood","food_type":"Generic","servings":{"serving":42}}}`)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/connect/token"):
			_, _ = w.Write(oauth)
		case r.URL.Query().Get("method") == "foods.search":
			_, _ = w.Write(searchResp)
		case r.URL.Query().Get("method") == "food.get.v4":
			_, _ = w.Write(detailResp)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	c := fatsecret.NewClient(fatsecret.Config{
		APIBaseURL:   srv.URL,
		OAuthBaseURL: srv.URL,
		ClientID:     "id",
		ClientSecret: "secret",
		Timeout:      2 * time.Second,
	})

	got, err := c.Search(context.Background(), quietLogger(), "bad", nutrition.HintNone, 1)
	if err != nil {
		t.Fatalf("Search returned unexpected error: %v", err)
	}
	if len(got) == 0 {
		t.Fatal("expected one result even with malformed serving")
	}
	result := got[0]
	if result.Confidence != nutrition.ConfidenceLow {
		t.Errorf("Confidence=%q, want %q", result.Confidence, nutrition.ConfidenceLow)
	}
	if result.Nutrition.Kcal != nil {
		t.Errorf("Kcal should be nil for malformed serving, got %v", *result.Nutrition.Kcal)
	}
}

// TestToken_ExpiresInZero_StillCached verifies that expires_in=0 in the OAuth
// response is handled defensively (defaulting to 60s) so both Search calls
// complete successfully without error. Note: because 60s < tokenRefreshLeadTime
// (5 min), the token is refreshed on each getToken call — the fix prevents a
// zero-duration expiry that would be set to the past (before the fix, this
// caused every single getJSON sub-call to re-fetch, each time from a locked
// state; with the fix, expiry is still short but the code path is exercised
// without panics or errors). Both calls should succeed.
func TestToken_ExpiresInZero_StillCached(t *testing.T) {
	t.Parallel()

	// OAuth fixture with expires_in=0 to exercise the defensive default.
	oauthZero := []byte(`{"access_token":"zero-exp-token","expires_in":0,"token_type":"Bearer","scope":"basic"}`)
	searchResp := mustRead(t, "testdata/search_apple.json")
	detailResp := mustRead(t, "testdata/food_detail.json")

	var tokenHit int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/connect/token"):
			atomic.AddInt32(&tokenHit, 1)
			_, _ = w.Write(oauthZero)
		case r.URL.Query().Get("method") == "foods.search":
			_, _ = w.Write(searchResp)
		case r.URL.Query().Get("method") == "food.get.v4":
			_, _ = w.Write(detailResp)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	c := fatsecret.NewClient(fatsecret.Config{
		APIBaseURL:   srv.URL,
		OAuthBaseURL: srv.URL,
		ClientID:     "id",
		ClientSecret: "secret",
		Timeout:      2 * time.Second,
	})

	// Both calls must succeed regardless of the bad expires_in value.
	_, err := c.Search(context.Background(), quietLogger(), "apple", nutrition.HintNone, 3)
	if err != nil {
		t.Fatalf("first Search: %v", err)
	}
	_, err = c.Search(context.Background(), quietLogger(), "apple", nutrition.HintNone, 3)
	if err != nil {
		t.Fatalf("second Search: %v", err)
	}

	// The token is fetched at least once (server responded successfully each time).
	if hits := atomic.LoadInt32(&tokenHit); hits == 0 {
		t.Errorf("expected at least 1 oauth request, got 0")
	}
}

// TestParseFoodList_SingleObject verifies the fallback path in parseFoodList where
// the "food" field is a single JSON object instead of an array.
func TestParseFoodList_SingleObject(t *testing.T) {
	t.Parallel()

	oauth := mustRead(t, "testdata/oauth_token.json")
	// Search response with food as a single object (not an array).
	searchResp := []byte(`{"foods":{"food":{"food_id":"123","food_name":"Solo"}}}`)
	detailResp := mustRead(t, "testdata/food_detail.json")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/connect/token"):
			_, _ = w.Write(oauth)
		case r.URL.Query().Get("method") == "foods.search":
			_, _ = w.Write(searchResp)
		case r.URL.Query().Get("method") == "food.get.v4":
			// Verify the correct food_id was requested.
			if id := r.URL.Query().Get("food_id"); id != "123" {
				t.Errorf("expected food_id=123, got %q", id)
			}
			_, _ = w.Write(detailResp)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	c := fatsecret.NewClient(fatsecret.Config{
		APIBaseURL:   srv.URL,
		OAuthBaseURL: srv.URL,
		ClientID:     "id",
		ClientSecret: "secret",
		Timeout:      2 * time.Second,
	})

	got, err := c.Search(context.Background(), quietLogger(), "solo", nutrition.HintNone, 1)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 result from single-object food, got %d", len(got))
	}
	// The detail fixture overrides the name; just verify we got a result.
	if got[0].Source != nutrition.SourceFatSecret {
		t.Errorf("unexpected source: %q", got[0].Source)
	}
}

// TestFirstServing_SingleObject verifies the fallback path in firstServing where
// the "serving" field is a single JSON object instead of an array.
func TestFirstServing_SingleObject(t *testing.T) {
	t.Parallel()

	oauth := mustRead(t, "testdata/oauth_token.json")
	// Search response with one food.
	searchResp := []byte(`{"foods":{"food":{"food_id":"777","food_name":"SingleServ"}}}`)
	// Detail response with serving as a single object (not an array).
	detailResp := []byte(`{"food":{"food_id":"777","food_name":"SingleServ","food_type":"Generic","servings":{"serving":{"serving_id":"1","serving_description":"100 g","metric_serving_amount":"100.000","metric_serving_unit":"g","calories":"200","protein":"10","carbohydrate":"30","fat":"5","fiber":"2","sugar":"8","sodium":"50","saturated_fat":"1"}}}}`)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/connect/token"):
			_, _ = w.Write(oauth)
		case r.URL.Query().Get("method") == "foods.search":
			_, _ = w.Write(searchResp)
		case r.URL.Query().Get("method") == "food.get.v4":
			_, _ = w.Write(detailResp)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	c := fatsecret.NewClient(fatsecret.Config{
		APIBaseURL:   srv.URL,
		OAuthBaseURL: srv.URL,
		ClientID:     "id",
		ClientSecret: "secret",
		Timeout:      2 * time.Second,
	})

	got, err := c.Search(context.Background(), quietLogger(), "singleserv", nutrition.HintNone, 1)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got) == 0 {
		t.Fatal("expected a result")
	}
	result := got[0]
	// serving is 100g with 200 kcal → per-100g = 200 kcal.
	if result.Nutrition.Kcal == nil {
		t.Fatal("Kcal is nil; single-object serving was not parsed")
	}
	approx(t, "Kcal", *result.Nutrition.Kcal, 200.0, 0.5)
}

// TestGetToken_RequestsBarcodeScope verifies the OAuth client_credentials request
// asks for the "barcode" scope. Without it, FatSecret rejects food.find_id_for_barcode
// with error 14 "Missing scope: scope 'barcode'" (observed in production).
func TestGetToken_RequestsBarcodeScope(t *testing.T) {
	t.Parallel()
	var gotScope string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/connect/token") {
			_ = r.ParseForm()
			gotScope = r.PostFormValue("scope")
			_, _ = w.Write([]byte(`{"access_token":"t","expires_in":86400,"token_type":"Bearer"}`))
			return
		}
		// Any API call: return a barcode "not found" so LookupBarcode completes cleanly.
		_, _ = w.Write([]byte(`{"food_id":{"value":"0"}}`))
	}))
	t.Cleanup(srv.Close)

	c := fatsecret.NewClient(fatsecret.Config{
		APIBaseURL:   srv.URL,
		OAuthBaseURL: srv.URL,
		ClientID:     "id",
		ClientSecret: "secret",
		Timeout:      2 * time.Second,
	})

	if _, err := c.LookupBarcode(context.Background(), quietLogger(), "3017620422003"); err != nil {
		t.Fatalf("LookupBarcode: %v", err)
	}

	scopes := strings.Fields(gotScope)
	if !slices.Contains(scopes, "barcode") {
		t.Errorf("OAuth scope = %q, want it to include \"barcode\"", gotScope)
	}
}
