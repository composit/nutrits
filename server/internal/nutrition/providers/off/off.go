// Package off is an Open Food Facts client returning NormalizedFood values.
package off

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/nutrition"
)

const (
	// DefaultProductBaseURL serves the read-only barcode product lookup.
	DefaultProductBaseURL = "https://world.openfoodfacts.org"
	// DefaultSearchBaseURL is the modern text-search endpoint.
	DefaultSearchBaseURL = "https://search.openfoodfacts.org"
	// BaseUserAgent identifies us politely per OFF guidelines. A contact is
	// appended when Config.Contact is set.
	BaseUserAgent = "nutrits-nutrition-mcp/1"
)

// Config controls a Client.
type Config struct {
	ProductBaseURL string
	SearchBaseURL  string
	Timeout        time.Duration
	// Contact (e.g. an email address) is appended to the User-Agent, as OFF
	// asks API clients to provide. Optional.
	Contact string
}

// Client talks to OFF.
type Client struct {
	cfg       Config
	http      *http.Client
	userAgent string
}

// NewClient builds a Client. Timeouts and base URLs default if zero.
func NewClient(cfg Config) *Client {
	if cfg.ProductBaseURL == "" {
		cfg.ProductBaseURL = DefaultProductBaseURL
	}
	if cfg.SearchBaseURL == "" {
		cfg.SearchBaseURL = DefaultSearchBaseURL
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 1500 * time.Millisecond
	}
	ua := BaseUserAgent
	if c := strings.TrimSpace(cfg.Contact); c != "" {
		ua += " (" + c + ")"
	}
	return &Client{cfg: cfg, http: &http.Client{Timeout: cfg.Timeout}, userAgent: ua}
}

type rawProductResp struct {
	Status  int        `json:"status"`
	Product rawProduct `json:"product"`
}

// rawProduct is used for both the barcode and search endpoints.
// The "brands" field is string in the barcode API but an array in the
// search API, so we use json.RawMessage and decode it lazily in brandsString.
type rawProduct struct {
	Code          string                 `json:"code"`
	ProductName   string                 `json:"product_name"`
	ProductNameEN string                 `json:"product_name_en"`
	Brands        json.RawMessage        `json:"brands"`
	Nutriments    map[string]interface{} `json:"nutriments"`
}

// brandsString coerces brands (string or []string) to a single string.
func (p rawProduct) brandsString() string {
	if len(p.Brands) == 0 {
		return ""
	}
	// Try string first (barcode endpoint).
	var s string
	if err := json.Unmarshal(p.Brands, &s); err == nil {
		return s
	}
	// Fall back to array (search endpoint).
	var arr []string
	if err := json.Unmarshal(p.Brands, &arr); err == nil {
		return strings.Join(arr, ", ")
	}
	return ""
}

type rawSearchResp struct {
	Count int          `json:"count"`
	Hits  []rawProduct `json:"hits"`
}

// Source identifies this provider.
func (c *Client) Source() nutrition.Source { return nutrition.SourceOFF }

// LookupBarcode returns nil, nil when the barcode is unknown (status != 1).
func (c *Client) LookupBarcode(ctx context.Context, logger *slog.Logger, barcode string) (*nutrition.NormalizedFood, error) {
	u := fmt.Sprintf("%s/api/v2/product/%s.json", c.cfg.ProductBaseURL, url.PathEscape(barcode))
	var r rawProductResp
	if err := c.do(ctx, logger, u, &r); err != nil {
		return nil, err
	}
	if r.Status != 1 {
		return nil, nil
	}
	nf := normalize(r.Product)
	nf.Barcode = barcode
	return &nf, nil
}

// Search returns top-N hits by relevance (OFF's default ranking). The hint is
// accepted for interface compatibility and currently ignored.
func (c *Client) Search(ctx context.Context, logger *slog.Logger, query string, _ nutrition.Hint, max int) ([]nutrition.NormalizedFood, error) {
	if max <= 0 {
		max = 3
	}
	u, err := url.Parse(c.cfg.SearchBaseURL + "/search")
	if err != nil {
		return nil, fmt.Errorf("off: bad SearchBaseURL: %w", err)
	}
	q := u.Query()
	q.Set("q", query)
	q.Set("page_size", strconv.Itoa(max))
	u.RawQuery = q.Encode()

	var r rawSearchResp
	if err := c.do(ctx, logger, u.String(), &r); err != nil {
		return nil, err
	}
	out := make([]nutrition.NormalizedFood, 0, len(r.Hits))
	for _, p := range r.Hits {
		out = append(out, normalize(p))
	}
	return out, nil
}

func (c *Client) do(ctx context.Context, logger *slog.Logger, fullURL string, out any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", fullURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", c.userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("off: status %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		logger.Warn("off: decode error", "url", fullURL, "error", err)
		return err
	}
	return nil
}

func normalize(p rawProduct) nutrition.NormalizedFood {
	name := p.ProductName
	if name == "" {
		name = p.ProductNameEN
	}
	nf := nutrition.NormalizedFood{
		Source:   nutrition.SourceOFF,
		SourceID: p.Code,
		Name:     name,
		Brand:    p.brandsString(),
		FoodType: nutrition.FoodTypeBranded, // OFF is primarily a branded-product DB
		Barcode:  p.Code,
		Nutrition: nutrition.Nutrients{
			Kcal:          floatFrom(p.Nutriments["energy-kcal_100g"]),
			ProteinG:      floatFrom(p.Nutriments["proteins_100g"]),
			CarbsG:        floatFrom(p.Nutriments["carbohydrates_100g"]),
			FatG:          floatFrom(p.Nutriments["fat_100g"]),
			FiberG:        floatFrom(p.Nutriments["fiber_100g"]),
			SugarsG:       floatFrom(p.Nutriments["sugars_100g"]),
			SodiumMg:      sodiumMgFrom(p.Nutriments),
			SaturatedFatG: floatFrom(p.Nutriments["saturated-fat_100g"]),
		},
	}
	nf.Confidence = nutrition.ScoreConfidence(nf.Nutrition)
	nf.MatchScore = macroCompleteness(nf.Nutrition)
	return nf
}

// floatFrom extracts a float64 from values that may arrive as float64 or string
// (OFF's JSON is loosely typed).
func floatFrom(v interface{}) *float64 {
	switch x := v.(type) {
	case float64:
		f := x
		return &f
	case string:
		if f, err := strconv.ParseFloat(x, 64); err == nil {
			return &f
		}
	}
	return nil
}

// sodiumMgFrom converts sodium_100g (stored in grams by OFF) to milligrams.
func sodiumMgFrom(nutr map[string]interface{}) *float64 {
	if v := floatFrom(nutr["sodium_100g"]); v != nil {
		mg := *v * 1000
		return &mg
	}
	return nil
}

func macroCompleteness(n nutrition.Nutrients) float64 {
	c := 0
	for _, p := range []*float64{n.Kcal, n.ProteinG, n.CarbsG, n.FatG} {
		if p != nil {
			c++
		}
	}
	return float64(c) / 4.0
}
