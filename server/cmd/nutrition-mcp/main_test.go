package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	dynamotypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/mr_mattr/nutrits/server/internal/nutrition"
)

// stubProvider is a test double for nutrition.Provider.
type stubProvider struct {
	src        nutrition.Source
	barcodeRsp *nutrition.NormalizedFood
	searchRsp  []nutrition.NormalizedFood
}

func (s *stubProvider) Source() nutrition.Source { return s.src }
func (s *stubProvider) Search(_ context.Context, _ *slog.Logger, _ string, _ nutrition.Hint, _ int) ([]nutrition.NormalizedFood, error) {
	return s.searchRsp, nil
}
func (s *stubProvider) LookupBarcode(_ context.Context, _ *slog.Logger, _ string) (*nutrition.NormalizedFood, error) {
	return s.barcodeRsp, nil
}

func ql() *slog.Logger  { return slog.New(slog.NewTextHandler(io.Discard, nil)) }
func ptr[T any](v T) *T { return &v }

func highApple(src nutrition.Source) *nutrition.NormalizedFood {
	return &nutrition.NormalizedFood{
		Source: src, Name: "Apple, raw",
		Nutrition: nutrition.Nutrients{
			Kcal: ptr(52.0), ProteinG: ptr(0.26), CarbsG: ptr(13.8), FatG: ptr(0.17),
			FiberG: ptr(2.4), SugarsG: ptr(10.4),
		},
		Confidence: nutrition.ConfidenceHigh,
	}
}

// Plan-mandated tests ----------------------------------------------------------

func TestHandleRequest_BarcodeOK(t *testing.T) {
	t.Parallel()
	offProv := &stubProvider{src: nutrition.SourceOFF, barcodeRsp: highApple(nutrition.SourceOFF)}
	router := nutrition.NewRouter(nutrition.RouterConfig{OFF: offProv})
	h := &handler{router: router, logger: ql()}

	req := bedrockRequest{
		APIPath:    "/barcode",
		HTTPMethod: "POST",
		RequestBody: map[string]map[string]any{
			"content": {"application/json": map[string]any{"properties": []any{map[string]any{"name": "barcode", "value": "3017620422003"}}}},
		},
	}
	resp, err := h.handle(context.Background(), req)
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	if resp.Response.HTTPStatusCode != 200 {
		t.Fatalf("status=%d body=%s", resp.Response.HTTPStatusCode, resp.Response.ResponseBody["application/json"].Body)
	}
	if !strings.Contains(resp.Response.ResponseBody["application/json"].Body, `"source":"off"`) {
		t.Errorf("expected off source in body: %s", resp.Response.ResponseBody["application/json"].Body)
	}
}

func TestHandleRequest_SearchOK(t *testing.T) {
	t.Parallel()
	usdaProv := &stubProvider{src: nutrition.SourceUSDA, searchRsp: []nutrition.NormalizedFood{*highApple(nutrition.SourceUSDA)}}
	router := nutrition.NewRouter(nutrition.RouterConfig{USDA: usdaProv})
	h := &handler{router: router, logger: ql()}

	req := bedrockRequest{
		APIPath:    "/search",
		HTTPMethod: "POST",
		RequestBody: map[string]map[string]any{
			"content": {"application/json": map[string]any{"properties": []any{
				map[string]any{"name": "query", "value": "apple"},
				map[string]any{"name": "hint", "value": ""},
				map[string]any{"name": "maxResults", "value": float64(1)},
			}}},
		},
	}
	resp, err := h.handle(context.Background(), req)
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	if resp.Response.HTTPStatusCode != 200 {
		t.Fatalf("status=%d body=%s", resp.Response.HTTPStatusCode, resp.Response.ResponseBody["application/json"].Body)
	}
	body := resp.Response.ResponseBody["application/json"].Body
	if !strings.Contains(body, `"source":"usda"`) {
		t.Errorf("expected usda source in body: %s", body)
	}
}

func TestHandleRequest_UnknownPath_404(t *testing.T) {
	t.Parallel()
	router := nutrition.NewRouter(nutrition.RouterConfig{})
	h := &handler{router: router, logger: ql()}
	req := bedrockRequest{APIPath: "/unknown", HTTPMethod: "POST"}
	resp, err := h.handle(context.Background(), req)
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	if resp.Response.HTTPStatusCode != 404 {
		t.Errorf("status=%d", resp.Response.HTTPStatusCode)
	}
}

// Additional required tests ---------------------------------------------------

func TestHandleRequest_BarcodeMissingParam_400(t *testing.T) {
	t.Parallel()
	router := nutrition.NewRouter(nutrition.RouterConfig{})
	h := &handler{router: router, logger: ql()}

	// Request body has no "barcode" field.
	req := bedrockRequest{
		APIPath:    "/barcode",
		HTTPMethod: "POST",
		RequestBody: map[string]map[string]any{
			"content": {"application/json": map[string]any{"properties": []any{}}},
		},
	}
	resp, err := h.handle(context.Background(), req)
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	if resp.Response.HTTPStatusCode != 400 {
		t.Errorf("status=%d want 400", resp.Response.HTTPStatusCode)
	}
}

func TestHandleRequest_SearchMissingQuery_400(t *testing.T) {
	t.Parallel()
	router := nutrition.NewRouter(nutrition.RouterConfig{})
	h := &handler{router: router, logger: ql()}

	// Request body has no "query" field.
	req := bedrockRequest{
		APIPath:    "/search",
		HTTPMethod: "POST",
		RequestBody: map[string]map[string]any{
			"content": {"application/json": map[string]any{"properties": []any{}}},
		},
	}
	resp, err := h.handle(context.Background(), req)
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	if resp.Response.HTTPStatusCode != 400 {
		t.Errorf("status=%d want 400", resp.Response.HTTPStatusCode)
	}
}

func TestHandleRequest_PascalCaseRequestBody(t *testing.T) {
	t.Parallel()
	// Use PascalCase outer key "Content" with inner array format (Name/Value capitalized),
	// mirroring the alternative Bedrock format from usda-mcp/main.go.
	offProv := &stubProvider{src: nutrition.SourceOFF, barcodeRsp: highApple(nutrition.SourceOFF)}
	router := nutrition.NewRouter(nutrition.RouterConfig{OFF: offProv})
	h := &handler{router: router, logger: ql()}

	// The PascalCase format: RequestBody["Content"]["application/json"] is a []any of
	// {Name, Value} maps (capital N and V).
	req := bedrockRequest{
		APIPath:    "/barcode",
		HTTPMethod: "POST",
		RequestBody: map[string]map[string]any{
			"Content": {
				"application/json": []any{
					map[string]any{"Name": "barcode", "Value": "3017620422003"},
				},
			},
		},
	}
	resp, err := h.handle(context.Background(), req)
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	if resp.Response.HTTPStatusCode != 200 {
		t.Fatalf("status=%d body=%s", resp.Response.HTTPStatusCode, resp.Response.ResponseBody["application/json"].Body)
	}
	if !strings.Contains(resp.Response.ResponseBody["application/json"].Body, `"source":"off"`) {
		t.Errorf("expected off source in body: %s", resp.Response.ResponseBody["application/json"].Body)
	}
}

// TestHandleRequest_RealBedrockContentWrapper exercises the shape AWS Bedrock
// actually sends for an OpenAPI action group: requestBody.content["application/json"].properties.
// The lowercase "content" wrapper MUST be traversed (see the proven-working
// usda-mcp Format 1 and scripts/smoke-test-nutrition-mcp.sh).
func TestHandleRequest_RealBedrockContentWrapper(t *testing.T) {
	t.Parallel()
	usdaProv := &stubProvider{src: nutrition.SourceUSDA, searchRsp: []nutrition.NormalizedFood{*highApple(nutrition.SourceUSDA)}}
	router := nutrition.NewRouter(nutrition.RouterConfig{USDA: usdaProv})
	h := &handler{router: router, logger: ql()}

	req := bedrockRequest{
		APIPath:    "/search",
		HTTPMethod: "POST",
		RequestBody: map[string]map[string]any{
			"content": {
				"application/json": map[string]any{
					"properties": []any{
						map[string]any{"name": "query", "value": "apple"},
						map[string]any{"name": "maxResults", "value": float64(1)},
					},
				},
			},
		},
	}
	resp, err := h.handle(context.Background(), req)
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	if resp.Response.HTTPStatusCode != 200 {
		t.Fatalf("status=%d body=%s", resp.Response.HTTPStatusCode, resp.Response.ResponseBody["application/json"].Body)
	}
	if !strings.Contains(resp.Response.ResponseBody["application/json"].Body, `"source":"usda"`) {
		t.Errorf("expected usda source in body: %s", resp.Response.ResponseBody["application/json"].Body)
	}
}

// recordingProvider records the max argument received by Search.
type recordingProvider struct {
	src     nutrition.Source
	lastMax int
}

func (r *recordingProvider) Source() nutrition.Source { return r.src }
func (r *recordingProvider) Search(_ context.Context, _ *slog.Logger, _ string, _ nutrition.Hint, max int) ([]nutrition.NormalizedFood, error) {
	r.lastMax = max
	return []nutrition.NormalizedFood{*highApple(r.src)}, nil
}
func (r *recordingProvider) LookupBarcode(_ context.Context, _ *slog.Logger, _ string) (*nutrition.NormalizedFood, error) {
	return nil, nil
}

func TestHandleRequest_PascalCase_MaxResultsHonored(t *testing.T) {
	t.Parallel()
	rec := &recordingProvider{src: nutrition.SourceUSDA}
	router := nutrition.NewRouter(nutrition.RouterConfig{USDA: rec})
	h := &handler{router: router, logger: ql()}

	// Send maxResults in PascalCase Format 2 with a non-default value of 7.
	req := bedrockRequest{
		APIPath:    "/search",
		HTTPMethod: "POST",
		RequestBody: map[string]map[string]any{
			"Content": {
				"application/json": []any{
					map[string]any{"Name": "query", "Value": "apple"},
					map[string]any{"Name": "maxResults", "Value": "7"},
				},
			},
		},
	}
	resp, err := h.handle(context.Background(), req)
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	if resp.Response.HTTPStatusCode != 200 {
		t.Fatalf("status=%d body=%s", resp.Response.HTTPStatusCode, resp.Response.ResponseBody["application/json"].Body)
	}
	if rec.lastMax != 7 {
		t.Errorf("router received max=%d, want 7", rec.lastMax)
	}
}

// fakeDDB is a minimal DynamoAPI implementation for cache testing.
type fakeDDB struct {
	store   map[string]string // key → JSON
	putKeys []string          // keys written via PutItem
}

func newFakeDDB() *fakeDDB {
	return &fakeDDB{store: map[string]string{}}
}

func (f *fakeDDB) GetItem(_ context.Context, in *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
	pk := in.Key["cache_key"].(*dynamotypes.AttributeValueMemberS).Value
	v, ok := f.store[pk]
	if !ok {
		return &dynamodb.GetItemOutput{}, nil
	}
	return &dynamodb.GetItemOutput{
		Item: map[string]dynamotypes.AttributeValue{
			"cache_key": &dynamotypes.AttributeValueMemberS{Value: pk},
			"result":    &dynamotypes.AttributeValueMemberS{Value: v},
		},
	}, nil
}

func (f *fakeDDB) PutItem(_ context.Context, in *dynamodb.PutItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error) {
	pk := in.Item["cache_key"].(*dynamotypes.AttributeValueMemberS).Value
	res := in.Item["result"].(*dynamotypes.AttributeValueMemberS).Value
	f.store[pk] = res
	f.putKeys = append(f.putKeys, pk)
	return &dynamodb.PutItemOutput{}, nil
}

func TestHandleRequest_BarcodeReturnsCachedResponse(t *testing.T) {
	t.Parallel()

	// Pre-populate the cache with a known barcode response.
	cachedFood := nutrition.NormalizedFood{
		Source: nutrition.SourceOFF,
		Name:   "Cached Nutella",
		Nutrition: nutrition.Nutrients{
			Kcal: ptr(539.0), ProteinG: ptr(6.3), CarbsG: ptr(57.5), FatG: ptr(30.9),
			FiberG: ptr(2.0), SugarsG: ptr(56.3),
		},
		Confidence: nutrition.ConfidenceHigh,
	}
	cachedResp := nutrition.BarcodeResponse{
		Food:           &cachedFood,
		ProvidersTried: []nutrition.Source{nutrition.SourceOFF},
		Degraded:       false,
	}
	cachedJSON, _ := json.Marshal(cachedResp)

	fd := newFakeDDB()
	fd.store["barcode:3017620422003"] = string(cachedJSON)

	cache := nutrition.NewCache(fd, "test-table")

	// Provider should NOT be called when cache hits.
	offProv := &stubProvider{src: nutrition.SourceOFF, barcodeRsp: highApple(nutrition.SourceOFF)}
	router := nutrition.NewRouter(nutrition.RouterConfig{OFF: offProv})
	h := &handler{router: router, cache: cache, logger: ql()}

	req := bedrockRequest{
		APIPath:    "/barcode",
		HTTPMethod: "POST",
		RequestBody: map[string]map[string]any{
			"content": {"application/json": map[string]any{"properties": []any{map[string]any{"name": "barcode", "value": "3017620422003"}}}},
		},
	}
	resp, err := h.handle(context.Background(), req)
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	if resp.Response.HTTPStatusCode != 200 {
		t.Fatalf("status=%d", resp.Response.HTTPStatusCode)
	}
	body := resp.Response.ResponseBody["application/json"].Body
	if !strings.Contains(body, "Cached Nutella") {
		t.Errorf("expected cached food name in body: %s", body)
	}
}

func TestHandleRequest_HighConfidenceResultIsCached(t *testing.T) {
	t.Parallel()

	fd := newFakeDDB()
	cache := nutrition.NewCache(fd, "test-table")

	offProv := &stubProvider{src: nutrition.SourceOFF, barcodeRsp: highApple(nutrition.SourceOFF)}
	router := nutrition.NewRouter(nutrition.RouterConfig{OFF: offProv})
	h := &handler{router: router, cache: cache, logger: ql()}

	req := bedrockRequest{
		APIPath:    "/barcode",
		HTTPMethod: "POST",
		RequestBody: map[string]map[string]any{
			"content": {"application/json": map[string]any{"properties": []any{map[string]any{"name": "barcode", "value": "1234567890"}}}},
		},
	}
	resp, err := h.handle(context.Background(), req)
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	if resp.Response.HTTPStatusCode != 200 {
		t.Fatalf("status=%d", resp.Response.HTTPStatusCode)
	}

	// A high-confidence result should have triggered PutBarcode.
	if len(fd.putKeys) == 0 {
		t.Error("expected PutBarcode to be called for high-confidence result, but no puts recorded")
	}
	if fd.putKeys[0] != "barcode:1234567890" {
		t.Errorf("cache key = %q, want %q", fd.putKeys[0], "barcode:1234567890")
	}
	// Round-trip the stored JSON to confirm it is well-formed.
	var stored nutrition.BarcodeResponse
	if err := json.Unmarshal([]byte(fd.store["barcode:1234567890"]), &stored); err != nil {
		t.Errorf("stored cache value is not valid BarcodeResponse JSON: %v", err)
	}
}
