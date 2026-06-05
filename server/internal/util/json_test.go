package util

import (
	"testing"
)

func TestExtractJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "simple json object",
			input:    `{"key": "value"}`,
			expected: `{"key": "value"}`,
		},
		{
			name:     "json with text before",
			input:    `Some text before {"key": "value"}`,
			expected: `{"key": "value"}`,
		},
		{
			name:     "json with text after",
			input:    `{"key": "value"} and some text after`,
			expected: `{"key": "value"}`,
		},
		{
			name:     "json with text before and after",
			input:    `Here is the JSON: {"key": "value"} that's all`,
			expected: `{"key": "value"}`,
		},
		{
			name:     "nested json object",
			input:    `{"outer": {"inner": "value"}}`,
			expected: `{"outer": {"inner": "value"}}`,
		},
		{
			name:     "deeply nested json",
			input:    `Result: {"a": {"b": {"c": {"d": 1}}}}`,
			expected: `{"a": {"b": {"c": {"d": 1}}}}`,
		},
		{
			name:     "json with array",
			input:    `{"items": [1, 2, 3]}`,
			expected: `{"items": [1, 2, 3]}`,
		},
		{
			name:     "no json present",
			input:    `This is just plain text`,
			expected: ``,
		},
		{
			name:     "empty string",
			input:    ``,
			expected: ``,
		},
		{
			name:     "unclosed brace",
			input:    `{"key": "value"`,
			expected: ``,
		},
		{
			name:     "json in markdown code block",
			input:    "```json\n{\"key\": \"value\"}\n```",
			expected: `{"key": "value"}`,
		},
		{
			name: "complex ai response",
			input: `Here's the nutritional analysis:

{"analysis": "This is a healthy meal", "nutrition": {"calories": 350}}

I hope this helps!`,
			expected: `{"analysis": "This is a healthy meal", "nutrition": {"calories": 350}}`,
		},
		{
			name:     "braces in strings",
			input:    `{"message": "Hello {world}"}`,
			expected: `{"message": "Hello {world}"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result := ExtractJSON(tt.input)
			if result != tt.expected {
				t.Errorf("ExtractJSON(%q) = %q, expected %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestExtractNonJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		fullText string
		jsonPart string
		expected string
	}{
		{
			name:     "text before json only",
			fullText: `Here is the result: {"key": "value"}`,
			jsonPart: `{"key": "value"}`,
			expected: `Here is the result:`,
		},
		{
			name:     "text after json only",
			fullText: `{"key": "value"} That's all!`,
			jsonPart: `{"key": "value"}`,
			expected: `That's all!`,
		},
		{
			name:     "text before and after",
			fullText: `Intro text {"key": "value"} outro text`,
			jsonPart: `{"key": "value"}`,
			expected: "Intro text\n\noutro text",
		},
		{
			name:     "no json part",
			fullText: `Just plain text`,
			jsonPart: ``,
			expected: `Just plain text`,
		},
		{
			name:     "json part not found",
			fullText: `Some text`,
			jsonPart: `{"key": "value"}`,
			expected: ``,
		},
		{
			name:     "only json",
			fullText: `{"key": "value"}`,
			jsonPart: `{"key": "value"}`,
			expected: ``,
		},
		{
			name:     "markdown code fences stripped",
			fullText: "```json\n{\"key\": \"value\"}\n```",
			jsonPart: `{"key": "value"}`,
			expected: ``,
		},
		{
			name:     "text with markdown fences before",
			fullText: "```markdown\nSome text\n```\n{\"key\": \"value\"}",
			jsonPart: `{"key": "value"}`,
			expected: "Some text",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result := ExtractNonJSON(tt.fullText, tt.jsonPart)
			if result != tt.expected {
				t.Errorf("ExtractNonJSON(%q, %q) = %q, expected %q", tt.fullText, tt.jsonPart, result, tt.expected)
			}
		})
	}
}

func TestStripMarkdownFences(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "no fences",
			input:    "Just plain text",
			expected: "Just plain text",
		},
		{
			name:     "json fence",
			input:    "```json\nsome content\n```",
			expected: "some content",
		},
		{
			name:     "markdown fence",
			input:    "```markdown\nsome content\n```",
			expected: "some content",
		},
		{
			name:     "text fence",
			input:    "```text\nsome content\n```",
			expected: "some content",
		},
		{
			name:     "plain fence",
			input:    "```\nsome content\n```",
			expected: "some content",
		},
		{
			name:     "empty string",
			input:    "",
			expected: "",
		},
		{
			name:     "whitespace only",
			input:    "   \n   ",
			expected: "",
		},
		{
			name:     "fence at start only",
			input:    "```json\nsome content",
			expected: "some content",
		},
		{
			name:     "multiple lines preserved",
			input:    "```json\nline 1\nline 2\nline 3\n```",
			expected: "line 1\nline 2\nline 3",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result := StripMarkdownFences(tt.input)
			if result != tt.expected {
				t.Errorf("StripMarkdownFences(%q) = %q, expected %q", tt.input, result, tt.expected)
			}
		})
	}
}

// Benchmark tests
func BenchmarkExtractJSON(b *testing.B) {
	input := `Here's the nutritional analysis:

{"analysis": "This is a healthy meal with good protein content", "nutrition": {"calories": 350, "protein_g": 25, "carbohydrates_g": 30}}

I hope this helps with your meal tracking!`

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ExtractJSON(input)
	}
}
