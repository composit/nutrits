// Package nutrients is the single source of truth for the nutrients the app
// tracks and the daily goal targets a user may set against them.
package nutrients

import "fmt"

// Nutrient describes one trackable nutrient. Key matches the JSON field name on
// models.NutritionalData so the same key drives meal-summing and goal targets.
type Nutrient struct {
	Key   string
	Label string
	Unit  string
	Max   int
}

// Registry lists every nutrient the app tracks, in canonical display order.
var Registry = []Nutrient{
	{Key: "calories", Label: "Calories", Unit: "cal", Max: 20000},
	{Key: "protein_g", Label: "Protein", Unit: "g", Max: 2000},
	{Key: "carbohydrates_g", Label: "Carbs", Unit: "g", Max: 2000},
	{Key: "fat_g", Label: "Fat", Unit: "g", Max: 2000},
	{Key: "fiber_g", Label: "Fiber", Unit: "g", Max: 500},
	{Key: "sugar_g", Label: "Sugar", Unit: "g", Max: 1000},
	{Key: "saturated_fat_g", Label: "Saturated Fat", Unit: "g", Max: 1000},
	{Key: "sodium_mg", Label: "Sodium", Unit: "mg", Max: 100000},
	{Key: "cholesterol_mg", Label: "Cholesterol", Unit: "mg", Max: 100000},
	{Key: "vitamin_a_mcg", Label: "Vitamin A", Unit: "mcg", Max: 1000000},
	{Key: "vitamin_c_mg", Label: "Vitamin C", Unit: "mg", Max: 100000},
	{Key: "vitamin_d_mcg", Label: "Vitamin D", Unit: "mcg", Max: 1000000},
	{Key: "calcium_mg", Label: "Calcium", Unit: "mg", Max: 100000},
	{Key: "iron_mg", Label: "Iron", Unit: "mg", Max: 100000},
	{Key: "potassium_mg", Label: "Potassium", Unit: "mg", Max: 100000},
}

// ByKey indexes Registry by nutrient key for O(1) lookup.
var ByKey = func() map[string]Nutrient {
	m := make(map[string]Nutrient, len(Registry))
	for _, n := range Registry {
		m[n.Key] = n
	}
	return m
}()

// ValidateTargets rejects unknown nutrient keys and values outside [0, Max].
func ValidateTargets(targets map[string]int) error {
	for k, v := range targets {
		n, ok := ByKey[k]
		if !ok {
			return fmt.Errorf("unknown nutrient %q", k)
		}
		if v < 0 || v > n.Max {
			return fmt.Errorf("target for %q out of range", k)
		}
	}
	return nil
}
