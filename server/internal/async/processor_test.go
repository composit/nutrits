package async

import (
	"strings"
	"testing"
)

// When the agent can't produce structured nutrition data (e.g. a barcode no
// provider recognises) it replies in prose. That prose is the helpful,
// user-facing message and should become the meal's failure reason rather than a
// generic developer string.
func TestAnalysisUnavailableMessage_PrefersAgentText(t *testing.T) {
	agentText := "I couldn't find product information for barcode 7064030012. " +
		"Try entering the food name and serving size manually."
	got := analysisUnavailableMessage(agentText)
	if got != agentText {
		t.Errorf("got %q, want the agent's own message %q", got, agentText)
	}
}

// The agent wraps its user-facing reply in <answer>…</answer> (and precedes it
// with internal reasoning). We must surface only the answer text — not the raw
// tags or the reasoning preamble.
func TestAnalysisUnavailableMessage_ExtractsAnswerBlock(t *testing.T) {
	in := "Without being able to identify the product, I cannot analyse it.\n\n" +
		"<answer>\nI couldn't find barcode 7064030012. Please enter the food name and serving size manually.\n</answer>"
	want := "I couldn't find barcode 7064030012. Please enter the food name and serving size manually."
	if got := analysisUnavailableMessage(in); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// With no prose to fall back on, the message must still be user-facing (no
// "structured data" developer jargon) so the UI can show something actionable.
func TestAnalysisUnavailableMessage_FallbackIsUserFacing(t *testing.T) {
	got := analysisUnavailableMessage("   ")
	if got == "" {
		t.Fatal("fallback message must not be empty")
	}
	for _, jargon := range []string{"JSON", "structured data"} {
		if strings.Contains(got, jargon) {
			t.Errorf("fallback message %q leaks developer jargon %q", got, jargon)
		}
	}
}
