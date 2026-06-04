// Package usda is a USDA Food Data Central client that returns NormalizedFood values.
package usda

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

// DefaultBaseURL is the public USDA FDC API.
const DefaultBaseURL = "https://api.nal.usda.gov/fdc/v1"

// Config controls a Client.
type Config struct {
	BaseURL string
	APIKey  string
	Timeout time.Duration
}

// Client talks to the USDA FDC API.
type Client struct {
	cfg  Config
	http *http.Client
}

// NewClient builds a Client. Timeout defaults to 1.5s if zero.
func NewClient(cfg Config) *Client {
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 1500 * time.Millisecond
	}
	return &Client{cfg: cfg, http: &http.Client{Timeout: cfg.Timeout}}
}

type rawSearchResp struct {
	Foods []struct {
		FdcID       int    `json:"fdcId"`
		Description string `json:"description"`
		DataType    string `json:"dataType"`
		BrandOwner  string `json:"brandOwner"`
		GTINUPC     string `json:"gtinUpc"`
	} `json:"foods"`
}

type rawFoodDetail struct {
	FdcID                    int     `json:"fdcId"`
	Description              string  `json:"description"`
	DataType                 string  `json:"dataType"`
	BrandOwner               string  `json:"brandOwner"`
	GTINUPC                  string  `json:"gtinUpc"`
	ServingSize              float64 `json:"servingSize"`
	ServingSizeUnit          string  `json:"servingSizeUnit"`
	HouseholdServingFullText string  `json:"householdServingFullText"`
	FoodNutrients            []struct {
		Nutrient struct {
			Name     string `json:"name"`
			UnitName string `json:"unitName"`
		} `json:"nutrient"`
		Amount float64 `json:"amount"`
	} `json:"foodNutrients"`
	LabelNutrients map[string]struct {
		Value float64 `json:"value"`
	} `json:"labelNutrients"`
}

// Source identifies this provider so Search/LookupBarcode together satisfy nutrition.Provider.
func (c *Client) Source() nutrition.Source { return nutrition.SourceUSDA }

// LookupBarcode searches the USDA FDC database by GTIN/UPC barcode.
// USDA branded foods carry a gtinUpc field; we use it as the search query
// with a Branded dataType filter. Returns nil, nil if no match is found.
func (c *Client) LookupBarcode(ctx context.Context, logger *slog.Logger, barcode string) (*nutrition.NormalizedFood, error) {
	u, err := url.Parse(c.cfg.BaseURL + "/foods/search")
	if err != nil {
		return nil, fmt.Errorf("usda: bad base url: %w", err)
	}
	q := u.Query()
	q.Set("query", barcode)
	q.Set("pageSize", "1")
	q.Set("dataType", "Branded")
	u.RawQuery = q.Encode()

	var sr rawSearchResp
	if err := c.do(ctx, logger, "GET", u.String(), &sr); err != nil {
		return nil, err
	}

	// USDA search returns results matching the query but doesn't filter strictly
	// by GTIN; we look for an exact barcode match in the result set.
	for _, f := range sr.Foods {
		if f.GTINUPC != barcode {
			continue
		}
		detail, err := c.getDetail(ctx, logger, f.FdcID)
		if err != nil {
			return nil, err
		}
		nf := normalize(*detail)
		return &nf, nil
	}
	return nil, nil
}

// Search hits /foods/search, fetches details for each hit, and returns NormalizedFood values.
// hint biases the dataType filter (HintBranded narrows to Branded subset).
func (c *Client) Search(ctx context.Context, logger *slog.Logger, query string, hint nutrition.Hint, max int) ([]nutrition.NormalizedFood, error) {
	if max <= 0 {
		max = 3
	}
	u, err := url.Parse(c.cfg.BaseURL + "/foods/search")
	if err != nil {
		return nil, fmt.Errorf("usda: bad base url: %w", err)
	}
	q := u.Query()
	q.Set("query", query)
	q.Set("pageSize", strconv.Itoa(max))
	if hint == nutrition.HintBranded {
		q.Set("dataType", "Branded")
	}
	u.RawQuery = q.Encode()

	var sr rawSearchResp
	if err := c.do(ctx, logger, "GET", u.String(), &sr); err != nil {
		return nil, err
	}
	out := make([]nutrition.NormalizedFood, 0, len(sr.Foods))
	for _, f := range sr.Foods {
		detail, err := c.getDetail(ctx, logger, f.FdcID)
		if err != nil {
			logger.Warn("usda: detail fetch failed; skipping", "fdcId", f.FdcID, "error", err)
			continue
		}
		out = append(out, normalize(*detail))
	}
	return out, nil
}

func (c *Client) getDetail(ctx context.Context, logger *slog.Logger, fdcID int) (*rawFoodDetail, error) {
	u := fmt.Sprintf("%s/food/%d", c.cfg.BaseURL, fdcID)
	var d rawFoodDetail
	if err := c.do(ctx, logger, "GET", u, &d); err != nil {
		return nil, err
	}
	return &d, nil
}

func (c *Client) do(ctx context.Context, logger *slog.Logger, method, fullURL string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, fullURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Api-Key", c.cfg.APIKey)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("usda: status %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// normalize converts a rawFoodDetail into a NormalizedFood.
//
// USDA Survey (FNDDS), Foundation and SR Legacy carry per-100g values directly
// in FoodNutrients[].Amount. USDA Branded carries per-serving values in
// LabelNutrients plus a ServingSize in ServingSizeUnit; we scale to per-100g
// and preserve the original serving in NormalizedFood.Serving.
func normalize(d rawFoodDetail) nutrition.NormalizedFood {
	nf := nutrition.NormalizedFood{
		Source:   nutrition.SourceUSDA,
		SourceID: strconv.Itoa(d.FdcID),
		Name:     d.Description,
		Brand:    d.BrandOwner,
		Barcode:  d.GTINUPC,
		FoodType: foodTypeFromDataType(d.DataType),
	}

	if d.DataType == "Branded" && len(d.LabelNutrients) > 0 && d.ServingSize > 0 {
		nf.Nutrition = scaleLabelToPer100g(d.LabelNutrients, d.ServingSize, d.ServingSizeUnit)
		nf.Serving = &nutrition.Serving{
			Description: d.HouseholdServingFullText,
			Grams:       servingGrams(d.ServingSize, d.ServingSizeUnit),
			Nutrition:   labelToNutrients(d.LabelNutrients),
		}
	} else {
		nf.Nutrition = nutrientsFromFNDDS(d.FoodNutrients)
	}

	nf.Confidence = nutrition.ScoreConfidence(nf.Nutrition)
	nf.MatchScore = matchScore(d.Description, nf.Nutrition)
	return nf
}

func foodTypeFromDataType(dt string) nutrition.FoodType {
	switch dt {
	case "Branded":
		return nutrition.FoodTypeBranded
	case "Survey (FNDDS)", "Foundation", "SR Legacy":
		return nutrition.FoodTypeGeneric
	default:
		return nutrition.FoodTypeUnknown
	}
}

func nutrientsFromFNDDS(fns []struct {
	Nutrient struct {
		Name     string `json:"name"`
		UnitName string `json:"unitName"`
	} `json:"nutrient"`
	Amount float64 `json:"amount"`
}) nutrition.Nutrients {
	var n nutrition.Nutrients
	for _, fn := range fns {
		name := strings.ToLower(fn.Nutrient.Name)
		unit := strings.ToLower(fn.Nutrient.UnitName)
		amt := fn.Amount
		switch {
		case strings.Contains(name, "energy") && unit == "kcal" && n.Kcal == nil:
			v := amt
			n.Kcal = &v
		case name == "protein":
			v := amt
			n.ProteinG = &v
		case strings.Contains(name, "carbohydrate, by difference"):
			v := amt
			n.CarbsG = &v
		case name == "total lipid (fat)":
			v := amt
			n.FatG = &v
		case (strings.Contains(name, "fiber, total") || strings.Contains(name, "fiber, total dietary")) && n.FiberG == nil:
			v := amt
			n.FiberG = &v
		case (strings.Contains(name, "total sugars") || strings.Contains(name, "sugars, total")) && n.SugarsG == nil:
			v := amt
			n.SugarsG = &v
		case name == "sodium, na" && unit == "mg":
			v := amt
			n.SodiumMg = &v
		case strings.Contains(name, "fatty acids, total saturated"):
			v := amt
			n.SaturatedFatG = &v
		}
	}
	return n
}

func labelToNutrients(label map[string]struct {
	Value float64 `json:"value"`
}) nutrition.Nutrients {
	var n nutrition.Nutrients
	for k, v := range label {
		val := v.Value
		switch k {
		case "calories":
			n.Kcal = &val
		case "protein":
			n.ProteinG = &val
		case "carbohydrates":
			n.CarbsG = &val
		case "fat":
			n.FatG = &val
		case "fiber":
			n.FiberG = &val
		case "sugars":
			n.SugarsG = &val
		case "sodium":
			n.SodiumMg = &val
		case "saturatedFat":
			n.SaturatedFatG = &val
		}
	}
	return n
}

func scaleLabelToPer100g(label map[string]struct {
	Value float64 `json:"value"`
}, servingSize float64, servingUnit string) nutrition.Nutrients {
	g := servingGrams(servingSize, servingUnit)
	if g == nil || *g == 0 {
		return labelToNutrients(label)
	}
	factor := 100.0 / *g
	n := labelToNutrients(label)
	scale := func(p **float64) {
		if *p != nil {
			v := **p * factor
			*p = &v
		}
	}
	scale(&n.Kcal)
	scale(&n.ProteinG)
	scale(&n.CarbsG)
	scale(&n.FatG)
	scale(&n.FiberG)
	scale(&n.SugarsG)
	scale(&n.SodiumMg)
	scale(&n.SaturatedFatG)
	return n
}

// servingGrams converts a (size, unit) into grams. ml is treated as g (spec §2 edge case).
// "GRM" is the GDSN alias for grams used in some USDA Branded records.
func servingGrams(size float64, unit string) *float64 {
	switch strings.ToLower(unit) {
	case "g", "ml", "grm":
		v := size
		return &v
	case "kg":
		v := size * 1000
		return &v
	}
	return nil
}

func matchScore(name string, n nutrition.Nutrients) float64 {
	// Cheap proxy: macro completeness (4-macros = 1.0). String similarity is
	// added by the router across providers once it knows the query.
	count := 0
	for _, p := range []*float64{n.Kcal, n.ProteinG, n.CarbsG, n.FatG} {
		if p != nil {
			count++
		}
	}
	_ = name
	return float64(count) / 4.0
}
