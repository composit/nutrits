//go:build integrationTest

package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/db"
)

func day(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return d
}

func dayStrings(days []time.Time) []string {
	out := make([]string, len(days))
	for i, d := range days {
		out[i] = d.Format("2006-01-02")
	}
	return out
}

func assertDays(t *testing.T, got []time.Time, want ...string) {
	t.Helper()
	g := dayStrings(got)
	if len(g) != len(want) {
		t.Fatalf("want %v, got %v", want, g)
	}
	for i := range want {
		if g[i] != want[i] {
			t.Fatalf("want %v, got %v", want, g)
		}
	}
}

func TestDaysStore_SetUnsetIdempotent(t *testing.T) {
	ctx := context.Background()
	sqlDB := newTestDB(t)
	store := db.NewDaysStore(sqlDB)
	userID := createTestUser(t, sqlDB)

	for range 2 {
		if err := store.SetIncomplete(ctx, userID, day(t, "2026-10-20"), true); err != nil {
			t.Fatalf("SetIncomplete(true): %v", err)
		}
	}
	got, err := store.ListIncomplete(ctx, userID, time.Time{}, time.Time{})
	if err != nil {
		t.Fatalf("ListIncomplete: %v", err)
	}
	assertDays(t, got, "2026-10-20")

	for range 2 {
		if err := store.SetIncomplete(ctx, userID, day(t, "2026-10-20"), false); err != nil {
			t.Fatalf("SetIncomplete(false): %v", err)
		}
	}
	got, err = store.ListIncomplete(ctx, userID, time.Time{}, time.Time{})
	if err != nil {
		t.Fatalf("ListIncomplete: %v", err)
	}
	assertDays(t, got)
}

func TestDaysStore_RangeFilter(t *testing.T) {
	ctx := context.Background()
	sqlDB := newTestDB(t)
	store := db.NewDaysStore(sqlDB)
	userID := createTestUser(t, sqlDB)

	for _, d := range []string{"2026-10-22", "2026-10-18", "2026-10-20", "2026-10-25"} {
		if err := store.SetIncomplete(ctx, userID, day(t, d), true); err != nil {
			t.Fatalf("SetIncomplete(%s): %v", d, err)
		}
	}

	cases := []struct {
		name     string
		from, to time.Time
		want     []string
	}{
		{"unbounded", time.Time{}, time.Time{}, []string{"2026-10-18", "2026-10-20", "2026-10-22", "2026-10-25"}},
		{"inclusive both ends", day(t, "2026-10-20"), day(t, "2026-10-22"), []string{"2026-10-20", "2026-10-22"}},
		{"no lower bound", time.Time{}, day(t, "2026-10-20"), []string{"2026-10-18", "2026-10-20"}},
		{"no upper bound", day(t, "2026-10-21"), time.Time{}, []string{"2026-10-22", "2026-10-25"}},
		{"empty range", day(t, "2026-10-23"), day(t, "2026-10-24"), nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := store.ListIncomplete(ctx, userID, tc.from, tc.to)
			if err != nil {
				t.Fatalf("ListIncomplete: %v", err)
			}
			assertDays(t, got, tc.want...)
		})
	}
}

func TestDaysStore_UserIsolation(t *testing.T) {
	ctx := context.Background()
	sqlDB := newTestDB(t)
	store := db.NewDaysStore(sqlDB)
	alice := createTestUser(t, sqlDB)
	bob := createTestUser(t, sqlDB)

	if err := store.SetIncomplete(ctx, alice, day(t, "2026-10-20"), true); err != nil {
		t.Fatalf("SetIncomplete: %v", err)
	}
	got, err := store.ListIncomplete(ctx, bob, time.Time{}, time.Time{})
	if err != nil {
		t.Fatalf("ListIncomplete: %v", err)
	}
	assertDays(t, got)

	// Unsetting for bob must not touch alice's row.
	if err := store.SetIncomplete(ctx, bob, day(t, "2026-10-20"), false); err != nil {
		t.Fatalf("SetIncomplete: %v", err)
	}
	got, err = store.ListIncomplete(ctx, alice, time.Time{}, time.Time{})
	if err != nil {
		t.Fatalf("ListIncomplete: %v", err)
	}
	assertDays(t, got, "2026-10-20")
}

func TestDaysStore_UserDeleteCascades(t *testing.T) {
	ctx := context.Background()
	sqlDB := newTestDB(t)
	store := db.NewDaysStore(sqlDB)
	userID := createTestUser(t, sqlDB)

	if err := store.SetIncomplete(ctx, userID, day(t, "2026-10-20"), true); err != nil {
		t.Fatalf("SetIncomplete: %v", err)
	}
	if _, err := sqlDB.ExecContext(ctx, `DELETE FROM users WHERE id = $1`, userID); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	var n int
	if err := sqlDB.QueryRowContext(ctx,
		`SELECT count(*) FROM incomplete_days WHERE user_id = $1`, userID).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 0 {
		t.Fatalf("want 0 rows after user delete, got %d", n)
	}
}
