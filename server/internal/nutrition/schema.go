// Package nutrition defines the normalized data types and routing logic
// for multi-provider nutrition lookups.
package nutrition

// Source identifies which upstream provider produced a result.
type Source string

const (
	SourceUSDA      Source = "usda"
	SourceOFF       Source = "off"
	SourceFatSecret Source = "fatsecret"
)

// FoodType classifies the kind of food a result represents.
type FoodType string

const (
	FoodTypeGeneric    FoodType = "generic"
	FoodTypeBranded    FoodType = "branded"
	FoodTypeRestaurant FoodType = "restaurant"
	FoodTypeUnknown    FoodType = "unknown"
)

// Confidence is the router's quality grade for a single result.
type Confidence string

const (
	ConfidenceHigh   Confidence = "high"
	ConfidenceMedium Confidence = "medium"
	ConfidenceLow    Confidence = "low"
)

// Hint steers the router for searchByName when the agent has context.
type Hint string

const (
	HintNone       Hint = ""
	HintGeneric    Hint = "generic"
	HintBranded    Hint = "branded"
	HintRestaurant Hint = "restaurant"
)

// Nutrients holds the seven confidence-affecting fields plus optional saturated fat,
// all in per-100g units when used inside NormalizedFood.Nutrition or in serving units
// when used inside Serving.Nutrition.
type Nutrients struct {
	Kcal          *float64 `json:"kcal"`
	ProteinG      *float64 `json:"protein_g"`
	CarbsG        *float64 `json:"carbs_g"`
	FatG          *float64 `json:"fat_g"`
	FiberG        *float64 `json:"fiber_g"`
	SugarsG       *float64 `json:"sugars_g"`
	SodiumMg      *float64 `json:"sodium_mg"`
	SaturatedFatG *float64 `json:"saturated_fat_g"`
}

// Serving represents an "as packaged" or natural-unit serving.
type Serving struct {
	Description string    `json:"description"`
	Grams       *float64  `json:"grams"`
	Nutrition   Nutrients `json:"nutrition"`
}

// NormalizedFood is the unified shape every provider's response is mapped into.
type NormalizedFood struct {
	Source     Source     `json:"source"`
	SourceID   string     `json:"source_id"`
	Name       string     `json:"name"`
	Brand      string     `json:"brand,omitempty"`
	FoodType   FoodType   `json:"food_type"`
	Barcode    string     `json:"barcode,omitempty"`
	Nutrition  Nutrients  `json:"nutrition_per_100g"`
	Serving    *Serving   `json:"serving"`
	Confidence Confidence `json:"confidence"`
	MatchScore float64    `json:"match_score"`
}

// BarcodeResponse is the lookupByBarcode tool envelope.
type BarcodeResponse struct {
	Food           *NormalizedFood `json:"food"`
	ProvidersTried []Source        `json:"providers_tried"`
	Degraded       bool            `json:"degraded"`
}

// SearchResponse is the searchByName tool envelope.
type SearchResponse struct {
	Foods       []NormalizedFood `json:"foods"`
	ProviderMix map[Source]int   `json:"provider_mix"`
	Degraded    bool             `json:"degraded"`
}

// ScoreConfidence grades a Nutrients struct using the spec rules:
//
//	high:   all 4 macros populated AND ≥2 of {fiber, sugars, sodium}
//	medium: ≥2 of the 4 macros populated
//	low:    fewer
func ScoreConfidence(n Nutrients) Confidence {
	macros := 0
	for _, v := range []*float64{n.Kcal, n.ProteinG, n.CarbsG, n.FatG} {
		if v != nil {
			macros++
		}
	}
	micros := 0
	for _, v := range []*float64{n.FiberG, n.SugarsG, n.SodiumMg} {
		if v != nil {
			micros++
		}
	}
	switch {
	case macros == 4 && micros >= 2:
		return ConfidenceHigh
	case macros >= 2:
		return ConfidenceMedium
	default:
		return ConfidenceLow
	}
}
