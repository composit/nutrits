package nutrition_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	dynamotypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/mr_mattr/nutrits/server/internal/nutrition"
)

type fakeDDB struct {
	store    map[string]string
	getErr   error
	putErr   error
	getCalls int
	putCalls int
}

func (f *fakeDDB) GetItem(ctx context.Context, in *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
	f.getCalls++
	if f.getErr != nil {
		return nil, f.getErr
	}
	pk := in.Key["cache_key"].(*dynamotypes.AttributeValueMemberS).Value
	v, ok := f.store[pk]
	if !ok {
		return &dynamodb.GetItemOutput{}, nil
	}
	return &dynamodb.GetItemOutput{
		Item: map[string]dynamotypes.AttributeValue{
			"cache_key": &dynamotypes.AttributeValueMemberS{Value: pk},
			"result":    &dynamotypes.AttributeValueMemberS{Value: v},
			"ttl":       &dynamotypes.AttributeValueMemberN{Value: "9999999999"},
		},
	}, nil
}

func (f *fakeDDB) PutItem(ctx context.Context, in *dynamodb.PutItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error) {
	f.putCalls++
	if f.putErr != nil {
		return nil, f.putErr
	}
	if f.store == nil {
		f.store = map[string]string{}
	}
	pk := in.Item["cache_key"].(*dynamotypes.AttributeValueMemberS).Value
	res := in.Item["result"].(*dynamotypes.AttributeValueMemberS).Value
	f.store[pk] = res
	return &dynamodb.PutItemOutput{}, nil
}

func qlc() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestCache_BarcodeKey_RoundTrip(t *testing.T) {
	t.Parallel()
	ddb := &fakeDDB{}
	c := nutrition.NewCache(ddb, "tbl-test")
	resp := nutrition.BarcodeResponse{
		Food: &nutrition.NormalizedFood{Source: nutrition.SourceOFF, Name: "x", Confidence: nutrition.ConfidenceHigh},
	}
	if err := c.PutBarcode(context.Background(), qlc(), "12345", resp, time.Hour); err != nil {
		t.Fatalf("PutBarcode: %v", err)
	}
	if ddb.putCalls != 1 {
		t.Errorf("put calls=%d", ddb.putCalls)
	}
	got, ok, err := c.GetBarcode(context.Background(), qlc(), "12345")
	if err != nil || !ok {
		t.Fatalf("GetBarcode ok=%v err=%v", ok, err)
	}
	if got.Food.Name != "x" {
		t.Errorf("round-trip lost data")
	}
}

func TestBarcodeKey_LowercasesAndTrims(t *testing.T) {
	t.Parallel()
	ddb := &fakeDDB{}
	c := nutrition.NewCache(ddb, "tbl")
	resp := nutrition.BarcodeResponse{
		Food: &nutrition.NormalizedFood{Source: nutrition.SourceOFF, Name: "y", Confidence: nutrition.ConfidenceHigh},
	}
	if err := c.PutBarcode(context.Background(), qlc(), "  ABC123  ", resp, time.Hour); err != nil {
		t.Fatalf("PutBarcode: %v", err)
	}
	got, ok, err := c.GetBarcode(context.Background(), qlc(), "abc123")
	if err != nil || !ok {
		t.Fatalf("GetBarcode ok=%v err=%v", ok, err)
	}
	if got.Food.Name != "y" {
		t.Errorf("expected cached entry; barcode key not normalized correctly")
	}
}

func TestCache_SearchKey_NormalizesQueryAndHint(t *testing.T) {
	t.Parallel()
	ddb := &fakeDDB{}
	c := nutrition.NewCache(ddb, "tbl")
	resp := nutrition.SearchResponse{Foods: []nutrition.NormalizedFood{{Source: nutrition.SourceUSDA, Confidence: nutrition.ConfidenceHigh}}}

	if err := c.PutSearch(context.Background(), qlc(), "  Apple, Raw  ", nutrition.HintNone, resp, time.Hour); err != nil {
		t.Fatalf("PutSearch: %v", err)
	}
	got, ok, err := c.GetSearch(context.Background(), qlc(), "apple, raw", nutrition.HintNone)
	if err != nil || !ok {
		t.Fatalf("GetSearch ok=%v err=%v", ok, err)
	}
	if len(got.Foods) != 1 {
		t.Errorf("expected 1 food, got %d", len(got.Foods))
	}
}

func TestCache_RefusesToWriteLowConfidenceOrDegraded(t *testing.T) {
	t.Parallel()
	ddb := &fakeDDB{}
	c := nutrition.NewCache(ddb, "tbl")

	// Degraded
	if err := c.PutBarcode(context.Background(), qlc(), "1", nutrition.BarcodeResponse{Degraded: true}, time.Hour); err != nil {
		t.Fatalf("expected nil; got %v", err)
	}
	// Low confidence
	low := nutrition.BarcodeResponse{Food: &nutrition.NormalizedFood{Confidence: nutrition.ConfidenceLow}}
	if err := c.PutBarcode(context.Background(), qlc(), "2", low, time.Hour); err != nil {
		t.Fatalf("expected nil; got %v", err)
	}

	// Degraded search
	if err := c.PutSearch(context.Background(), qlc(), "x", nutrition.HintNone, nutrition.SearchResponse{Degraded: true}, time.Hour); err != nil {
		t.Fatalf("expected nil; got %v", err)
	}
	// Empty Foods
	if err := c.PutSearch(context.Background(), qlc(), "y", nutrition.HintNone, nutrition.SearchResponse{Foods: []nutrition.NormalizedFood{}}, time.Hour); err != nil {
		t.Fatalf("expected nil; got %v", err)
	}
	// Low confidence top result
	lowSearch := nutrition.SearchResponse{Foods: []nutrition.NormalizedFood{{Confidence: nutrition.ConfidenceLow}}}
	if err := c.PutSearch(context.Background(), qlc(), "z", nutrition.HintNone, lowSearch, time.Hour); err != nil {
		t.Fatalf("expected nil; got %v", err)
	}

	if ddb.putCalls != 0 {
		t.Errorf("expected 0 puts; got %d", ddb.putCalls)
	}
}

func TestCache_PropagatesGetItemError(t *testing.T) {
	t.Parallel()
	want := errors.New("ddb down")
	ddb := &fakeDDB{getErr: want}
	c := nutrition.NewCache(ddb, "tbl")
	_, _, err := c.GetBarcode(context.Background(), qlc(), "1")
	if !errors.Is(err, want) {
		t.Fatalf("expected wrapped %v, got %v", want, err)
	}
}

// TestCache_GetItemMissingResultAttr verifies that when DynamoDB returns an item
// without the "result" attribute, the cache treats it as a miss (ok=false, err=nil).
func TestCache_GetItemMissingResultAttr(t *testing.T) {
	t.Parallel()

	// fakeDDB that returns an item map without the "result" key
	ddb := &fakeGetItemDDB{
		output: &dynamodb.GetItemOutput{
			Item: map[string]dynamotypes.AttributeValue{
				"cache_key": &dynamotypes.AttributeValueMemberS{Value: "barcode:999"},
				// "result" is intentionally missing
				"ttl": &dynamotypes.AttributeValueMemberN{Value: "9999999999"},
			},
		},
	}

	c := nutrition.NewCache(ddb, "tbl")
	got, ok, err := c.GetBarcode(context.Background(), qlc(), "999")
	if err != nil {
		t.Fatalf("expected nil error for missing result attr, got %v", err)
	}
	if ok {
		t.Fatalf("expected ok=false (miss) for missing result attr, got ok=true with %+v", got)
	}
}

// TestCache_CorruptedJSON_ReturnsError verifies that when DynamoDB returns an item
// whose "result" attribute is invalid JSON, the cache returns an error (so the
// caller can fall through to the live router).
func TestCache_CorruptedJSON_ReturnsError(t *testing.T) {
	t.Parallel()

	ddb := &fakeGetItemDDB{
		output: &dynamodb.GetItemOutput{
			Item: map[string]dynamotypes.AttributeValue{
				"cache_key": &dynamotypes.AttributeValueMemberS{Value: "barcode:corrupt"},
				"result":    &dynamotypes.AttributeValueMemberS{Value: `{not valid json`},
				"ttl":       &dynamotypes.AttributeValueMemberN{Value: "9999999999"},
			},
		},
	}

	c := nutrition.NewCache(ddb, "tbl")
	_, ok, err := c.GetBarcode(context.Background(), qlc(), "corrupt")
	if err == nil {
		t.Fatal("expected an error for corrupted JSON, got nil")
	}
	if ok {
		t.Error("expected ok=false when JSON decode fails")
	}
}

// fakeGetItemDDB always returns a fixed GetItemOutput for any key.
type fakeGetItemDDB struct {
	output *dynamodb.GetItemOutput
}

func (f *fakeGetItemDDB) GetItem(_ context.Context, _ *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
	return f.output, nil
}

func (f *fakeGetItemDDB) PutItem(_ context.Context, _ *dynamodb.PutItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error) {
	return &dynamodb.PutItemOutput{}, nil
}
