// Package fatsecret is a FatSecret Platform API client returning NormalizedFood values.
// It handles OAuth 2.0 client_credentials token caching and detects the
// IP-allowlist error code so callers can surface it loudly.
package fatsecret

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/nutrition"
)

const (
	// DefaultAPIBaseURL is the FatSecret REST API root.
	DefaultAPIBaseURL = "https://platform.fatsecret.com"
	// DefaultOAuthBaseURL is the OAuth 2.0 token endpoint host.
	DefaultOAuthBaseURL = "https://oauth.fatsecret.com"
	// invalidIPErrorCode is FatSecret error code 21 ("Invalid IP address detected").
	invalidIPErrorCode = 21
	// tokenRefreshLeadTime is how early to refresh the OAuth token before its real expiry.
	tokenRefreshLeadTime = 5 * time.Minute
	// oauthScope is the space-separated set of OAuth scopes requested for the
	// client_credentials token. "barcode" is required for food.find_id_for_barcode.
	oauthScope = "basic barcode"
)

// ErrIPNotAllowlisted indicates the caller's egress IP is not on the FatSecret allowlist.
// Operator must add the NAT EIP in the FatSecret developer console.
var ErrIPNotAllowlisted = errors.New("fatsecret: caller IP not allowlisted")

// Config controls a Client.
type Config struct {
	APIBaseURL   string
	OAuthBaseURL string
	ClientID     string
	ClientSecret string
	Timeout      time.Duration
}

// Client talks to FatSecret with an in-memory OAuth token cache.
type Client struct {
	cfg  Config
	http *http.Client

	mu        sync.Mutex
	token     string
	expiresAt time.Time
}

// NewClient builds a Client.
func NewClient(cfg Config) *Client {
	if cfg.APIBaseURL == "" {
		cfg.APIBaseURL = DefaultAPIBaseURL
	}
	if cfg.OAuthBaseURL == "" {
		cfg.OAuthBaseURL = DefaultOAuthBaseURL
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 1500 * time.Millisecond
	}
	return &Client{cfg: cfg, http: &http.Client{Timeout: cfg.Timeout}}
}

// Source identifies this provider so Search/LookupBarcode together satisfy nutrition.Provider.
func (c *Client) Source() nutrition.Source { return nutrition.SourceFatSecret }

type tokenResp struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
}

func (c *Client) getToken(ctx context.Context, logger *slog.Logger) (string, error) {
	// Note: this mutex is held across the OAuth HTTP call. Under concurrent
	// load with N goroutines, the first does the network round-trip while
	// the others queue. For Lambda's typical 1-request-per-container pattern
	// this is fine; if we deploy this client to a server with high concurrency,
	// switch to singleflight (golang.org/x/sync/singleflight) so only one
	// network request fires per cache miss while all callers receive the result.
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && time.Now().Add(tokenRefreshLeadTime).Before(c.expiresAt) {
		return c.token, nil
	}
	auth := base64.StdEncoding.EncodeToString([]byte(c.cfg.ClientID + ":" + c.cfg.ClientSecret))
	// "basic" covers foods.search/food.get; "barcode" is required for
	// food.find_id_for_barcode. Without it FatSecret returns error 14
	// ("Missing scope: scope 'barcode'") on every barcode lookup. The account
	// plan must entitle the barcode scope for this request to be granted.
	form := url.Values{
		"grant_type": {"client_credentials"},
		"scope":      {oauthScope},
	}
	body := strings.NewReader(form.Encode())
	req, err := http.NewRequestWithContext(ctx, "POST", c.cfg.OAuthBaseURL+"/connect/token", body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Basic "+auth)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("fatsecret oauth: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("fatsecret oauth: status %d", resp.StatusCode)
	}
	var tr tokenResp
	if err := json.NewDecoder(resp.Body).Decode(&tr); err != nil {
		return "", fmt.Errorf("fatsecret oauth decode: %w", err)
	}
	if tr.AccessToken == "" {
		return "", errors.New("fatsecret oauth: empty access_token")
	}
	c.token = tr.AccessToken
	expiresIn := tr.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 60 // defensive: avoid thrashing OAuth on bad server response
		logger.Warn("fatsecret: oauth response had non-positive expires_in; defaulting to 60s", "got", tr.ExpiresIn)
	}
	c.expiresAt = time.Now().Add(time.Duration(expiresIn) * time.Second)
	logger.Info("fatsecret: oauth token refreshed", "expires_in_s", tr.ExpiresIn)
	return c.token, nil
}

// invalidateToken clears the cached OAuth token so the next call will re-fetch.
// Call this when the server returns 401 to handle server-side token revocation.
func (c *Client) invalidateToken() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.token = ""
	c.expiresAt = time.Time{}
}

// errorEnvelope decodes any FS response to detect provider errors.
type errorEnvelope struct {
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// decodeWithErrorCheck first tries to parse the response as an error envelope;
// if there's no error field, it parses into out.
func decodeWithErrorCheck(b []byte, out any, logger *slog.Logger) error {
	var env errorEnvelope
	if err := json.Unmarshal(b, &env); err == nil && env.Error != nil {
		if env.Error.Code == invalidIPErrorCode {
			logger.Error("fatsecret: IP not allowlisted — operator must update FatSecret developer console",
				"code", env.Error.Code, "message", env.Error.Message)
			return ErrIPNotAllowlisted
		}
		return fmt.Errorf("fatsecret error %d: %s", env.Error.Code, env.Error.Message)
	}
	return json.Unmarshal(b, out)
}

// Search hits /rest/server.api?method=foods.search and fetches details for top hits.
// The hint is accepted for interface compatibility and currently ignored.
func (c *Client) Search(ctx context.Context, logger *slog.Logger, query string, _ nutrition.Hint, max int) ([]nutrition.NormalizedFood, error) {
	if max <= 0 {
		max = 3
	}
	body, err := c.getJSON(ctx, logger, c.cfg.APIBaseURL+"/rest/server.api", url.Values{
		"method":            {"foods.search"},
		"search_expression": {query},
		"format":            {"json"},
		"max_results":       {strconv.Itoa(max)},
	})
	if err != nil {
		return nil, err
	}
	var sr struct {
		Foods struct {
			Food json.RawMessage `json:"food"`
		} `json:"foods"`
	}
	if err := decodeWithErrorCheck(body, &sr, logger); err != nil {
		return nil, err
	}
	foods, err := parseFoodList(sr.Foods.Food)
	if err != nil {
		return nil, err
	}
	out := make([]nutrition.NormalizedFood, 0, len(foods))
	for _, f := range foods {
		detail, err := c.fetchDetail(ctx, logger, f.FoodID)
		if err != nil {
			logger.Warn("fatsecret: detail fetch failed; skipping", "food_id", f.FoodID, "error", err)
			continue
		}
		out = append(out, normalize(*detail, logger))
	}
	return out, nil
}

// LookupBarcode resolves a GTIN/UPC. Returns nil, nil when not found.
func (c *Client) LookupBarcode(ctx context.Context, logger *slog.Logger, barcode string) (*nutrition.NormalizedFood, error) {
	// FatSecret expects GTIN-13; pad UPC-12 with a leading zero.
	gtin13 := barcode
	if len(barcode) == 12 {
		gtin13 = "0" + barcode
	}
	body, err := c.getJSON(ctx, logger, c.cfg.APIBaseURL+"/rest/server.api", url.Values{
		"method":  {"food.find_id_for_barcode"},
		"barcode": {gtin13},
		"format":  {"json"},
	})
	if err != nil {
		return nil, err
	}
	var br struct {
		FoodID struct {
			Value string `json:"value"`
		} `json:"food_id"`
	}
	if err := decodeWithErrorCheck(body, &br, logger); err != nil {
		return nil, err
	}
	id := br.FoodID.Value
	if id == "" || id == "0" {
		return nil, nil
	}
	detail, err := c.fetchDetail(ctx, logger, id)
	if err != nil {
		return nil, err
	}
	nf := normalize(*detail, logger)
	nf.Barcode = barcode
	return &nf, nil
}

func (c *Client) fetchDetail(ctx context.Context, logger *slog.Logger, foodID string) (*foodDetail, error) {
	body, err := c.getJSON(ctx, logger, c.cfg.APIBaseURL+"/rest/server.api", url.Values{
		"method":  {"food.get.v4"},
		"food_id": {foodID},
		"format":  {"json"},
	})
	if err != nil {
		return nil, err
	}
	var d struct {
		Food foodDetail `json:"food"`
	}
	if err := decodeWithErrorCheck(body, &d, logger); err != nil {
		return nil, err
	}
	return &d.Food, nil
}

func (c *Client) getJSON(ctx context.Context, logger *slog.Logger, base string, params url.Values) ([]byte, error) {
	token, err := c.getToken(ctx, logger)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(base)
	if err != nil {
		return nil, fmt.Errorf("fatsecret: url.Parse %q: %w", base, err)
	}
	u.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		// Server-side token revocation: clear cache so the next call refreshes.
		c.invalidateToken()
		return nil, fmt.Errorf("fatsecret: status 401 (token invalidated, will refresh)")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fatsecret: status %d", resp.StatusCode)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("fatsecret: read body: %w", err)
	}
	return b, nil
}

// --- raw FatSecret shapes ---------------------------------------------------

type searchFood struct {
	FoodID   string `json:"food_id"`
	FoodName string `json:"food_name"`
}

// parseFoodList handles .foods.food being either an array or a single object.
func parseFoodList(raw json.RawMessage) ([]searchFood, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	// `food` may be either a single object or an array; try array first.
	var arr []searchFood
	if err := json.Unmarshal(raw, &arr); err == nil {
		return arr, nil
	}
	var one searchFood
	if err := json.Unmarshal(raw, &one); err != nil {
		return nil, err
	}
	return []searchFood{one}, nil
}

type foodDetail struct {
	FoodID    string `json:"food_id"`
	FoodName  string `json:"food_name"`
	BrandName string `json:"brand_name"`
	FoodType  string `json:"food_type"`
	Servings  struct {
		Serving json.RawMessage `json:"serving"`
	} `json:"servings"`
}

type serving struct {
	ServingDescription string `json:"serving_description"`
	MetricServingAmt   string `json:"metric_serving_amount"`
	MetricServingUnit  string `json:"metric_serving_unit"`
	Calories           string `json:"calories"`
	Protein            string `json:"protein"`
	Carbohydrate       string `json:"carbohydrate"`
	Fat                string `json:"fat"`
	Fiber              string `json:"fiber"`
	Sugar              string `json:"sugar"`
	Sodium             string `json:"sodium"`
	SaturatedFat       string `json:"saturated_fat"`
}

// firstServing handles .food.servings.serving being either an array or a single object.
func firstServing(raw json.RawMessage) (*serving, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var arr []serving
	if err := json.Unmarshal(raw, &arr); err == nil {
		if len(arr) == 0 {
			return nil, nil
		}
		s := arr[0]
		return &s, nil
	}
	var one serving
	if err := json.Unmarshal(raw, &one); err != nil {
		return nil, err
	}
	return &one, nil
}

func parseFloatPtr(s string) *float64 {
	if s == "" {
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil
	}
	return &f
}

func normalize(d foodDetail, logger *slog.Logger) nutrition.NormalizedFood {
	nf := nutrition.NormalizedFood{
		Source:   nutrition.SourceFatSecret,
		SourceID: d.FoodID,
		Name:     d.FoodName,
		Brand:    d.BrandName,
		FoodType: nutrition.FoodTypeBranded,
	}
	if d.FoodType == "Generic" {
		nf.FoodType = nutrition.FoodTypeGeneric
	}
	s, err := firstServing(d.Servings.Serving)
	if err != nil {
		logger.Warn("fatsecret: malformed serving", "food_id", d.FoodID, "error", err)
	}
	if s == nil {
		nf.Confidence = nutrition.ScoreConfidence(nf.Nutrition)
		return nf
	}
	servingG := parseFloatPtr(s.MetricServingAmt) // treat ml as g per spec §2
	servingNut := nutrition.Nutrients{
		Kcal:          parseFloatPtr(s.Calories),
		ProteinG:      parseFloatPtr(s.Protein),
		CarbsG:        parseFloatPtr(s.Carbohydrate),
		FatG:          parseFloatPtr(s.Fat),
		FiberG:        parseFloatPtr(s.Fiber),
		SugarsG:       parseFloatPtr(s.Sugar),
		SodiumMg:      parseFloatPtr(s.Sodium),
		SaturatedFatG: parseFloatPtr(s.SaturatedFat),
	}
	nf.Serving = &nutrition.Serving{
		Description: s.ServingDescription,
		Grams:       servingG,
		Nutrition:   servingNut,
	}
	if servingG != nil && *servingG > 0 {
		nf.Nutrition = scalePer100g(servingNut, *servingG)
	} else {
		nf.Nutrition = servingNut
	}
	nf.Confidence = nutrition.ScoreConfidence(nf.Nutrition)
	return nf
}

func scalePer100g(n nutrition.Nutrients, grams float64) nutrition.Nutrients {
	factor := 100.0 / grams
	scale := func(p **float64) {
		if *p != nil {
			v := **p * factor
			*p = &v
		}
	}
	out := n
	scale(&out.Kcal)
	scale(&out.ProteinG)
	scale(&out.CarbsG)
	scale(&out.FatG)
	scale(&out.FiberG)
	scale(&out.SugarsG)
	scale(&out.SodiumMg)
	scale(&out.SaturatedFatG)
	return out
}
