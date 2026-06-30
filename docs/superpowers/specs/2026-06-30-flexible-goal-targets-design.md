# Flexible Goal Targets — Design

**Date:** 2026-06-30
**Status:** Approved (design)

## Summary

Today a user can set daily goal targets for exactly four nutrients —
calories, protein, carbs, fat — modeled rigidly end to end (four fixed DB
columns, four struct fields, four form inputs, a fixed Today display). This
feature lets a user set a daily target for **any of the 15 nutrients the app
already tracks per meal**, choosing which ones via an add/remove picker.

The 15 tracked nutrients (from `models.NutritionalData`): calories, protein,
carbohydrates, fat, fiber, sugar, saturated fat, sodium, cholesterol,
vitamin A, vitamin C, vitamin D, calcium, iron, potassium.

## Goals

- A user can add a daily target for any of the 15 tracked nutrients and remove
  any target.
- Today's view shows progress against every target the user has set.
- Existing users' four targets are preserved (back-filled) with no data loss.

## Non-goals

- No change to which nutrients are tracked per meal (still 15).
- No new nutrients, no custom/user-defined nutrients.
- No per-nutrient goal scheduling (weekly/ranges) — still a single daily target
  per nutrient.

## Approach & data model

Goal targets become **keyed-by-nutrient** instead of four fixed fields, end to
end.

**Storage: single JSONB column.** Add `target_nutrients JSONB` to `users`,
holding `{ "<nutrient_key>": <int> }` (only set targets are present). This maps
naturally to a Go `map[string]int`, needs no new store, and suits a small
per-user map better than a normalized table.

Rejected alternative: a normalized `user_goal_targets` table — more relationally
correct but adds a store and queries for what is effectively a small map.

## Nutrient registry (single source of truth)

A registry lists all 15 nutrients as `{ key, label, unit, max }` where `key`
matches the `NutritionalData` JSON field name. It exists in two mirrored forms
(Go + JS) that must stay in sync.

| key | label | unit | max |
|-----|-------|------|-----|
| `calories` | Calories | cal | 20000 |
| `protein_g` | Protein | g | 2000 |
| `carbohydrates_g` | Carbs | g | 2000 |
| `fat_g` | Fat | g | 2000 |
| `fiber_g` | Fiber | g | 500 |
| `sugar_g` | Sugar | g | 1000 |
| `saturated_fat_g` | Saturated Fat | g | 1000 |
| `sodium_mg` | Sodium | mg | 100000 |
| `cholesterol_mg` | Cholesterol | mg | 100000 |
| `vitamin_a_mcg` | Vitamin A | mcg | 1000000 |
| `vitamin_c_mg` | Vitamin C | mg | 100000 |
| `vitamin_d_mcg` | Vitamin D | mcg | 1000000 |
| `calcium_mg` | Calcium | mg | 100000 |
| `iron_mg` | Iron | mg | 100000 |
| `potassium_mg` | Potassium | mg | 100000 |

Per-nutrient `max` values replace the current global `maxCalorieTarget` /
`maxMacroTarget`, which don't fit mg/mcg ranges. Targets are integers and must
be `>= 0` (0 means "no target"; absent key also means no target).

**Key unification:** the legacy target key `carbs_g` becomes `carbohydrates_g`
to match `NutritionalData`, so one registry serves both meal-summing and goals.

## Backend changes (`server/`)

- **`models/models.go`**: `GoalTargets` becomes `map[string]int` (e.g. a named
  type `type GoalTargets map[string]int`). `GoalsRequest` / `GoalsResponse`
  carry it as `targets`.
- **`internal/nutrition` (or a small `nutrients` package)**: the Go nutrient
  registry + a validation helper.
- **`internal/handlers/goals.go`**: `validateTargets` validates that every key
  is in the registry and `0 <= value <= max`; reject unknown keys.
- **`internal/db/users.go`**: `GetGoalTargets` / `UpdateGoalTargets` read/write
  the JSONB column (marshal/unmarshal `map[string]int`). Use named arguments
  for the new query per repo convention.
- **`server/migrations/0007_goal_targets_jsonb.sql`**: add `target_nutrients
  JSONB`; back-fill from the four `target_*` columns (mapping `target_carbs_g`
  → `carbohydrates_g`); drop the four old columns.

## Frontend changes (`ui/`)

- **`utils/nutrients.js`** (new): the JS nutrient registry mirroring the Go one.
- **`views/GoalsView.vue`**: replace the fixed 4-input grid with the picker —
  a list of currently-added targets (label + unit-suffixed number input +
  remove button) and an "Add target" control listing nutrients not yet added.
- **`utils/nutrition.js`**: `sumNutrition` sums every registry field rather than
  the hard-coded six; `NUTRITION_ZERO` derives from the registry.
- **`views/TodayView.vue`**: calories keeps `NutritionRing` when targeted; every
  other set target renders as a `MacroBar` (per the chosen "ring + all others as
  bars" layout), shown in canonical registry order. (Insertion order can't
  survive JSONB storage / Go map iteration, so registry order is used for a
  stable display.) Bars show value/target with the nutrient's unit.
- **`composables/useUserGoals.js`** and **`services/api.js`**: carry the
  `targets` map instead of the four fixed fields.

## Error handling

- Backend rejects (400) a payload with an unknown nutrient key or an out-of-range
  value, with a message naming the offending nutrient.
- Frontend prevents adding a duplicate nutrient and disables save while invalid.
- Back-fill migration is idempotent-friendly (guard with `IF NOT EXISTS` on the
  column add, consistent with existing migrations).

## Testing

- **`internal/db/users_targets_test.go`**: round-trip the map through the JSONB
  column; verify unset keys are absent.
- **`internal/handlers/goals_validate_test.go`**: known/unknown keys, per-nutrient
  range bounds (including a high-range mg/mcg nutrient).
- **Migration**: back-fill maps the four old columns into the JSONB map and
  renames `carbs_g` → `carbohydrates_g`.
- **`utils/nutrition.test.js`**: `sumNutrition` covers all registry fields.
- **`composables/useUserGoals.test.js`** and `api.test.js`: map-shaped payloads.
- **Today display**: ring shown for calories; arbitrary extra targets render as
  bars.

## Rollout / compatibility

The migration back-fills existing targets, so deployed users keep their
calories/protein/carbs/fat goals (now expressed in the map). No client action
required; the UI reads whatever keys are present.
