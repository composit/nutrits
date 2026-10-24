package handlers

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mr_mattr/nutrits/server/models"
)

// TestIncompleteDaysContext_Empty verifies no prompt block is emitted without incomplete days.
func TestIncompleteDaysContext_Empty(t *testing.T) {
	if got := incompleteDaysContext(context.Background(), nil); got != "" {
		t.Fatalf("want empty string, got %q", got)
	}
}

// TestIncompleteDaysContext_ListsDays verifies the block lists each date with its weekday and the instruction.
func TestIncompleteDaysContext_ListsDays(t *testing.T) {
	days := []time.Time{
		time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 10, 22, 0, 0, 0, 0, time.UTC),
	}
	got := incompleteDaysContext(context.Background(), days)
	for _, want := range []string{
		"INCOMPLETE DAYS",
		"NOT full-day intake",
		"- 2026-10-20 (Tue)",
		"- 2026-10-22 (Thu)",
		"exclude these days or clearly caveat them",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

// TestIncompleteDaysWindow verifies the window spans the oldest meal's local date to today's local date.
func TestIncompleteDaysWindow(t *testing.T) {
	ctx := context.Background()
	chicago, err := time.LoadLocation("America/Chicago")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	meals := []models.MealAnalysis{
		{EatenAt: time.Date(2026, 10, 22, 18, 0, 0, 0, time.UTC)},
		// 02:00 UTC on the 20th is the evening of the 19th in Chicago.
		{EatenAt: time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)},
		{EatenAt: time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)},
	}
	// 03:00 UTC on the 24th is still the 23rd in Chicago.
	now := time.Date(2026, 10, 24, 3, 0, 0, 0, time.UTC)

	cases := []struct {
		name     string
		loc      *time.Location
		from, to string
	}{
		{"chicago", chicago, "2026-10-19", "2026-10-23"},
		{"utc", time.UTC, "2026-10-20", "2026-10-24"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			from, to, ok := incompleteDaysWindow(ctx, meals, tc.loc, now)
			if !ok {
				t.Fatal("want ok")
			}
			if got := from.Format(dayLayout); got != tc.from {
				t.Errorf("from: want %s, got %s", tc.from, got)
			}
			if got := to.Format(dayLayout); got != tc.to {
				t.Errorf("to: want %s, got %s", tc.to, got)
			}
		})
	}

	if _, _, ok := incompleteDaysWindow(ctx, nil, time.UTC, now); ok {
		t.Fatal("want !ok with no meals")
	}
}
