# Flexible Goal Targets Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let a user set a daily target for any of the 15 nutrients the app already tracks per meal, choosing which via an add/remove picker, with progress shown on the Today view.

**Architecture:** Goal targets become a `map[string]int` keyed by nutrient (keys match `NutritionalData` JSON field names), persisted in a single `target_nutrients` JSONB column on `users`. A shared nutrient registry (mirrored Go + JS) is the single source of truth for which keys exist, their labels, units, and max bounds. The four legacy `target_*` columns are back-filled into the JSONB map and dropped.

**Tech Stack:** Go (stdlib `net/http`, `database/sql`, Aurora Postgres JSONB), Vue 3 + Vite, Vitest.

---

## File Structure

Backend (`server/`):
- Create `internal/nutrients/registry.go` — nutrient registry + `ValidateTargets`.
- Create `internal/nutrients/registry_test.go` — registry/validation unit tests.
- Modify `models/models.go` — `GoalTargets` becomes `map[string]int`; request/response carry it.
- Modify `internal/handlers/goals.go` — `validateTargets` delegates to the registry.
- Modify `internal/handlers/goals_validate_test.go` — map-shaped cases.
- Modify `internal/db/users.go` — JSONB get/update of targets.
- Modify `internal/db/users_targets_test.go` — map round-trip.
- Modify `internal/async/processor.go` — build the goals prompt from the map via the registry.
- Create `migrations/0007_goal_targets_jsonb.sql` — add JSONB, back-fill, drop old columns.

Frontend (`ui/`):
- Create `src/utils/nutrients.js` — JS nutrient registry.
- Create `src/utils/nutrients.test.js` — registry shape test.
- Modify `src/utils/nutrition.js` — derive zero/fields from the registry.
- Modify `src/utils/nutrition.test.js` — all-fields expectations.
- Modify `src/views/GoalsView.vue` — add/remove picker.
- Modify `src/views/TodayView.vue` — ring for calories + bars for the rest.
- Modify `src/composables/useUserGoals.js` — docstring only (targets stay opaque).
- Modify `src/services/api.js` — docstring only.

---

## Task 1: Go nutrient registry

**Files:**
- Create: `server/internal/nutrients/registry.go`
- Test: `server/internal/nutrients/registry_test.go`

- [ ] **Step 1: Write the failing test**

Create `server/internal/nutrients/registry_test.go`:

```go
package nutrients

import "testing"

func TestRegistryHasAllTrackedNutrients(t *testing.T) {
	if len(Registry) != 15 {
		t.Fatalf("expected 15 nutrients, got %d", len(Registry))
	}
	for _, n := range Registry {
		if n.Key == "" || n.Label == "" || n.Unit == "" || n.Max <= 0 {
			t.Fatalf("incomplete nutrient entry: %+v", n)
		}
		if _, ok := ByKey[n.Key]; !ok {
			t.Fatalf("ByKey missing key %q", n.Key)
		}
	}
}

func TestValidateTargets(t *testing.T) {
	cases := []struct {
		name    string
		in      map[string]int
		wantErr bool
	}{
		{"nil allowed", nil, false},
		{"empty allowed", map[string]int{}, false},
		{"reasonable values", map[string]int{"calories": 2000, "protein_g": 150, "carbohydrates_g": 220, "fat_g": 60}, false},
		{"high-range micro allowed", map[string]int{"sodium_mg": 2300, "potassium_mg": 3500}, false},
		{"unknown key rejected", map[string]int{"unobtanium_mg": 5}, true},
		{"negative rejected", map[string]int{"calories": -1}, true},
		{"over cap rejected", map[string]int{"protein_g": 5000}, true},
		{"legacy carbs_g key rejected", map[string]int{"carbs_g": 200}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := ValidateTargets(c.in)
			if (err != nil) != c.wantErr {
				t.Fatalf("ValidateTargets(%+v) err=%v, wantErr=%v", c.in, err, c.wantErr)
			}
		})
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd server && go test ./internal/nutrients/`
Expected: FAIL — package/`Registry`/`ValidateTargets` undefined.

- [ ] **Step 3: Write minimal implementation**

Create `server/internal/nutrients/registry.go`:

```go
// Package nutrients is the single source of truth for the nutrients the app
// tracks and the daily goal targets a user may set against them.
package nutrients

import "fmt"

// Nutrient describes one trackable nutrient. Key matches the JSON field name on
// models.NutritionalData so the same key drives meal-summing and goal targets.
type Nutrient struct {
	Key   string
	Label string
	Unit  string
	Max   int
}

// Registry lists every nutrient the app tracks, in canonical display order.
var Registry = []Nutrient{
	{Key: "calories", Label: "Calories", Unit: "cal", Max: 20000},
	{Key: "protein_g", Label: "Protein", Unit: "g", Max: 2000},
	{Key: "carbohydrates_g", Label: "Carbs", Unit: "g", Max: 2000},
	{Key: "fat_g", Label: "Fat", Unit: "g", Max: 2000},
	{Key: "fiber_g", Label: "Fiber", Unit: "g", Max: 500},
	{Key: "sugar_g", Label: "Sugar", Unit: "g", Max: 1000},
	{Key: "saturated_fat_g", Label: "Saturated Fat", Unit: "g", Max: 1000},
	{Key: "sodium_mg", Label: "Sodium", Unit: "mg", Max: 100000},
	{Key: "cholesterol_mg", Label: "Cholesterol", Unit: "mg", Max: 100000},
	{Key: "vitamin_a_mcg", Label: "Vitamin A", Unit: "mcg", Max: 1000000},
	{Key: "vitamin_c_mg", Label: "Vitamin C", Unit: "mg", Max: 100000},
	{Key: "vitamin_d_mcg", Label: "Vitamin D", Unit: "mcg", Max: 1000000},
	{Key: "calcium_mg", Label: "Calcium", Unit: "mg", Max: 100000},
	{Key: "iron_mg", Label: "Iron", Unit: "mg", Max: 100000},
	{Key: "potassium_mg", Label: "Potassium", Unit: "mg", Max: 100000},
}

// ByKey indexes Registry by nutrient key for O(1) lookup.
var ByKey = func() map[string]Nutrient {
	m := make(map[string]Nutrient, len(Registry))
	for _, n := range Registry {
		m[n.Key] = n
	}
	return m
}()

// ValidateTargets rejects unknown nutrient keys and values outside [0, Max].
func ValidateTargets(targets map[string]int) error {
	for k, v := range targets {
		n, ok := ByKey[k]
		if !ok {
			return fmt.Errorf("unknown nutrient %q", k)
		}
		if v < 0 || v > n.Max {
			return fmt.Errorf("target for %q out of range", k)
		}
	}
	return nil
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd server && go test ./internal/nutrients/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/nutrients/registry.go server/internal/nutrients/registry_test.go
git commit -m "feat: add nutrient registry and goal-target validation"
```

---

## Task 2: Change GoalTargets model to a map

**Files:**
- Modify: `server/models/models.go:118-137`

This task only changes the type; dependent code (handler, db, processor) is fixed in Tasks 3–5. The build will be red until Task 5 — that is expected; do not "fix" callers here beyond what each later task specifies.

- [ ] **Step 1: Replace the GoalTargets struct and request/response types**

In `server/models/models.go`, replace the block:

```go
// GoalTargets holds optional numeric daily nutrition targets.
// Pointers are nil when a target is unset.
type GoalTargets struct {
	Calories *int `json:"calories"`
	ProteinG *int `json:"protein_g"`
	CarbsG   *int `json:"carbs_g"`
	FatG     *int `json:"fat_g"`
}

// GoalsRequest represents a request to update user goals.
type GoalsRequest struct {
	Goals   string       `json:"goals"`
	Targets *GoalTargets `json:"targets,omitempty"`
}

// GoalsResponse represents the response for goals endpoints.
type GoalsResponse struct {
	Goals   string       `json:"goals"`
	Targets *GoalTargets `json:"targets,omitempty"`
}
```

with:

```go
// GoalTargets maps a nutrient key (matching NutritionalData JSON field names,
// see internal/nutrients) to an integer daily target. Absent keys are untracked.
type GoalTargets map[string]int

// GoalsRequest represents a request to update user goals. A nil Targets means
// "leave targets unchanged"; an empty (non-nil) map clears all targets.
type GoalsRequest struct {
	Goals   string      `json:"goals"`
	Targets GoalTargets `json:"targets,omitempty"`
}

// GoalsResponse represents the response for goals endpoints.
type GoalsResponse struct {
	Goals   string      `json:"goals"`
	Targets GoalTargets `json:"targets,omitempty"`
}
```

- [ ] **Step 2: Verify the type compiles in isolation**

Run: `cd server && go build ./models/`
Expected: PASS (the `models` package itself has no dependents inside it).

- [ ] **Step 3: Commit**

```bash
git add server/models/models.go
git commit -m "refactor: model goal targets as a nutrient-keyed map"
```

---

## Task 3: Validate targets via the registry in the handler

**Files:**
- Modify: `server/internal/handlers/goals.go:14-48` and `:110-137`
- Modify: `server/internal/handlers/goals_validate_test.go`

- [ ] **Step 1: Update the test to the map model**

Replace the entire contents of `server/internal/handlers/goals_validate_test.go` with:

```go
package handlers

import (
	"testing"

	"github.com/mr_mattr/nutrits/server/models"
)

func TestValidateTargets(t *testing.T) {
	cases := []struct {
		name    string
		in      models.GoalTargets
		wantErr bool
	}{
		{"nil is allowed", nil, false},
		{"empty map allowed", models.GoalTargets{}, false},
		{"reasonable values", models.GoalTargets{"calories": 2000, "protein_g": 150, "carbohydrates_g": 220, "fat_g": 60}, false},
		{"micros allowed", models.GoalTargets{"sodium_mg": 2300, "vitamin_c_mg": 90}, false},
		{"unknown key rejected", models.GoalTargets{"made_up": 1}, true},
		{"negative rejected", models.GoalTargets{"calories": -1}, true},
		{"over cap rejected", models.GoalTargets{"protein_g": 5000}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := validateTargets(c.in)
			if (err != nil) != c.wantErr {
				t.Fatalf("validateTargets(%+v) err=%v, wantErr=%v", c.in, err, c.wantErr)
			}
		})
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd server && go test ./internal/handlers/ -run TestValidateTargets`
Expected: FAIL — `validateTargets` still takes `*models.GoalTargets`; type mismatch / build error.

- [ ] **Step 3: Update goals.go**

In `server/internal/handlers/goals.go`:

Remove the now-unused constants and the old helper. Delete:

```go
const (
	maxCalorieTarget = 20000
	maxMacroTarget   = 2000
)

// validateTargets rejects negative or implausibly large target values.
func validateTargets(t *models.GoalTargets) error {
	if t == nil {
		return nil
	}
	check := func(p *int, max int) error {
		if p == nil {
			return nil
		}
		if *p < 0 || *p > max {
			return fmt.Errorf("target out of range")
		}
		return nil
	}
	if err := check(t.Calories, maxCalorieTarget); err != nil {
		return err
	}
	if err := check(t.ProteinG, maxMacroTarget); err != nil {
		return err
	}
	if err := check(t.CarbsG, maxMacroTarget); err != nil {
		return err
	}
	if err := check(t.FatG, maxMacroTarget); err != nil {
		return err
	}
	return nil
}
```

and replace it with:

```go
// validateTargets rejects unknown nutrient keys and out-of-range values.
func validateTargets(t models.GoalTargets) error {
	return nutrients.ValidateTargets(t)
}
```

Update the import block so `fmt` is removed (now unused) and `nutrients` is added:

```go
import (
	"database/sql"
	"encoding/json"
	"net/http"

	"github.com/mr_mattr/nutrits/server/internal/db"
	"github.com/mr_mattr/nutrits/server/internal/middleware"
	"github.com/mr_mattr/nutrits/server/internal/nutrients"
	"github.com/mr_mattr/nutrits/server/models"
)
```

In `UpdateGoals`, the existing guard `if req.Targets != nil` already works for a map (nil vs non-nil), so leave the body of `UpdateGoals` unchanged except that `req.Targets` is now a `models.GoalTargets` value passed directly to `UpdateGoalTargets` (signature updated in Task 4).

- [ ] **Step 4: Run test to verify it passes (registry + handler)**

Run: `cd server && go test ./internal/handlers/ -run TestValidateTargets`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/handlers/goals.go server/internal/handlers/goals_validate_test.go
git commit -m "feat: validate goal targets against the nutrient registry"
```

---

## Task 4: Persist targets as JSONB

**Files:**
- Modify: `server/internal/db/users.go:104-168`
- Modify: `server/internal/db/users_targets_test.go`

- [ ] **Step 1: Update the integration test to the map model**

Replace the entire contents of `server/internal/db/users_targets_test.go` with:

```go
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
```

- [ ] **Step 2: Run test to verify it fails to build**

Run: `cd server && go vet -tags integrationTest ./internal/db/`
Expected: FAIL — `GetGoalTargets`/`UpdateGoalTargets` still use the old struct fields.

- [ ] **Step 3: Rewrite the target accessors to use JSONB**

In `server/internal/db/users.go`, replace `GetGoalTargets`, `UpdateGoalTargets`, and the two helper funcs (`nullInt64ToIntPtr`, `intPtrToNullInt64`) — i.e. lines 104–168 — with:

```go
// GetGoalTargets returns the user's nutrient-keyed daily targets. An empty (but
// non-nil) map means no targets are set.
func (s *UsersStore) GetGoalTargets(ctx context.Context, userID int) (models.GoalTargets, error) {
	var raw []byte
	err := s.db.QueryRowContext(ctx,
		`SELECT target_nutrients FROM users WHERE id = @id`,
		sql.Named("id", userID),
	).Scan(&raw)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, sql.ErrNoRows
		}
		return nil, fmt.Errorf("failed to get goal targets: %w", err)
	}
	targets := models.GoalTargets{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &targets); err != nil {
			return nil, fmt.Errorf("failed to decode goal targets: %w", err)
		}
	}
	return targets, nil
}

// UpdateGoalTargets writes the user's nutrient-keyed targets as JSONB. A nil or
// empty map clears all targets.
func (s *UsersStore) UpdateGoalTargets(ctx context.Context, userID int, t models.GoalTargets) error {
	if t == nil {
		t = models.GoalTargets{}
	}
	encoded, err := json.Marshal(t)
	if err != nil {
		return fmt.Errorf("failed to encode goal targets: %w", err)
	}
	result, err := s.db.ExecContext(ctx,
		`UPDATE users
		 SET target_nutrients = @targets, updated_at = CURRENT_TIMESTAMP
		 WHERE id = @id`,
		sql.Named("targets", encoded),
		sql.Named("id", userID),
	)
	if err != nil {
		return fmt.Errorf("failed to update goal targets: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check affected rows: %w", err)
	}
	if rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}
```

Add `"encoding/json"` to the import block in `users.go` (it currently imports `context`, `database/sql`, `fmt`, and the models package).

> Note: lib/pq does not natively support `sql.Named`. If `go test` reports `sql: named parameters not supported`, fall back to positional params (`$1`, `$2`) consistent with the rest of this file, keeping the same SQL and bytes argument. Verify by running Step 4.

- [ ] **Step 4: Run the build and unit tests**

Run: `cd server && go build ./... && go test ./...`
Expected: PASS (non-integration). The integration test compiles under its tag:
Run: `cd server && go vet -tags integrationTest ./internal/db/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/db/users.go server/internal/db/users_targets_test.go
git commit -m "feat: persist goal targets as a JSONB nutrient map"
```

---

## Task 5: Build the analysis prompt from the target map

**Files:**
- Modify: `server/internal/async/processor.go:78-98`

- [ ] **Step 1: Replace the targets-to-prompt block**

In `server/internal/async/processor.go`, replace lines 78–98 (the `targets, terr := ...` block through the closing brace of the `else if`) with:

```go
	targets, terr := p.usersStore.GetGoalTargets(ctx, event.UserID)
	if terr != nil {
		logger.Warn("Failed to fetch goal targets, continuing without them", "error", terr)
	} else if len(targets) > 0 {
		var parts []string
		for _, n := range nutrients.Registry {
			if v, ok := targets[n.Key]; ok && v > 0 {
				parts = append(parts, fmt.Sprintf("%d %s %s", v, n.Unit, n.Label))
			}
		}
		if len(parts) > 0 {
			goalsContext += fmt.Sprintf("\nDaily targets: %s.\n", strings.Join(parts, ", "))
		}
	}
```

Add the import `"github.com/mr_mattr/nutrits/server/internal/nutrients"` to the import block in `processor.go`.

- [ ] **Step 2: Build and test the whole module**

Run: `cd server && go build ./... && go test ./...`
Expected: PASS — the Go side now fully compiles with the map model.

- [ ] **Step 3: Commit**

```bash
git add server/internal/async/processor.go
git commit -m "feat: derive analysis goal-target prompt from the nutrient map"
```

---

## Task 6: Migration — JSONB column, back-fill, drop old columns

**Files:**
- Create: `server/migrations/0007_goal_targets_jsonb.sql`

- [ ] **Step 1: Write the migration**

Create `server/migrations/0007_goal_targets_jsonb.sql`:

```sql
-- Migration: 0007_goal_targets_jsonb
-- Description: Replace the four fixed target_* columns with a single JSONB map
-- of nutrient_key -> integer daily target. Back-fills existing targets,
-- renaming carbs -> carbohydrates_g to match NutritionalData field names.

ALTER TABLE users ADD COLUMN IF NOT EXISTS target_nutrients JSONB NOT NULL DEFAULT '{}'::jsonb;

UPDATE users SET target_nutrients =
	  '{}'::jsonb
	|| CASE WHEN target_calories  IS NOT NULL THEN jsonb_build_object('calories', target_calories)        ELSE '{}'::jsonb END
	|| CASE WHEN target_protein_g IS NOT NULL THEN jsonb_build_object('protein_g', target_protein_g)      ELSE '{}'::jsonb END
	|| CASE WHEN target_carbs_g   IS NOT NULL THEN jsonb_build_object('carbohydrates_g', target_carbs_g)  ELSE '{}'::jsonb END
	|| CASE WHEN target_fat_g     IS NOT NULL THEN jsonb_build_object('fat_g', target_fat_g)              ELSE '{}'::jsonb END
WHERE target_calories  IS NOT NULL
   OR target_protein_g IS NOT NULL
   OR target_carbs_g   IS NOT NULL
   OR target_fat_g     IS NOT NULL;

ALTER TABLE users DROP COLUMN IF EXISTS target_calories;
ALTER TABLE users DROP COLUMN IF EXISTS target_protein_g;
ALTER TABLE users DROP COLUMN IF EXISTS target_carbs_g;
ALTER TABLE users DROP COLUMN IF EXISTS target_fat_g;
```

- [ ] **Step 2: Verify it applies (dry-run, then local DB if available)**

Run: `cd server && go run ./cmd/migrate -dry-run`
Expected: lists `0007_goal_targets_jsonb` as pending (no error parsing it).

If a local Postgres is configured (see infra `nutrits/dev`), apply and spot-check:
Run: `cd server && go run ./cmd/migrate`
Expected: applies cleanly; `\d users` shows `target_nutrients jsonb` and no `target_*` columns.

- [ ] **Step 3: Commit**

```bash
git add server/migrations/0007_goal_targets_jsonb.sql
git commit -m "feat: migrate goal targets to a JSONB nutrient map"
```

---

## Task 7: JS nutrient registry

**Files:**
- Create: `ui/src/utils/nutrients.js`
- Test: `ui/src/utils/nutrients.test.js`

- [ ] **Step 1: Write the failing test**

Create `ui/src/utils/nutrients.test.js`:

```js
import { describe, it, expect } from 'vitest'
import { NUTRIENTS, NUTRIENT_BY_KEY } from './nutrients.js'

describe('nutrient registry', () => {
  it('lists all 15 tracked nutrients with complete metadata', () => {
    expect(NUTRIENTS).toHaveLength(15)
    for (const n of NUTRIENTS) {
      expect(n.key).toBeTruthy()
      expect(n.label).toBeTruthy()
      expect(n.unit).toBeTruthy()
      expect(n.max).toBeGreaterThan(0)
      expect(NUTRIENT_BY_KEY[n.key]).toBe(n)
    }
  })

  it('includes calories first and uses NutritionalData field keys', () => {
    expect(NUTRIENTS[0].key).toBe('calories')
    expect(NUTRIENT_BY_KEY.carbohydrates_g).toBeTruthy()
    expect(NUTRIENT_BY_KEY.carbs_g).toBeUndefined()
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd ui && npx vitest run src/utils/nutrients.test.js`
Expected: FAIL — module not found.

- [ ] **Step 3: Write the registry**

Create `ui/src/utils/nutrients.js`:

```js
// Single source of truth (frontend mirror of server/internal/nutrients) for the
// nutrients the app tracks. `key` matches the NutritionalData JSON field names.

export const NUTRIENTS = [
  { key: 'calories', label: 'Calories', unit: 'cal', max: 20000 },
  { key: 'protein_g', label: 'Protein', unit: 'g', max: 2000 },
  { key: 'carbohydrates_g', label: 'Carbs', unit: 'g', max: 2000 },
  { key: 'fat_g', label: 'Fat', unit: 'g', max: 2000 },
  { key: 'fiber_g', label: 'Fiber', unit: 'g', max: 500 },
  { key: 'sugar_g', label: 'Sugar', unit: 'g', max: 1000 },
  { key: 'saturated_fat_g', label: 'Saturated Fat', unit: 'g', max: 1000 },
  { key: 'sodium_mg', label: 'Sodium', unit: 'mg', max: 100000 },
  { key: 'cholesterol_mg', label: 'Cholesterol', unit: 'mg', max: 100000 },
  { key: 'vitamin_a_mcg', label: 'Vitamin A', unit: 'mcg', max: 1000000 },
  { key: 'vitamin_c_mg', label: 'Vitamin C', unit: 'mg', max: 100000 },
  { key: 'vitamin_d_mcg', label: 'Vitamin D', unit: 'mcg', max: 1000000 },
  { key: 'calcium_mg', label: 'Calcium', unit: 'mg', max: 100000 },
  { key: 'iron_mg', label: 'Iron', unit: 'mg', max: 100000 },
  { key: 'potassium_mg', label: 'Potassium', unit: 'mg', max: 100000 },
]

export const NUTRIENT_BY_KEY = Object.fromEntries(NUTRIENTS.map((n) => [n.key, n]))
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd ui && npx vitest run src/utils/nutrients.test.js`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add ui/src/utils/nutrients.js ui/src/utils/nutrients.test.js
git commit -m "feat: add frontend nutrient registry"
```

---

## Task 8: Sum every nutrient, not just six

**Files:**
- Modify: `ui/src/utils/nutrition.js:3-7`
- Modify: `ui/src/utils/nutrition.test.js`

- [ ] **Step 1: Update the test expectations**

In `ui/src/utils/nutrition.test.js`, update the two `sumNutrition` assertions to expect all registry fields. Replace the first `sumNutrition` `it(...)` block and the empty-list block with:

```js
import { NUTRIENTS } from './nutrients.js'

const zero = () => Object.fromEntries(NUTRIENTS.map((n) => [n.key, 0]))

describe('sumNutrition', () => {
  it('sums all registry fields and ignores meals without nutrition', () => {
    const meals = [
      meal('x', 'completed', { calories: 300, protein_g: 20, carbohydrates_g: 30, fat_g: 10, fiber_g: 5, sodium_mg: 200 }),
      meal('y', 'completed', { calories: 200, protein_g: 10, carbohydrates_g: 25, fat_g: 8, fiber_g: 3, sodium_mg: 150 }),
      meal('z', 'pending', null),
    ]
    expect(sumNutrition(meals)).toEqual({
      ...zero(),
      calories: 500, protein_g: 30, carbohydrates_g: 55, fat_g: 18, fiber_g: 8, sodium_mg: 350,
    })
  })

  it('returns a zeroed total for an empty list', () => {
    expect(sumNutrition([])).toEqual(NUTRITION_ZERO)
  })
```

Keep the existing top-of-file imports; just add the `import { NUTRIENTS } from './nutrients.js'` line near the other imports if not already present (it is added above for clarity — ensure it appears only once at the top of the file).

- [ ] **Step 2: Run test to verify it fails**

Run: `cd ui && npx vitest run src/utils/nutrition.test.js`
Expected: FAIL — `sumNutrition` returns only the 6 legacy fields, so `toEqual` mismatches.

- [ ] **Step 3: Derive zero/fields from the registry**

In `ui/src/utils/nutrition.js`, replace lines 1–7:

```js
// Pure helpers for client-side daily nutrition aggregation and goal progress.

export const NUTRITION_ZERO = Object.freeze({
  calories: 0, protein_g: 0, carbohydrates_g: 0, fat_g: 0, fiber_g: 0, sodium_mg: 0,
})

const FIELDS = Object.keys(NUTRITION_ZERO)
```

with:

```js
// Pure helpers for client-side daily nutrition aggregation and goal progress.

import { NUTRIENTS } from './nutrients.js'

const FIELDS = NUTRIENTS.map((n) => n.key)

export const NUTRITION_ZERO = Object.freeze(
  Object.fromEntries(FIELDS.map((f) => [f, 0])),
)
```

Leave `sumNutrition` and `progressPct` unchanged — they already iterate `FIELDS`.

- [ ] **Step 4: Run test to verify it passes**

Run: `cd ui && npx vitest run src/utils/nutrition.test.js`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add ui/src/utils/nutrition.js ui/src/utils/nutrition.test.js
git commit -m "feat: sum all tracked nutrients for daily totals"
```

---

## Task 9: Today view — ring for calories, bars for the rest

**Files:**
- Modify: `ui/src/views/TodayView.vue:1-42`

- [ ] **Step 1: Update the script setup**

In `ui/src/views/TodayView.vue`, replace the `<script setup>` block (lines 1–21) with:

```vue
<script setup>
import { computed } from 'vue'
import NutritionRing from '../components/NutritionRing.vue'
import MacroBar from '../components/MacroBar.vue'
import MealCard from '../components/MealCard.vue'
import { mealsForLocalDay, sumNutrition, progressPct } from '../utils/nutrition.js'
import { NUTRIENTS } from '../utils/nutrients.js'

const props = defineProps({
  meals: { type: Array, default: () => [] },
  targets: { type: Object, default: null }, // { <nutrient_key>: number } or null
})
defineEmits(['log', 'delete', 'retry'])

const BAR_COLORS = {
  protein_g: 'var(--macro-protein)',
  carbohydrates_g: 'var(--macro-carbs)',
  fat_g: 'var(--macro-fat)',
}

const todayMeals = computed(() => {
  const today = new Date()
  const same = (m) => m.eaten_at && new Date(m.eaten_at).toDateString() === today.toDateString()
  return (props.meals || []).filter(same).sort((a, b) => new Date(b.eaten_at) - new Date(a.eaten_at))
})
const totals = computed(() => sumNutrition(mealsForLocalDay(props.meals)))
const t = computed(() => props.targets || {})
const caloriesTarget = computed(() => t.value.calories || null)

// Every set target except calories, in canonical registry order, as bars.
const barTargets = computed(() =>
  NUTRIENTS.filter((n) => n.key !== 'calories' && (t.value[n.key] || 0) > 0).map((n) => ({
    key: n.key,
    label: n.label,
    unit: n.unit,
    target: t.value[n.key],
    value: totals.value[n.key] || 0,
    color: BAR_COLORS[n.key] || 'var(--macro-protein)',
  })),
)
</script>
```

- [ ] **Step 2: Update the template summary block**

Replace the `<div class="summary">…</div>` block (lines 27–42) with:

```vue
    <div class="summary">
      <NutritionRing
        :value="totals.calories"
        :target="caloriesTarget"
        :pct="progressPct(totals.calories, caloriesTarget)"
        unit="cal"
      />
      <div class="macros">
        <MacroBar
          v-for="b in barTargets"
          :key="b.key"
          :label="b.label"
          :value="b.value"
          :target="b.target"
          :unit="b.unit"
          :pct="progressPct(b.value, b.target)"
          :color="b.color"
        />
      </div>
    </div>
```

- [ ] **Step 3: Build the UI to verify no template/lint errors**

Run: `cd ui && npm run build`
Expected: build succeeds.

Run: `cd ui && npm run lint`
Expected: no errors on `TodayView.vue`.

- [ ] **Step 4: Commit**

```bash
git add ui/src/views/TodayView.vue
git commit -m "feat: render daily progress for every set goal target"
```

---

## Task 10: Goals view — add/remove target picker

**Files:**
- Modify: `ui/src/views/GoalsView.vue:1-69`

- [ ] **Step 1: Replace the script setup**

In `ui/src/views/GoalsView.vue`, replace lines 1–40 (`<script setup>…</script>`) with:

```vue
<script setup>
import { ref, watch, onMounted, computed } from 'vue'
import BaseButton from '../components/base/BaseButton.vue'
import { useUserGoals } from '../composables/useUserGoals.js'
import { useAuth } from '../stores/auth'
import { NUTRIENTS, NUTRIENT_BY_KEY } from '../utils/nutrients.js'

const emit = defineEmits(['targets-updated'])

const { goals, targets, loading, saving, error, loadGoals, saveGoals } = useUserGoals()
const { logout } = useAuth()

const text = ref('')
const savedMsg = ref('')
// rows: ordered list of { key, value } the user is targeting.
const rows = ref([])
const pickKey = ref('')

// Build rows from a targets map, in canonical registry order.
const rowsFromTargets = (tg) =>
  NUTRIENTS.filter((n) => tg && tg[n.key] != null).map((n) => ({ key: n.key, value: String(tg[n.key]) }))

const available = computed(() =>
  NUTRIENTS.filter((n) => !rows.value.some((r) => r.key === n.key)),
)

const meta = (key) => NUTRIENT_BY_KEY[key]

const addTarget = () => {
  if (!pickKey.value) return
  rows.value.push({ key: pickKey.value, value: '' })
  pickKey.value = ''
}
const removeTarget = (key) => {
  rows.value = rows.value.filter((r) => r.key !== key)
}

const toTargets = () => {
  const out = {}
  for (const r of rows.value) {
    const v = r.value === '' || r.value === null ? null : Number(r.value)
    if (v != null && v > 0) out[r.key] = Math.round(v)
  }
  return out
}

onMounted(async () => {
  await loadGoals()
  text.value = goals.value
  rows.value = rowsFromTargets(targets.value)
})
watch(goals, (g) => { text.value = g })
watch(targets, (tg) => { rows.value = rowsFromTargets(tg) })

const save = async () => {
  savedMsg.value = ''
  await saveGoals(text.value, toTargets())
  savedMsg.value = 'Saved'
  emit('targets-updated', targets.value)
}
</script>
```

- [ ] **Step 2: Replace the daily-targets template section**

Replace the `<h2 class="section-label">Daily targets</h2>` heading and the `<div class="grid">…</div>` (lines 46–52) with:

```vue
    <h2 class="section-label">Daily targets</h2>
    <div class="targets">
      <div v-for="r in rows" :key="r.key" class="target-row">
        <label class="field">
          <span>{{ meta(r.key).label }} ({{ meta(r.key).unit }})</span>
          <input type="number" min="0" :max="meta(r.key).max" v-model="r.value" placeholder="0" />
        </label>
        <button type="button" class="remove" @click="removeTarget(r.key)" aria-label="Remove target">✕</button>
      </div>

      <div v-if="available.length" class="add-row">
        <select v-model="pickKey" class="picker">
          <option value="">Add a target…</option>
          <option v-for="n in available" :key="n.key" :value="n.key">{{ n.label }} ({{ n.unit }})</option>
        </select>
        <button type="button" class="add" :disabled="!pickKey" @click="addTarget">Add</button>
      </div>
    </div>
```

- [ ] **Step 3: Add styles for the new controls**

In the `<style scoped>` block of `GoalsView.vue`, after the `.grid` rule, add:

```css
.targets { display: flex; flex-direction: column; gap: var(--sp-3); }
.target-row { display: flex; align-items: flex-end; gap: var(--sp-3); }
.target-row .field { flex: 1; }
.remove { background: none; border: none; color: var(--error); font-size: var(--fs-md); padding: var(--sp-3); }
.add-row { display: flex; gap: var(--sp-3); align-items: center; }
.picker { flex: 1; border: 1px solid var(--border); border-radius: var(--r-md); padding: var(--sp-3); font-size: var(--fs-md); background: var(--surface); color: var(--text); }
.add { background: var(--accent); color: #fff; border: none; border-radius: var(--r-md); padding: var(--sp-3) var(--sp-4); font-weight: 700; }
.add:disabled { opacity: 0.5; }
```

(The `.grid` rule can be left in place unused or removed; removing it is fine since no element uses `grid` anymore.)

- [ ] **Step 4: Build and lint**

Run: `cd ui && npm run build`
Expected: build succeeds.

Run: `cd ui && npm run lint`
Expected: no errors on `GoalsView.vue`.

- [ ] **Step 5: Commit**

```bash
git add ui/src/views/GoalsView.vue
git commit -m "feat: add/remove picker for per-nutrient goal targets"
```

---

## Task 11: Update composable/api docstrings and confirm the full suite

**Files:**
- Modify: `ui/src/composables/useUserGoals.js:39-42`
- Modify: `ui/src/services/api.js:306-309`

These functions pass `targets` through opaquely, so only the doc comments change — but stale comments naming the four fixed fields are misleading.

- [ ] **Step 1: Update useUserGoals docstring**

In `ui/src/composables/useUserGoals.js`, change the `@param {object|null} newTargets` line:

```js
   * @param {object|null} newTargets - Optional map of nutrient key -> integer target, e.g. { calories: 2000, sodium_mg: 2300 }
```

- [ ] **Step 2: Update api.js docstring**

In `ui/src/services/api.js`, change the `@param {object|null} targets` line:

```js
 * @param {object|null} targets - Map of nutrient key -> integer target, or null to leave unchanged
```

- [ ] **Step 3: Run the full frontend suite + backend suite**

Run: `cd ui && npx vitest run`
Expected: PASS (existing `useUserGoals.test.js` and `api.test.js` treat targets as an opaque object, so they remain green; if either asserts the exact 4-field shape, update those assertions to the map shape, e.g. `{ calories: 2000 }`).

Run: `cd server && go test ./...`
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add ui/src/composables/useUserGoals.js ui/src/services/api.js
git commit -m "docs: describe goal targets as a nutrient map"
```

---

## Task 12: Full verification

- [ ] **Step 1: Backend — build, vet, test (incl. integration tag compiles)**

Run:
```bash
cd server && go build ./... && go vet ./... && go test ./... && go vet -tags integrationTest ./...
```
Expected: all PASS.

- [ ] **Step 2: Frontend — lint, test, build**

Run:
```bash
cd ui && npm run lint && npx vitest run && npm run build
```
Expected: all PASS.

- [ ] **Step 3: Migration dry-run**

Run: `cd server && go run ./cmd/migrate -dry-run`
Expected: `0007_goal_targets_jsonb` listed as pending, no parse error.

- [ ] **Step 4: Manual smoke (if a local stack is available)**

Per parent `CLAUDE.md` / infra `nutrits/dev`: start the local stack, log in, open Goals, add a non-macro target (e.g. Sodium 2300 mg) and a macro, save, reload to confirm persistence, then open Today and confirm the calorie ring plus a bar per saved target render with correct units.

---

## Notes for the implementer

- **`infra` repo:** No API Gateway change is needed — `GET|PUT /user/goals` already exist; only the JSON body shape of `targets` changed. The Aurora schema change ships via `cmd/migrate` (this repo), not Terraform.
- **Mock server:** infra `nutrits/dev/mock-ai-server.go` mirrors the analysis prompt/response contract. The prompt's "Daily targets:" line wording changed slightly (now `"<value> <unit> <label>"`); if the mock asserts on that exact text, update it. The response JSON contract (the `nutrition` object) is unchanged.
- **Registry sync:** `server/internal/nutrients/registry.go` and `ui/src/utils/nutrients.js` must stay in lockstep — same 15 keys, units, and maxes.
