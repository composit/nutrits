package nutrition

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	dynamotypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// DynamoAPI is the subset of the DynamoDB client we use; defined to allow fake
// implementations in tests without spinning up localstack.
type DynamoAPI interface {
	GetItem(ctx context.Context, in *dynamodb.GetItemInput, opts ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error)
	PutItem(ctx context.Context, in *dynamodb.PutItemInput, opts ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error)
}

// Cache stores BarcodeResponse / SearchResponse JSON keyed by query kind.
type Cache struct {
	ddb       DynamoAPI
	tableName string
}

// NewCache builds a Cache. tableName is the DynamoDB table name.
func NewCache(ddb DynamoAPI, tableName string) *Cache {
	return &Cache{ddb: ddb, tableName: tableName}
}

// keys ---------------------------------------------------------------

func barcodeKey(barcode string) string {
	return "barcode:" + strings.ToLower(strings.TrimSpace(barcode))
}

func searchKey(query string, hint Hint) string {
	q := strings.ToLower(strings.TrimSpace(query))
	return "search:" + q + ":" + string(hint)
}

// shouldWrite encodes the spec §4 cache-write rule.
func shouldWriteBarcode(b BarcodeResponse) bool {
	if b.Degraded || b.Food == nil {
		return false
	}
	return b.Food.Confidence == ConfidenceHigh
}

func shouldWriteSearch(s SearchResponse) bool {
	if s.Degraded || len(s.Foods) == 0 {
		return false
	}
	return s.Foods[0].Confidence == ConfidenceHigh
}

// GetBarcode --------------------------------------------------------

// GetBarcode returns the cached response if present.
func (c *Cache) GetBarcode(ctx context.Context, logger *slog.Logger, barcode string) (BarcodeResponse, bool, error) {
	var out BarcodeResponse
	raw, ok, err := c.getRaw(ctx, logger, barcodeKey(barcode))
	if err != nil || !ok {
		return out, ok, err
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return out, false, fmt.Errorf("cache decode: %w", err)
	}
	return out, true, nil
}

// PutBarcode writes the response if the cache-write rule allows it.
func (c *Cache) PutBarcode(ctx context.Context, logger *slog.Logger, barcode string, b BarcodeResponse, ttl time.Duration) error {
	if !shouldWriteBarcode(b) {
		return nil
	}
	return c.putRaw(ctx, logger, barcodeKey(barcode), b, ttl)
}

// GetSearch / PutSearch ---------------------------------------------

// GetSearch returns the cached response if present.
func (c *Cache) GetSearch(ctx context.Context, logger *slog.Logger, query string, hint Hint) (SearchResponse, bool, error) {
	var out SearchResponse
	raw, ok, err := c.getRaw(ctx, logger, searchKey(query, hint))
	if err != nil || !ok {
		return out, ok, err
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return out, false, fmt.Errorf("cache decode: %w", err)
	}
	return out, true, nil
}

// PutSearch writes the response if the cache-write rule allows it.
func (c *Cache) PutSearch(ctx context.Context, logger *slog.Logger, query string, hint Hint, s SearchResponse, ttl time.Duration) error {
	if !shouldWriteSearch(s) {
		return nil
	}
	return c.putRaw(ctx, logger, searchKey(query, hint), s, ttl)
}

// raw helpers -------------------------------------------------------

func (c *Cache) getRaw(ctx context.Context, logger *slog.Logger, key string) (string, bool, error) {
	resp, err := c.ddb.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(c.tableName),
		Key: map[string]dynamotypes.AttributeValue{
			"cache_key": &dynamotypes.AttributeValueMemberS{Value: key},
		},
	})
	if err != nil {
		return "", false, fmt.Errorf("cache get: %w", err)
	}
	if len(resp.Item) == 0 {
		return "", false, nil
	}
	v, ok := resp.Item["result"].(*dynamotypes.AttributeValueMemberS)
	if !ok {
		// Item exists but result attribute is missing or wrong type — treat as miss.
		logger.Warn("cache: item missing result attribute", "key", key)
		return "", false, nil
	}
	return v.Value, true, nil
}

func (c *Cache) putRaw(ctx context.Context, logger *slog.Logger, key string, value any, ttl time.Duration) error {
	b, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("cache encode: %w", err)
	}
	ttlEpoch := time.Now().Add(ttl).Unix()
	_, err = c.ddb.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(c.tableName),
		Item: map[string]dynamotypes.AttributeValue{
			"cache_key": &dynamotypes.AttributeValueMemberS{Value: key},
			"result":    &dynamotypes.AttributeValueMemberS{Value: string(b)},
			"ttl":       &dynamotypes.AttributeValueMemberN{Value: strconv.FormatInt(ttlEpoch, 10)},
		},
	})
	if err != nil {
		return fmt.Errorf("cache put: %w", err)
	}
	logger.Debug("nutrition cache write", "key", key, "size_bytes", len(b))
	return nil
}
