// Package handlers provides HTTP request handlers for API endpoints.
package handlers

// Constants
const (
	// MealHistoryLimit is the maximum number of meals to return in history.
	// Set high enough to cover a week of heavy usage (10+ meals/day)
	MealHistoryLimit = 100
)

// JSON extraction utilities are in the util package:
// - util.ExtractJSON() - extracts JSON from mixed text
// - util.ExtractNonJSON() - extracts non-JSON portions
// - util.StripMarkdownFences() - removes markdown fences
