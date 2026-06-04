// Package ai_test — tests for VisionAgent.
package ai_test

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/mr_mattr/nutrits/server/internal/ai"
)

func TestVisionAgent_DescribeMeal_UsesMock(t *testing.T) {
	v := ai.NewVisionAgent(nil)
	v.MockTransport = func(prompt string) (string, error) {
		if !strings.Contains(prompt, "ground truth") {
			t.Errorf("expected user_text to be passed through to mock; got %q", prompt)
		}
		return "Grilled chicken (~6 oz), broccoli (~1 cup)", nil
	}
	got, err := v.DescribeMeal(context.Background(), slog.Default(), []byte("fake-jpeg-bytes"), "image/jpeg", "with brown rice on the side")
	if err != nil {
		t.Fatalf("DescribeMeal: %v", err)
	}
	if got != "Grilled chicken (~6 oz), broccoli (~1 cup)" {
		t.Errorf("unexpected description: %q", got)
	}
}
