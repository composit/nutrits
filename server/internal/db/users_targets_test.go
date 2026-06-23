//go:build integrationTest

package db_test

import (
	"context"
	"testing"

	"github.com/mr_mattr/nutrits/server/internal/db"
	"github.com/mr_mattr/nutrits/server/models"
)

func intp(v int) *int { return &v }

func TestUsersStore_GoalTargetsRoundTrip(t *testing.T) {
	ctx := context.Background()
	sqlDB := newTestDB(t)
	userID := createTestUser(t, sqlDB)
	store := db.NewUsersStore(sqlDB)

	// Unset targets come back as all-nil.
	got, err := store.GetGoalTargets(ctx, userID)
	if err != nil {
		t.Fatalf("GetGoalTargets (unset): %v", err)
	}
	if got.Calories != nil || got.ProteinG != nil || got.CarbsG != nil || got.FatG != nil {
		t.Fatalf("expected all-nil targets, got %+v", got)
	}

	// Update and read back.
	want := &models.GoalTargets{Calories: intp(2000), ProteinG: intp(150), CarbsG: intp(220), FatG: intp(60)}
	if err := store.UpdateGoalTargets(ctx, userID, want); err != nil {
		t.Fatalf("UpdateGoalTargets: %v", err)
	}
	got, err = store.GetGoalTargets(ctx, userID)
	if err != nil {
		t.Fatalf("GetGoalTargets: %v", err)
	}
	if got.Calories == nil || *got.Calories != 2000 || got.ProteinG == nil || *got.ProteinG != 150 ||
		got.CarbsG == nil || *got.CarbsG != 220 || got.FatG == nil || *got.FatG != 60 {
		t.Fatalf("round-trip mismatch: got %+v", got)
	}
}
