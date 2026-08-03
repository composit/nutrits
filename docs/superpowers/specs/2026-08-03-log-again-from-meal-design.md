# Design: "Log again" from a past meal

**Date:** 2026-08-03
**Status:** Approved

## Summary

Add an action on each logged meal that opens the existing "Log a meal" sheet with
that meal's description prefilled, so a user can quickly re-log something they've
eaten before. Only the **description text** is carried over — the time defaults to
"now" and no photo is reused. The user reviews and edits the prefilled text, then
submits through the normal analysis flow.

This restores (in the current mobile-first UI) the ability to reuse a previous
meal's description, which existed conceptually in the pre-redesign single-scroll UI
but was not carried into the `LogSheet`-based redesign.

## Non-goals

- Copying the meal's photo or its `eaten_at` time.
- Any backend or S3 change. The re-log is an ordinary `POST /analyze-meal`.
- A one-click "duplicate exactly" submit — the user always reviews/edits the
  prefilled description before analyzing.

## Architecture & data flow

The feature reuses the existing `retry` / `delete` event pattern, where a
`MealCard` emits an event, the enclosing view (`TodayView` / `HistoryView`)
re-emits it, and `App.vue` handles it. `App.vue` remains the single owner of the
`showLog` flag and the meal list.

New event name: `log-again`, carrying the meal description string.

### 1. `ui/src/components/MealCard.vue`

- Add a **"Log again"** button in the expanded `.actions` row, alongside the
  existing Retry/Delete links.
- Shown for **every** meal regardless of status (a description always exists). A
  `failed` meal therefore shows Retry, Log again, and Delete together — acceptable.
- On click: `$emit('log-again', meal.meal_description)`.
- Add `'log-again'` to the component's `defineEmits`.

### 2. `ui/src/views/TodayView.vue` and `ui/src/views/HistoryView.vue`

- Add `'log-again'` to each view's `defineEmits`.
- Forward it from the card, mirroring the existing forwards:
  `<MealCard ... @log-again="$emit('log-again', $event)">`.

### 3. `ui/src/App.vue`

- Add a `logPrefill` ref (`String`, default `''`).
- Introduce two open paths:
  - `openLog()` → `logPrefill.value = ''; showLog.value = true`. Wire the existing
    `+` triggers to it, replacing their current inline `showLog = true`:
    `TabBar @log` and `TodayView @log` (the empty-state CTA).
  - `handleLogAgain(description)` → `logPrefill.value = description;
    showLog.value = true`. Wire via `@log-again` on **both** `TodayView` and
    `HistoryView`.
- Pass the prefill into the sheet: `<LogSheet :initial-description="logPrefill" ...>`.

### 4. `ui/src/components/LogSheet.vue`

- Add prop `initialDescription: { type: String, default: '' }`.
- Initialize the description ref from it: `const description = ref(props.initialDescription)`.
- No watcher is needed: `App` mounts `LogSheet` fresh each time via
  `v-if="showLog"`, so setup-time initialization always reflects the latest
  prefill. Photo handling, time-defaults-to-now, and submit are unchanged.

## Testing (Vitest, matching existing `ui/src/**/*.test.js`)

- **`MealCard`**: clicking "Log again" emits `log-again` with the meal's
  `meal_description`.
- **`LogSheet`**: `initialDescription` renders into the textarea; the "Analyze
  nutrition" button is enabled when prefilled text is present and disabled when the
  prefill is empty.
- **`App`**: dispatching `log-again` opens the sheet with the description
  prefilled; opening via the plain `+` opens a blank sheet (guards against a stale
  prefill leaking across opens).

## Rollout

Frontend-only change. Ships with the normal UI build/deploy (S3 + CloudFront). No
migration, infra, or API Gateway change required.
