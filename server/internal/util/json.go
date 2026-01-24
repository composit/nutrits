// Package util provides shared utility functions.
package util

import (
	"strings"
)

// ExtractJSON extracts the first valid JSON object from a string that may contain other text.
// Uses brace counting to find matching { } pairs.
func ExtractJSON(text string) string {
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

// ExtractNonJSON extracts the non-JSON text from a response, filtering out markdown code fences.
// Returns text before and/or after the JSON portion.
func ExtractNonJSON(fullText, jsonPart string) string {
	if jsonPart == "" {
		return fullText
	}

	jsonStart := strings.Index(fullText, jsonPart)
	if jsonStart == -1 {
		return ""
	}

	beforeJSON := strings.TrimSpace(fullText[:jsonStart])
	afterJSON := strings.TrimSpace(fullText[jsonStart+len(jsonPart):])

	beforeJSON = StripMarkdownFences(beforeJSON)
	afterJSON = StripMarkdownFences(afterJSON)

	if beforeJSON != "" && afterJSON != "" {
		return beforeJSON + "\n\n" + afterJSON
	} else if beforeJSON != "" {
		return beforeJSON
	} else if afterJSON != "" {
		return afterJSON
	}

	return ""
}

// StripMarkdownFences removes markdown code fence markers from text.
func StripMarkdownFences(text string) string {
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
