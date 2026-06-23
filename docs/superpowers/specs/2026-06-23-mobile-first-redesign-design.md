# Nutrits Mobile-First Redesign — Design

**Date:** 2026-06-23
**Status:** Approved, ready for implementation planning

## Goal

Make the Nutrits UI more **consistent, simple, and mobile-first**. The app is used primarily on a phone, but the current UI is desktop-first and inconsistent: every component re-implements its own colors, buttons, inputs, and cards; two clashing visual languages (solid white cards vs. translucent glassmorphism on a purple gradient) coexist; and all features are stacked in one long scroll with no navigation. The single most mobile-hostile element is the Meal History, rendered as a 7-column `<table>`.

This is a **full rethink** of the information architecture and flows from a mobile-first standpoint — not just a restyle.

## Decisions (locked during brainstorming)

1. **Scope:** Full rethink of IA and flows, mobile-first.
2. **Goals model:** Add **structured numeric targets** (calorie + macro) alongside the existing free-text goals. This requires a small backend + DB migration.
3. **Navigation:** Bottom tab bar with **4 tabs + a center "＋"** to log a meal from anywhere.
4. **Visual direction:** "Warm & appetizing" — cream background, terracotta accent.
5. **Routing:** **No router added.** A single reactive `activeTab` state in `App.vue` switches views (matches the current no-router approach, keeps dependencies minimal).
6. **Weekly view:** The old `WeeklyDashboard` is **folded into the History tab**, not kept as its own destination.

## Information Architecture & Navigation

Persistent bottom tab bar, mobile-first:

| Tab | Contents |
|---|---|
| 🏠 **Today** | Calorie ring + macro bars vs. targets; today's meals as cards |
| 📅 **History** | Horizontal week strip (slimmed former WeeklyDashboard) + scrollable meal cards grouped by day |
| ➕ **Log** (center FAB) | Opens the meal-logging screen as a full-screen sheet from anywhere |
| 💬 **Insights** | The "ask about your meals" AI chat |
| 🎯 **Goals** | Numeric targets + free-text goals; sign-out lives here |

- Navigation state is a single reactive `activeTab` ref in `App.vue` — no router.
- The center **＋** opens a **modal overlay sheet**, not a tab, so logging floats above whatever tab is active.

## Screen-by-Screen

### Today (home)
- Terracotta **calorie ring**: consumed / target.
- Three **macro bars** beneath (protein, carbs, fat) vs. their targets.
- "Today's meals" rendered as tappable **meal cards** (thumbnail · description · time · calories). Tapping a card expands the full AI analysis.
- Empty state nudges the user to log their first meal.
- If targets are unset, show totals without a ring goal (graceful fallback — see Backend).

### Log (＋ sheet)
- The current `MealForm`, restyled: photo button, description textarea, datetime, primary "Analyze" button.
- On submit: close the sheet; the new meal appears as a **pending card on Today**.
- The existing async analyze → poll → update-in-place flow is **unchanged** (`POST /analyze-meal` → poll `GET /jobs/{jobId}`).

### History
- Swipeable **week strip**; tapping a day shows that day's totals + meals.
- The 7-column `<table>` is **removed**, replaced by the same `MealCard` component used on Today.

### Insights
- The existing meal chat (`useMealChat`), restyled into a cleaner conversational layout.

### Goals
- Numeric target inputs at top: calories, protein, carbs, fat.
- Free-text goals below (existing behavior, max 2000 chars).
- Save button. Sign-out action lives on this screen.

## Visual System (the consistency fix)

The root-cause fix for inconsistency is a single global stylesheet of **design tokens** as CSS custom properties — one source of truth, replacing the per-component copy-paste.

- **Color:** `--bg` cream `#faf6f0`, `--surface` white, `--accent` terracotta `#ef8a4d`, plus text/muted greys and semantic success/error tokens.
- **Spacing scale:** 4 / 8 / 12 / 16 / 24 / 32.
- **Radii:** sm / md / lg — replacing the ad-hoc 6/8/10/12/15/20px values.
- **Shadows** and **font sizes:** tokenized.

Shared base components so every screen draws from the same parts instead of re-implementing primitives:

- `BaseButton`, `BaseCard`
- `NutritionRing` (calorie ring)
- `MacroBar` (labeled progress bar)
- `MealCard` (used on Today and History)

Each existing component drops its bespoke styles and consumes tokens / base components. This is what makes the app consistent and simple rather than 7 visual islands.

## Backend Changes (minimal)

- **Migration `0005_add_goal_targets.sql`:** add nullable int columns to `users`: `target_calories`, `target_protein_g`, `target_carbs_g`, `target_fat_g`.
- Extend `models.GoalsRequest` / `models.GoalsResponse` with a `GoalTargets` struct.
- Extend `UsersStore.GetGoals` / `UpdateGoals` (or add `GetGoalTargets` / `UpdateGoalTargets`) to read/write the new columns. **New queries use named arguments** per project convention.
- Extend `GoalsHandler` (`GET|PUT /user/goals`) to round-trip targets alongside the free-text goals.
- **Consumed totals are computed client-side** from the already-loaded meals array — no new aggregation endpoint.
- Targets are **optional**: if unset, Today shows totals without a ring goal. When present, the AI prompt may include them.

## Frontend Architecture

- New `ui/src/styles/tokens.css`, imported in `main.js`. Remove the gradient/glassmorphism theme from `index.html`.
- `App.vue` becomes a thin shell: bottom tab bar + `<keep-alive>` view switch + the ＋ sheet overlay.
- Feature components become tab **views**: `views/TodayView.vue`, `views/HistoryView.vue`, `views/InsightsView.vue`, `views/GoalsView.vue`, plus the Log sheet.
- Existing composables (`useMeals`, `useUserGoals`, `useMealChat`, `useMealImage`) are reused **unchanged** — only presentation changes.
- Mobile-first CSS: base styles target small screens; a single `min-width` breakpoint widens layout for tablet/desktop.

## Testing

- Keep the existing Vitest setup. Add unit tests for new pure logic:
  - Client-side **daily-totals aggregation** from the meals array.
  - **Target / progress math** (consumed vs. target, percentage, clamping when target unset).
- Backend: table-driven test for the extended goals store/handler — targets round-trip + validation.
- Manual verification on a mobile viewport before merge.

## Sequencing

Built as a worktree feature branch (per CLAUDE.md), sequenced into independently reviewable stages:

1. **Foundation:** `tokens.css` + base components (`BaseButton`, `BaseCard`, `NutritionRing`, `MacroBar`, `MealCard`); `App.vue` shell with tab bar + ＋ sheet.
2. **Today + Log:** `TodayView` (ring, macro bars, meal cards, client-side totals) + restyled Log sheet.
3. **History:** week strip + day grouping using `MealCard` (remove the table).
4. **Insights + Goals + backend targets:** restyled chat; Goals view with numeric inputs; migration `0005` + goals store/handler/model changes.

## Out of Scope

- Dark mode (the token system makes it addable later; not built now).
- Adding a router / deep-linkable URLs.
- Any change to the async meal-analysis pipeline, auth, or the Bedrock/USDA flow.
- New aggregation/reporting endpoints.
