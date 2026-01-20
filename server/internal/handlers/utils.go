// Package handlers provides HTTP request handlers for API endpoints.
package handlers

import (
	"strings"
)

// Constants
const (
	// MealHistoryLimit is the maximum number of meals to return in history.
	// Set high enough to cover a week of heavy usage (10+ meals/day)
	MealHistoryLimit = 100
)

// extractJSON extracts the first valid JSON object from a string that may contain other text
func extractJSON(text string) string {
	start := strings.Index(text, "{")
	if start == -1 {
		return ""
	}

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

// extractNonJSON extracts the non-JSON text from the agent's response, filtering out markdown code fences
func extractNonJSON(fullText, jsonPart string) string {
	if jsonPart == "" {
		return fullText
	}

	jsonStart := strings.Index(fullText, jsonPart)
	if jsonStart == -1 {
		return ""
	}

	beforeJSON := strings.TrimSpace(fullText[:jsonStart])
	afterJSON := strings.TrimSpace(fullText[jsonStart+len(jsonPart):])

	beforeJSON = stripMarkdownFences(beforeJSON)
	afterJSON = stripMarkdownFences(afterJSON)

	if beforeJSON != "" && afterJSON != "" {
		return beforeJSON + "\n\n" + afterJSON
	} else if beforeJSON != "" {
		return beforeJSON
	} else if afterJSON != "" {
		return afterJSON
	}

	return ""
}

// stripMarkdownFences removes markdown code fence markers from text
func stripMarkdownFences(text string) string {
	text = strings.TrimSpace(text)

	lines := strings.Split(text, "\n")
	var cleaned []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "```" || strings.HasPrefix(trimmed, "```json") ||
			strings.HasPrefix(trimmed, "```markdown") || strings.HasPrefix(trimmed, "```text") {
			continue
		}
		cleaned = append(cleaned, line)
	}

	result := strings.Join(cleaned, "\n")
	return strings.TrimSpace(result)
}
