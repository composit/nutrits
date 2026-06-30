//go:build integrationTest

package db_test

import (
	"context"
	"testing"

	"github.com/mr_mattr/nutrits/server/internal/db"
	"github.com/mr_mattr/nutrits/server/models"
)

func TestUsersStore_GoalTargetsRoundTrip(t *testing.T) {
	ctx := context.Background()
	sqlDB := newTestDB(t)
	userID := createTestUser(t, sqlDB)
	store := db.NewUsersStore(sqlDB)

	// Unset targets come back empty.
	got, err := store.GetGoalTargets(ctx, userID)
	if err != nil {
		t.Fatalf("GetGoalTargets (unset): %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected empty targets, got %+v", got)
	}

	// Update and read back.
	want := models.GoalTargets{"calories": 2000, "protein_g": 150, "carbohydrates_g": 220, "fat_g": 60, "sodium_mg": 2300}
	if err := store.UpdateGoalTargets(ctx, userID, want); err != nil {
		t.Fatalf("UpdateGoalTargets: %v", err)
	}
	got, err = store.GetGoalTargets(ctx, userID)
	if err != nil {
		t.Fatalf("GetGoalTargets: %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("round-trip size mismatch: got %+v want %+v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("round-trip mismatch for %q: got %d want %d", k, got[k], v)
		}
	}

	// Empty map clears all targets.
	if err := store.UpdateGoalTargets(ctx, userID, models.GoalTargets{}); err != nil {
		t.Fatalf("UpdateGoalTargets (clear): %v", err)
	}
	got, err = store.GetGoalTargets(ctx, userID)
	if err != nil {
		t.Fatalf("GetGoalTargets (after clear): %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected cleared targets, got %+v", got)
	}
}
