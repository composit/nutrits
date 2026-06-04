package nutrition_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/nutrition"
)

func ql() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

type fakeProvider struct {
	name             nutrition.Source
	searchResp       []nutrition.NormalizedFood
	searchErr        error
	barcodeResp      *nutrition.NormalizedFood
	barcodeErr       error
	searchCallCount  int
	barcodeCallCount int
	delay            time.Duration
}

func (f *fakeProvider) Source() nutrition.Source { return f.name }

func (f *fakeProvider) Search(ctx context.Context, logger *slog.Logger, query string, hint nutrition.Hint, max int) ([]nutrition.NormalizedFood, error) {
	f.searchCallCount++
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return f.searchResp, f.searchErr
}

func (f *fakeProvider) LookupBarcode(ctx context.Context, logger *slog.Logger, barcode string) (*nutrition.NormalizedFood, error) {
	f.barcodeCallCount++
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return f.barcodeResp, f.barcodeErr
}

func highFood(src nutrition.Source) nutrition.NormalizedFood {
	return nutrition.NormalizedFood{
		Source: src, Name: "Apple, raw",
		Nutrition: nutrition.Nutrients{
			Kcal: ptr(52.0), ProteinG: ptr(0.26), CarbsG: ptr(13.8), FatG: ptr(0.17),
			FiberG: ptr(2.4), SugarsG: ptr(10.4),
		},
		Confidence: nutrition.ConfidenceHigh,
	}
}

func lowFood(src nutrition.Source) nutrition.NormalizedFood {
	return nutrition.NormalizedFood{
		Source: src, Name: "x",
		Nutrition:  nutrition.Nutrients{},
		Confidence: nutrition.ConfidenceLow,
	}
}

func mediumFood(src nutrition.Source, name string) nutrition.NormalizedFood {
	return nutrition.NormalizedFood{
		Source: src, Name: name,
		Nutrition: nutrition.Nutrients{
			Kcal: ptr(100.0), ProteinG: ptr(5.0),
		},
		Confidence: nutrition.ConfidenceMedium,
	}
}

func ptrFood(f nutrition.NormalizedFood) *nutrition.NormalizedFood { return &f }

// --- Plan-mandated tests ---------------------------------------------------

func TestSearchByName_NoHint_USDAReturnsHigh_SkipsFallbacks(t *testing.T) {
	t.Parallel()
	usda := &fakeProvider{name: nutrition.SourceUSDA, searchResp: []nutrition.NormalizedFood{highFood(nutrition.SourceUSDA)}}
	fs := &fakeProvider{name: nutrition.SourceFatSecret, searchResp: []nutrition.NormalizedFood{highFood(nutrition.SourceFatSecret)}}
	off := &fakeProvider{name: nutrition.SourceOFF, searchResp: []nutrition.NormalizedFood{highFood(nutrition.SourceOFF)}}
	r := nutrition.NewRouter(nutrition.RouterConfig{USDA: usda, FS: fs, OFF: off, PerProviderTimeout: time.Second, OverallBudget: 2 * time.Second})

	resp, err := r.SearchByName(context.Background(), ql(), "apple", nutrition.HintNone, 1)
	if err != nil {
		t.Fatalf("SearchByName: %v", err)
	}
	if len(resp.Foods) != 1 || resp.Foods[0].Source != nutrition.SourceUSDA {
		t.Fatalf("expected single USDA result, got %+v", resp.Foods)
	}
	if usda.searchCallCount != 1 {
		t.Errorf("usda calls=%d", usda.searchCallCount)
	}
	if fs.searchCallCount != 0 || off.searchCallCount != 0 {
		t.Errorf("expected no fallback calls, got fs=%d off=%d", fs.searchCallCount, off.searchCallCount)
	}
}

func TestSearchByName_LowPrimary_FallsThroughToSecondary(t *testing.T) {
	t.Parallel()
	usda := &fakeProvider{name: nutrition.SourceUSDA, searchResp: []nutrition.NormalizedFood{lowFood(nutrition.SourceUSDA)}}
	fs := &fakeProvider{name: nutrition.SourceFatSecret, searchResp: []nutrition.NormalizedFood{highFood(nutrition.SourceFatSecret)}}
	off := &fakeProvider{name: nutrition.SourceOFF}
	r := nutrition.NewRouter(nutrition.RouterConfig{USDA: usda, FS: fs, OFF: off, PerProviderTimeout: time.Second, OverallBudget: 2 * time.Second})

	resp, err := r.SearchByName(context.Background(), ql(), "apple", nutrition.HintNone, 1)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if len(resp.Foods) != 1 || resp.Foods[0].Source != nutrition.SourceFatSecret {
		t.Fatalf("expected FS fallback, got %+v", resp.Foods)
	}
	if off.searchCallCount != 0 {
		t.Errorf("OFF should not be called after FS returns high")
	}
}

func TestSearchByName_BrandedHint_FlipsOrderToFSFirst(t *testing.T) {
	t.Parallel()
	usda := &fakeProvider{name: nutrition.SourceUSDA, searchResp: []nutrition.NormalizedFood{highFood(nutrition.SourceUSDA)}}
	fs := &fakeProvider{name: nutrition.SourceFatSecret, searchResp: []nutrition.NormalizedFood{highFood(nutrition.SourceFatSecret)}}
	off := &fakeProvider{name: nutrition.SourceOFF}
	r := nutrition.NewRouter(nutrition.RouterConfig{USDA: usda, FS: fs, OFF: off, PerProviderTimeout: time.Second, OverallBudget: 2 * time.Second})

	resp, err := r.SearchByName(context.Background(), ql(), "cheerios", nutrition.HintBranded, 1)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if resp.Foods[0].Source != nutrition.SourceFatSecret {
		t.Errorf("hint=branded should pick FS, got %q", resp.Foods[0].Source)
	}
	if usda.searchCallCount != 0 {
		t.Errorf("usda should not be called when FS hits high")
	}
}

func TestSearchByName_RestaurantHint_SkipsOFF(t *testing.T) {
	t.Parallel()
	usda := &fakeProvider{name: nutrition.SourceUSDA, searchResp: []nutrition.NormalizedFood{lowFood(nutrition.SourceUSDA)}}
	fs := &fakeProvider{name: nutrition.SourceFatSecret, searchResp: []nutrition.NormalizedFood{lowFood(nutrition.SourceFatSecret)}}
	off := &fakeProvider{name: nutrition.SourceOFF, searchResp: []nutrition.NormalizedFood{highFood(nutrition.SourceOFF)}}
	r := nutrition.NewRouter(nutrition.RouterConfig{USDA: usda, FS: fs, OFF: off, PerProviderTimeout: time.Second, OverallBudget: 2 * time.Second})

	resp, err := r.SearchByName(context.Background(), ql(), "big mac", nutrition.HintRestaurant, 1)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if off.searchCallCount != 0 {
		t.Errorf("OFF must be skipped for restaurant hint")
	}
	if !resp.Degraded {
		t.Errorf("with FS+USDA only returning low, expected degraded=true; got %+v", resp)
	}
}

func TestLookupByBarcode_OFFFirstStopsOnHit(t *testing.T) {
	t.Parallel()
	off := &fakeProvider{name: nutrition.SourceOFF, barcodeResp: ptrFood(highFood(nutrition.SourceOFF))}
	fs := &fakeProvider{name: nutrition.SourceFatSecret, barcodeResp: ptrFood(highFood(nutrition.SourceFatSecret))}
	usda := &fakeProvider{name: nutrition.SourceUSDA}
	r := nutrition.NewRouter(nutrition.RouterConfig{USDA: usda, FS: fs, OFF: off, PerProviderTimeout: time.Second, OverallBudget: 2 * time.Second})

	resp, err := r.LookupByBarcode(context.Background(), ql(), "3017620422003")
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if resp.Food == nil || resp.Food.Source != nutrition.SourceOFF {
		t.Fatalf("expected OFF hit, got %+v", resp.Food)
	}
	if fs.barcodeCallCount != 0 {
		t.Errorf("FS must not be called after OFF returns high")
	}
}

func TestProviderError_FallsThrough(t *testing.T) {
	t.Parallel()
	usda := &fakeProvider{name: nutrition.SourceUSDA, searchErr: errors.New("boom")}
	fs := &fakeProvider{name: nutrition.SourceFatSecret, searchResp: []nutrition.NormalizedFood{highFood(nutrition.SourceFatSecret)}}
	off := &fakeProvider{name: nutrition.SourceOFF}
	r := nutrition.NewRouter(nutrition.RouterConfig{USDA: usda, FS: fs, OFF: off, PerProviderTimeout: time.Second, OverallBudget: 2 * time.Second})

	resp, err := r.SearchByName(context.Background(), ql(), "apple", nutrition.HintNone, 1)
	if err != nil {
		t.Fatalf("router should not propagate provider errors; got %v", err)
	}
	if resp.Foods[0].Source != nutrition.SourceFatSecret {
		t.Fatalf("expected fallback to FS, got %+v", resp.Foods)
	}
}

func TestOverallBudget_ReturnsDegradedBestEffort(t *testing.T) {
	t.Parallel()
	usda := &fakeProvider{name: nutrition.SourceUSDA, delay: 200 * time.Millisecond, searchResp: []nutrition.NormalizedFood{lowFood(nutrition.SourceUSDA)}}
	fs := &fakeProvider{name: nutrition.SourceFatSecret, delay: 200 * time.Millisecond, searchResp: []nutrition.NormalizedFood{lowFood(nutrition.SourceFatSecret)}}
	off := &fakeProvider{name: nutrition.SourceOFF, delay: 200 * time.Millisecond, searchResp: []nutrition.NormalizedFood{lowFood(nutrition.SourceOFF)}}
	r := nutrition.NewRouter(nutrition.RouterConfig{USDA: usda, FS: fs, OFF: off, PerProviderTimeout: time.Second, OverallBudget: 250 * time.Millisecond})

	resp, _ := r.SearchByName(context.Background(), ql(), "apple", nutrition.HintNone, 1)
	if !resp.Degraded {
		t.Errorf("expected degraded=true after overall budget")
	}
}

// --- Additional required tests ---------------------------------------------

// TestSearchByName_PrimaryReturnsFewer_ConcatenatesFromSecondary verifies that
// when the primary provider returns fewer results than maxResults, the router
// fills in additional results from secondary providers (deduped).
func TestSearchByName_PrimaryReturnsFewer_ConcatenatesFromSecondary(t *testing.T) {
	t.Parallel()
	// USDA returns 1 result; max is 3 — router should pull 2 more from FS.
	usda := &fakeProvider{
		name: nutrition.SourceUSDA,
		searchResp: []nutrition.NormalizedFood{
			mediumFood(nutrition.SourceUSDA, "Apple, raw"),
		},
	}
	fs := &fakeProvider{
		name: nutrition.SourceFatSecret,
		searchResp: []nutrition.NormalizedFood{
			mediumFood(nutrition.SourceFatSecret, "Apple Juice"),
			mediumFood(nutrition.SourceFatSecret, "Apple Cider"),
		},
	}
	off := &fakeProvider{name: nutrition.SourceOFF}
	r := nutrition.NewRouter(nutrition.RouterConfig{USDA: usda, FS: fs, OFF: off, PerProviderTimeout: time.Second, OverallBudget: 2 * time.Second})

	resp, err := r.SearchByName(context.Background(), ql(), "apple", nutrition.HintNone, 3)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if len(resp.Foods) < 2 {
		t.Fatalf("expected at least 2 results from primary+secondary, got %d: %+v", len(resp.Foods), resp.Foods)
	}
	// At least one USDA and one FS result
	sources := map[nutrition.Source]int{}
	for _, f := range resp.Foods {
		sources[f.Source]++
	}
	if sources[nutrition.SourceUSDA] == 0 {
		t.Errorf("expected USDA result in combined output; sources=%v", sources)
	}
	if sources[nutrition.SourceFatSecret] == 0 {
		t.Errorf("expected FS results in combined output; sources=%v", sources)
	}
}

// TestSearchByName_DedupeAcrossProviders verifies that when primary and secondary
// return foods with the same normalized name, the result list is deduped.
func TestSearchByName_DedupeAcrossProviders(t *testing.T) {
	t.Parallel()
	// USDA returns 1 medium result named "Apple, raw".
	// FS also returns "Apple, raw" (same name after normalization) plus a unique one.
	usda := &fakeProvider{
		name: nutrition.SourceUSDA,
		searchResp: []nutrition.NormalizedFood{
			mediumFood(nutrition.SourceUSDA, "Apple, raw"),
		},
	}
	fs := &fakeProvider{
		name: nutrition.SourceFatSecret,
		searchResp: []nutrition.NormalizedFood{
			mediumFood(nutrition.SourceFatSecret, "Apple, raw"),  // duplicate
			mediumFood(nutrition.SourceFatSecret, "Apple Juice"), // unique
		},
	}
	off := &fakeProvider{name: nutrition.SourceOFF}
	r := nutrition.NewRouter(nutrition.RouterConfig{USDA: usda, FS: fs, OFF: off, PerProviderTimeout: time.Second, OverallBudget: 2 * time.Second})

	resp, err := r.SearchByName(context.Background(), ql(), "apple", nutrition.HintNone, 5)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	// Count how many results have the duplicated name.
	dupCount := 0
	for _, f := range resp.Foods {
		if strings.EqualFold(strings.TrimSpace(f.Name), "apple, raw") {
			dupCount++
		}
	}
	if dupCount > 1 {
		t.Errorf("dedup failed: found %d 'Apple, raw' entries in results", dupCount)
	}
}

// TestLookupByBarcode_AllProvidersMiss_ReturnsNullDegraded verifies that when all
// providers return nil (barcode unknown), the response has Food=nil and Degraded=true.
func TestLookupByBarcode_AllProvidersMiss_ReturnsNullDegraded(t *testing.T) {
	t.Parallel()
	off := &fakeProvider{name: nutrition.SourceOFF, barcodeResp: nil}
	fs := &fakeProvider{name: nutrition.SourceFatSecret, barcodeResp: nil}
	usda := &fakeProvider{name: nutrition.SourceUSDA, barcodeResp: nil}
	r := nutrition.NewRouter(nutrition.RouterConfig{USDA: usda, FS: fs, OFF: off, PerProviderTimeout: time.Second, OverallBudget: 2 * time.Second})

	resp, err := r.LookupByBarcode(context.Background(), ql(), "000000000000")
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if resp.Food != nil {
		t.Errorf("expected Food=nil when all providers miss, got %+v", resp.Food)
	}
	if !resp.Degraded {
		t.Errorf("expected Degraded=true when all providers miss")
	}
	if len(resp.ProvidersTried) == 0 {
		t.Errorf("expected at least one provider in ProvidersTried")
	}
}

func TestSearchByName_EmptyResult_JSONMarshalsAsEmptyArray(t *testing.T) {
	t.Parallel()
	usda := &fakeProvider{name: nutrition.SourceUSDA}    // returns nil, nil
	fs := &fakeProvider{name: nutrition.SourceFatSecret} // returns nil, nil
	off := &fakeProvider{name: nutrition.SourceOFF}      // returns nil, nil
	r := nutrition.NewRouter(nutrition.RouterConfig{USDA: usda, FS: fs, OFF: off, PerProviderTimeout: time.Second, OverallBudget: 2 * time.Second})
	resp, err := r.SearchByName(context.Background(), ql(), "x", nutrition.HintNone, 3)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(resp)
	if !strings.Contains(string(b), `"foods":[]`) {
		t.Errorf("expected foods:[] in JSON, got: %s", b)
	}
}

func TestLookupByBarcode_BudgetExpiry_NoSpuriousFallthrough(t *testing.T) {
	t.Parallel()
	// Each provider sleeps 300ms; budget is 100ms so the budget expires
	// during OFF's call. FS and USDA should be skipped by the pre-iteration
	// ctx.Err() guard.
	off := &fakeProvider{name: nutrition.SourceOFF, delay: 300 * time.Millisecond}
	fs := &fakeProvider{name: nutrition.SourceFatSecret, delay: 300 * time.Millisecond}
	usda := &fakeProvider{name: nutrition.SourceUSDA, delay: 300 * time.Millisecond}
	r := nutrition.NewRouter(nutrition.RouterConfig{OFF: off, FS: fs, USDA: usda, PerProviderTimeout: time.Second, OverallBudget: 100 * time.Millisecond})

	resp, _ := r.LookupByBarcode(context.Background(), ql(), "12345")
	// After overall budget expires mid-OFF, no further providers should be tried.
	if !resp.Degraded {
		t.Errorf("expected Degraded=true")
	}
	if fs.barcodeCallCount > 0 || usda.barcodeCallCount > 0 {
		t.Errorf("FS/USDA should not have been called after budget expiry; got FS=%d USDA=%d", fs.barcodeCallCount, usda.barcodeCallCount)
	}
}
