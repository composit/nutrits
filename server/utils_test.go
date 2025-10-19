package main

import (
	"testing"
)

func TestStripMarkdownFences(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "text with json code fence",
			input:    "```json\nsome content\n```",
			expected: "some content",
		},
		{
			name:     "text with plain code fence",
			input:    "```\nsome content\n```",
			expected: "some content",
		},
		{
			name:     "text without fences",
			input:    "just plain text",
			expected: "just plain text",
		},
		{
			name:     "empty string",
			input:    "",
			expected: "",
		},
		{
			name:     "only fence markers",
			input:    "```json\n```",
			expected: "",
		},
		{
			name:     "multiline with fences",
			input:    "Here's the analysis:\n```json\ndata here\n```\nThat's it!",
			expected: "Here's the analysis:\ndata here\nThat's it!",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := stripMarkdownFences(tt.input)
			if result != tt.expected {
				t.Errorf("stripMarkdownFences() = %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestExtractNonJSON(t *testing.T) {
	tests := []struct {
		name     string
		fullText string
		jsonPart string
		expected string
	}{
		{
			name:     "text before JSON with code fences",
			fullText: "Here's the data:\n```json\n{\"key\":\"value\"}\n```",
			jsonPart: "{\"key\":\"value\"}",
			expected: "Here's the data:",
		},
		{
			name:     "text after JSON with code fences",
			fullText: "{\"key\":\"value\"}\n```\nThat's all!",
			jsonPart: "{\"key\":\"value\"}",
			expected: "That's all!",
		},
		{
			name:     "text before and after JSON",
			fullText: "Before\n```json\n{\"key\":\"value\"}\n```\nAfter",
			jsonPart: "{\"key\":\"value\"}",
			expected: "Before\n\nAfter",
		},
		{
			name:     "only code fences around JSON",
			fullText: "```json\n{\"key\":\"value\"}\n```",
			jsonPart: "{\"key\":\"value\"}",
			expected: "",
		},
		{
			name:     "no extra text",
			fullText: "{\"key\":\"value\"}",
			jsonPart: "{\"key\":\"value\"}",
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractNonJSON(tt.fullText, tt.jsonPart)
			if result != tt.expected {
				t.Errorf("extractNonJSON() = %q, want %q", result, tt.expected)
			}
		})
	}
}
