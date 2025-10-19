// utils.go contains utility functions for JSON handling, HTTP headers, and string manipulation.
package main

import (
	"encoding/json"
	"strings"
)

// jsonString converts any value to a JSON string.
func jsonString(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// stringPtr returns a pointer to a string.
func stringPtr(s string) *string {
	return &s
}

// boolPtr returns a pointer to a bool.
func boolPtr(b bool) *bool {
	return &b
}

// corsHeaders returns standard CORS headers for API responses.
func corsHeaders() map[string]string {
	return map[string]string{
		"Access-Control-Allow-Origin":  "*",
		"Access-Control-Allow-Methods": "GET, POST, PUT, DELETE, OPTIONS",
		"Access-Control-Allow-Headers": "Content-Type, Authorization, X-Correlation-ID",
	}
}

// extractJSON extracts the first valid JSON object from a string that may contain other text
func extractJSON(text string) string {
	// Find the first opening brace
	start := strings.Index(text, "{")
	if start == -1 {
		return ""
	}

	// Find the matching closing brace
	braceCount := 0
	for i := start; i < len(text); i++ {
		if text[i] == '{' {
			braceCount++
		} else if text[i] == '}' {
			braceCount--
			if braceCount == 0 {
				return text[start : i+1]
			}
		}
	}

	return ""
}

// extractNonJSON extracts the non-JSON text from Claude's response
func extractNonJSON(fullText, jsonPart string) string {
	if jsonPart == "" {
		return fullText
	}

	// Get text before JSON
	jsonStart := strings.Index(fullText, jsonPart)
	if jsonStart == -1 {
		return ""
	}

	beforeJSON := strings.TrimSpace(fullText[:jsonStart])
	afterJSON := strings.TrimSpace(fullText[jsonStart+len(jsonPart):])

	// Combine before and after, with a separator if both exist
	if beforeJSON != "" && afterJSON != "" {
		return beforeJSON + "\n\n" + afterJSON
	} else if beforeJSON != "" {
		return beforeJSON
	} else if afterJSON != "" {
		return afterJSON
	}

	return ""
}
