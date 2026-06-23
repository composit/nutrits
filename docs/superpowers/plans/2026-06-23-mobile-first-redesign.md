# Mobile-First Redesign Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Rebuild the Nutrits UI to be consistent, simple, and mobile-first: a 4-tab bottom-nav app (Today / History / Insights / Goals) with a center "＋" log button, driven by a shared design-token system, plus numeric goal targets to power a Today progress view.

**Architecture:** Vue 3 SPA, no router. `App.vue` becomes a shell that switches tab "views" via a reactive `activeTab` ref and renders a Log sheet overlay. A global `tokens.css` defines all color/spacing/radius/shadow variables; shared base components (`BaseButton`, `BaseCard`, `NutritionRing`, `MacroBar`, `MealCard`) consume them. Existing composables and `services/api.js` are reused unchanged except for added goal-target support. Backend gains nullable numeric target columns on `users` and extends the existing `GET|PUT /user/goals` endpoint.

**Tech Stack:** Vue 3 (Composition API, `<script setup>` for new components), Vite, Vitest + happy-dom, Go 1.26 (Lambda), Postgres (lib/pq), `cmd/migrate`.

---

## Working Directory & Conventions

- All work happens in the worktree `trees/mobile-redesign/` on branch `feat/mobile-redesign`.
- Frontend commands run from `trees/mobile-redesign/ui/`. Backend commands run from `trees/mobile-redesign/server/`.
- The visual palette (locked in the spec): `--bg` cream `#faf6f0`, `--surface` white `#ffffff`, `--accent` terracotta `#ef8a4d`, plus greys + semantic colors defined in Task 1.
- **Named-args note (read before Stage 4):** The DB driver is `lib/pq`, which does not support named SQL parameters. The project prefers named args, but honoring that literally would require adding `sqlx`/`pgx`. This plan follows the established positional `$1,$2` pattern already used throughout `internal/db/users.go`. If you want true named args, raise it before Task 18 — it's a dependency decision, not a code-detail.

---

## File Structure

**New frontend files**
- `ui/src/styles/tokens.css` — all design tokens + base element resets (Task 1)
- `ui/src/utils/nutrition.js` — pure aggregation/progress helpers (Task 2)
- `ui/src/utils/nutrition.test.js` — tests for the above (Task 2)
- `ui/src/components/base/BaseButton.vue` (Task 3)
- `ui/src/components/base/BaseCard.vue` (Task 3)
- `ui/src/components/NutritionRing.vue` (Task 4)
- `ui/src/components/MacroBar.vue` (Task 4)
- `ui/src/components/MealCard.vue` (Task 5)
- `ui/src/components/TabBar.vue` (Task 6)
- `ui/src/components/LogSheet.vue` (Task 8)
- `ui/src/components/WeekStrip.vue` (Task 9)
- `ui/src/views/TodayView.vue` (Task 7)
- `ui/src/views/HistoryView.vue` (Task 10)
- `ui/src/views/InsightsView.vue` (Task 16)
- `ui/src/views/GoalsView.vue` (Task 15)

**Modified frontend files**
- `ui/index.html` — strip gradient/glass theme (Task 1)
- `ui/src/main.js` — import `tokens.css` (Task 1)
- `ui/src/App.vue` — shell: tab switch + Log sheet (Task 6)
- `ui/src/services/api.js` — send/receive `targets` on goals (Task 14)
- `ui/src/composables/useUserGoals.js` — targets state (Task 14)

**New/modified backend files**
- `server/migrations/0005_add_goal_targets.sql` (Task 11)
- `server/models/models.go` — `GoalTargets` + extend goals req/resp (Task 11)
- `server/internal/db/users.go` — `GetGoalTargets` / `UpdateGoalTargets` (Task 12)
- `server/internal/db/users_targets_test.go` — integration test (Task 12)
- `server/internal/handlers/goals.go` — round-trip targets + validate (Task 13)
- `server/internal/handlers/goals_validate_test.go` — unit test for validation (Task 13)
- `server/internal/async/processor.go` — include targets in AI prompt (Task 17)

---

# Stage 1 — Foundation

## Task 1: Design tokens + strip legacy theme

**Files:**
- Create: `ui/src/styles/tokens.css`
- Modify: `ui/src/main.js`
- Modify: `ui/index.html`

- [ ] **Step 1: Create the token stylesheet**

Create `ui/src/styles/tokens.css`:

```css
:root {
  /* Color */
  --bg: #faf6f0;
  --surface: #ffffff;
  --surface-2: #f3ece2;
  --accent: #ef8a4d;
  --accent-strong: #e3702c;
  --text: #2c2419;
  --text-muted: #8a7d6b;
  --border: #ece2d4;
  --success: #2f9e6b;
  --error: #d6453a;
  --error-bg: #fbe9e7;

  /* Macro accent hues (used by MacroBar) */
  --macro-protein: #ef8a4d;
  --macro-carbs: #e6a86b;
  --macro-fat: #d99e7a;

  /* Spacing scale */
  --sp-1: 4px;
  --sp-2: 8px;
  --sp-3: 12px;
  --sp-4: 16px;
  --sp-6: 24px;
  --sp-8: 32px;

  /* Radii */
  --r-sm: 8px;
  --r-md: 14px;
  --r-lg: 22px;
  --r-pill: 999px;

  /* Shadows */
  --shadow-sm: 0 2px 10px rgba(60, 40, 20, 0.06);
  --shadow-md: 0 10px 30px rgba(0, 0, 0, 0.14);

  /* Type scale */
  --fs-xs: 12px;
  --fs-sm: 14px;
  --fs-md: 16px;
  --fs-lg: 20px;
  --fs-xl: 26px;
  --fs-2xl: 32px;

  /* Layout */
  --tabbar-h: 64px;
  --maxw: 480px;
}

* { margin: 0; padding: 0; box-sizing: border-box; }

html, body {
  background: var(--bg);
  color: var(--text);
  font-family: 'Segoe UI', Tahoma, Geneva, Verdana, sans-serif;
  line-height: 1.5;
  -webkit-font-smoothing: antialiased;
}

#app { min-height: 100vh; min-height: 100dvh; }

button { font-family: inherit; cursor: pointer; }
input, textarea, select { font-family: inherit; }
```

- [ ] **Step 2: Import tokens in the app entry**

Replace the contents of `ui/src/main.js` with:

```js
import { createApp } from 'vue'
import App from './App.vue'
import './styles/tokens.css'

createApp(App).mount('#app')
```

- [ ] **Step 3: Remove the legacy gradient/glass theme from index.html**

In `ui/index.html`, delete the entire `<style>...</style>` block in `<head>` (the `*` reset and the `body { background: linear-gradient(...) }` rules). Leave the rest of the file unchanged. The reset + base styles now live in `tokens.css`.

- [ ] **Step 4: Verify the build still works**

Run (from `ui/`): `npm run build`
Expected: build succeeds, exits 0.

- [ ] **Step 5: Commit**

```bash
git add ui/src/styles/tokens.css ui/src/main.js ui/index.html
git commit -m "feat(ui): add design tokens and remove legacy gradient theme"
```

---

## Task 2: Nutrition aggregation utilities (TDD)

Pure functions for client-side daily totals and progress math. No Vue, fully unit-tested.

**Files:**
- Create: `ui/src/utils/nutrition.js`
- Test: `ui/src/utils/nutrition.test.js`

- [ ] **Step 1: Write the failing tests**

Create `ui/src/utils/nutrition.test.js`:

```js
import { describe, it, expect } from 'vitest'
import { mealsForLocalDay, sumNutrition, progressPct, NUTRITION_ZERO } from './nutrition.js'

const meal = (eaten_at, status, nutrition) => ({ eaten_at, status, nutrition })

describe('mealsForLocalDay', () => {
  it('keeps only completed meals on the same local calendar day', () => {
    const ref = new Date('2026-06-23T12:00:00')
    const sameDay = meal('2026-06-23T08:30:00', 'completed', { calories: 100 })
    const otherDay = meal('2026-06-22T23:30:00', 'completed', { calories: 100 })
    const pendingSameDay = meal('2026-06-23T09:00:00', 'pending', null)
    const result = mealsForLocalDay([sameDay, otherDay, pendingSameDay], ref)
    expect(result).toEqual([sameDay])
  })
})

describe('sumNutrition', () => {
  it('sums all macro fields and ignores meals without nutrition', () => {
    const meals = [
      meal('x', 'completed', { calories: 300, protein_g: 20, carbohydrates_g: 30, fat_g: 10, fiber_g: 5, sodium_mg: 200 }),
      meal('y', 'completed', { calories: 200, protein_g: 10, carbohydrates_g: 25, fat_g: 8, fiber_g: 3, sodium_mg: 150 }),
      meal('z', 'pending', null),
    ]
    expect(sumNutrition(meals)).toEqual({
      calories: 500, protein_g: 30, carbohydrates_g: 55, fat_g: 18, fiber_g: 8, sodium_mg: 350,
    })
  })

  it('returns a zeroed total for an empty list', () => {
    expect(sumNutrition([])).toEqual(NUTRITION_ZERO)
  })
})

describe('progressPct', () => {
  it('returns null when target is missing or zero', () => {
    expect(progressPct(500, null)).toBeNull()
    expect(progressPct(500, 0)).toBeNull()
    expect(progressPct(500, undefined)).toBeNull()
  })
  it('returns a clamped, rounded percentage', () => {
    expect(progressPct(1000, 2000)).toBe(50)
    expect(progressPct(2500, 2000)).toBe(100)
    expect(progressPct(333, 1000)).toBe(33)
  })
})
```

- [ ] **Step 2: Run tests to verify they fail**

Run (from `ui/`): `npm run test -- nutrition`
Expected: FAIL — `nutrition.js` does not exist.

- [ ] **Step 3: Implement the utilities**

Create `ui/src/utils/nutrition.js`:

```js
// Pure helpers for client-side daily nutrition aggregation and goal progress.

export const NUTRITION_ZERO = Object.freeze({
  calories: 0, protein_g: 0, carbohydrates_g: 0, fat_g: 0, fiber_g: 0, sodium_mg: 0,
})

const FIELDS = Object.keys(NUTRITION_ZERO)

const sameLocalDay = (a, b) =>
  a.getFullYear() === b.getFullYear() &&
  a.getMonth() === b.getMonth() &&
  a.getDate() === b.getDate()

/**
 * Completed meals whose eaten_at falls on the same local calendar day as refDate.
 * @param {Array} meals
 * @param {Date} refDate
 */
export function mealsForLocalDay(meals, refDate = new Date()) {
  return (meals || []).filter(
    (m) => m.status === 'completed' && m.eaten_at && sameLocalDay(new Date(m.eaten_at), refDate)
  )
}

/**
 * Sum all macro fields across meals; meals without a nutrition object are ignored.
 * @param {Array} meals
 * @returns {{calories:number, protein_g:number, carbohydrates_g:number, fat_g:number, fiber_g:number, sodium_mg:number}}
 */
export function sumNutrition(meals) {
  const total = { ...NUTRITION_ZERO }
  for (const m of meals || []) {
    if (!m.nutrition) continue
    for (const f of FIELDS) total[f] += Number(m.nutrition[f]) || 0
  }
  return total
}

/**
 * Progress percentage of consumed against target, clamped 0..100 and rounded.
 * Returns null when no usable target is set (so the UI can hide the goal ring).
 */
export function progressPct(consumed, target) {
  if (!target || target <= 0) return null
  return Math.min(100, Math.max(0, Math.round((consumed / target) * 100)))
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run (from `ui/`): `npm run test -- nutrition`
Expected: PASS (all cases green).

- [ ] **Step 5: Commit**

```bash
git add ui/src/utils/nutrition.js ui/src/utils/nutrition.test.js
git commit -m "feat(ui): add nutrition aggregation and progress utilities"
```

---

## Task 3: Base button and card components

**Files:**
- Create: `ui/src/components/base/BaseButton.vue`
- Create: `ui/src/components/base/BaseCard.vue`

- [ ] **Step 1: Create BaseButton**

Create `ui/src/components/base/BaseButton.vue`:

```vue
<script setup>
defineProps({
  variant: { type: String, default: 'primary' }, // primary | ghost | danger
  block: { type: Boolean, default: false },
  disabled: { type: Boolean, default: false },
})
</script>

<template>
  <button class="btn" :class="[`btn--${variant}`, { 'btn--block': block }]" :disabled="disabled">
    <slot />
  </button>
</template>

<style scoped>
.btn {
  border: none;
  border-radius: var(--r-md);
  padding: var(--sp-3) var(--sp-6);
  font-size: var(--fs-md);
  font-weight: 700;
  transition: transform 0.12s ease, opacity 0.12s ease;
}
.btn:active { transform: translateY(1px); }
.btn:disabled { opacity: 0.5; cursor: not-allowed; }
.btn--block { width: 100%; }
.btn--primary { background: var(--accent); color: #fff; box-shadow: var(--shadow-sm); }
.btn--ghost { background: var(--surface-2); color: var(--text); }
.btn--danger { background: var(--error-bg); color: var(--error); }
</style>
```

- [ ] **Step 2: Create BaseCard**

Create `ui/src/components/base/BaseCard.vue`:

```vue
<template>
  <div class="card"><slot /></div>
</template>

<style scoped>
.card {
  background: var(--surface);
  border-radius: var(--r-md);
  box-shadow: var(--shadow-sm);
  padding: var(--sp-4);
}
</style>
```

- [ ] **Step 3: Verify the build**

Run (from `ui/`): `npm run build`
Expected: succeeds (components compile even though not yet imported).

- [ ] **Step 4: Commit**

```bash
git add ui/src/components/base/BaseButton.vue ui/src/components/base/BaseCard.vue
git commit -m "feat(ui): add BaseButton and BaseCard primitives"
```

---

## Task 4: NutritionRing and MacroBar

**Files:**
- Create: `ui/src/components/NutritionRing.vue`
- Create: `ui/src/components/MacroBar.vue`

- [ ] **Step 1: Create NutritionRing**

Create `ui/src/components/NutritionRing.vue`. `pct` may be `null` (no target) — then render a neutral full track with the raw value only.

```vue
<script setup>
import { computed } from 'vue'

const props = defineProps({
  value: { type: Number, required: true },   // consumed, e.g. calories
  target: { type: Number, default: null },   // null when no goal set
  pct: { type: Number, default: null },      // 0..100 or null
  unit: { type: String, default: 'cal' },
})

const ringStyle = computed(() => {
  const filled = props.pct ?? 0
  return {
    background: `conic-gradient(var(--accent) 0 ${filled}%, var(--surface-2) ${filled}% 100%)`,
  }
})
const caption = computed(() =>
  props.target ? `of ${props.target} ${props.unit}` : props.unit
)
</script>

<template>
  <div class="ring" :style="ringStyle">
    <div class="inner">
      <b>{{ Math.round(value) }}</b>
      <span>{{ caption }}</span>
    </div>
  </div>
</template>

<style scoped>
.ring {
  width: 140px; height: 140px; border-radius: 50%;
  display: flex; align-items: center; justify-content: center; flex: 0 0 auto;
}
.inner {
  width: 108px; height: 108px; border-radius: 50%; background: var(--bg);
  display: flex; flex-direction: column; align-items: center; justify-content: center;
}
.inner b { font-size: var(--fs-xl); color: var(--text); line-height: 1; }
.inner span { font-size: var(--fs-xs); color: var(--text-muted); margin-top: 3px; }
</style>
```

- [ ] **Step 2: Create MacroBar**

Create `ui/src/components/MacroBar.vue`:

```vue
<script setup>
import { computed } from 'vue'

const props = defineProps({
  label: { type: String, required: true },
  value: { type: Number, required: true },
  target: { type: Number, default: null },
  unit: { type: String, default: 'g' },
  pct: { type: Number, default: null },
  color: { type: String, default: 'var(--macro-protein)' },
})

const widthStyle = computed(() => ({ width: `${props.pct ?? 0}%`, background: props.color }))
const caption = computed(() =>
  props.target
    ? `${Math.round(props.value)} / ${props.target}${props.unit}`
    : `${Math.round(props.value)}${props.unit}`
)
</script>

<template>
  <div class="macro">
    <small>{{ label }} {{ caption }}</small>
    <div class="bar"><i :style="widthStyle"></i></div>
  </div>
</template>

<style scoped>
.macro { display: flex; flex-direction: column; gap: var(--sp-1); }
.macro small { font-size: var(--fs-sm); color: var(--text-muted); }
.bar { height: 10px; border-radius: var(--r-sm); background: var(--surface-2); overflow: hidden; }
.bar i { display: block; height: 100%; border-radius: var(--r-sm); transition: width 0.3s ease; }
</style>
```

- [ ] **Step 3: Verify the build**

Run (from `ui/`): `npm run build`
Expected: succeeds.

- [ ] **Step 4: Commit**

```bash
git add ui/src/components/NutritionRing.vue ui/src/components/MacroBar.vue
git commit -m "feat(ui): add NutritionRing and MacroBar display components"
```

---

## Task 5: MealCard

A single meal rendered as a tappable card; expands to show analysis. Used by Today and History.

**Files:**
- Create: `ui/src/components/MealCard.vue`

- [ ] **Step 1: Create MealCard**

Create `ui/src/components/MealCard.vue`:

```vue
<script setup>
import { ref, computed } from 'vue'

const props = defineProps({
  meal: { type: Object, required: true },
})
defineEmits(['delete', 'retry'])

const expanded = ref(false)
const toggle = () => { expanded.value = !expanded.value }

const time = computed(() => {
  if (!props.meal.eaten_at) return ''
  return new Date(props.meal.eaten_at).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })
})
const calories = computed(() => Math.round(props.meal.nutrition?.calories || 0))
const isCompleted = computed(() => props.meal.status === 'completed')
const isFailed = computed(() => props.meal.status === 'failed')
const isPending = computed(() => props.meal.status === 'pending' || props.meal.status === 'analyzing')
</script>

<template>
  <div class="meal" @click="toggle">
    <div class="thumb" :class="{ ph: !meal.image_url }">
      <img v-if="meal.image_url" :src="meal.image_url" alt="meal" loading="lazy" />
    </div>
    <div class="body">
      <b class="desc">{{ meal.meal_description }}</b>
      <span class="time">
        {{ time }}
        <span v-if="isPending" class="badge">Analyzing…</span>
        <span v-else-if="isFailed" class="badge badge--fail">Failed</span>
      </span>
    </div>
    <div class="cal" v-if="isCompleted">{{ calories }}</div>
    <div class="cal cal--muted" v-else>—</div>

    <div class="details" v-if="expanded" @click.stop>
      <p v-if="isCompleted" class="analysis">{{ meal.analysis }}</p>
      <p v-else-if="isFailed" class="analysis err">{{ meal.error_message || 'Analysis failed.' }}</p>
      <p v-else class="analysis">Analysis in progress…</p>
      <div class="actions">
        <button v-if="isFailed" class="link" @click="$emit('retry', meal.id)">Retry</button>
        <button class="link danger" @click="$emit('delete', meal.id)">Delete</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.meal {
  background: var(--surface); border-radius: var(--r-md); box-shadow: var(--shadow-sm);
  padding: var(--sp-3) var(--sp-4); display: grid;
  grid-template-columns: 48px 1fr auto; align-items: center; gap: var(--sp-3);
}
.thumb { width: 48px; height: 48px; border-radius: var(--r-sm); overflow: hidden; background: var(--surface-2); }
.thumb img { width: 100%; height: 100%; object-fit: cover; }
.body { min-width: 0; }
.desc { font-size: var(--fs-md); color: var(--text); display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.time { font-size: var(--fs-xs); color: var(--text-muted); display: flex; gap: var(--sp-2); align-items: center; }
.badge { background: var(--surface-2); color: var(--text-muted); border-radius: var(--r-pill); padding: 1px 8px; font-size: 11px; }
.badge--fail { background: var(--error-bg); color: var(--error); }
.cal { font-size: var(--fs-md); font-weight: 800; color: var(--accent); }
.cal--muted { color: var(--text-muted); }
.details { grid-column: 1 / -1; border-top: 1px solid var(--border); padding-top: var(--sp-3); }
.analysis { font-size: var(--fs-sm); color: var(--text); }
.analysis.err { color: var(--error); }
.actions { display: flex; gap: var(--sp-4); margin-top: var(--sp-2); }
.link { background: none; border: none; color: var(--text-muted); font-size: var(--fs-sm); font-weight: 600; }
.link.danger { color: var(--error); }
</style>
```

- [ ] **Step 2: Verify the build**

Run (from `ui/`): `npm run build`
Expected: succeeds.

- [ ] **Step 3: Commit**

```bash
git add ui/src/components/MealCard.vue
git commit -m "feat(ui): add MealCard component"
```

---

## Task 6: App shell — TabBar + view switching + Log sheet slot

Refactor `App.vue` so the authenticated view is a tabbed shell. Views are placeholders here; filled in later tasks. This keeps each task shippable.

**Files:**
- Create: `ui/src/components/TabBar.vue`
- Modify: `ui/src/App.vue`

- [ ] **Step 1: Create TabBar**

Create `ui/src/components/TabBar.vue`:

```vue
<script setup>
defineProps({ active: { type: String, required: true } })
defineEmits(['navigate', 'log'])

const tabs = [
  { id: 'today', icon: '🏠', label: 'Today' },
  { id: 'history', icon: '📅', label: 'History' },
  { id: 'insights', icon: '💬', label: 'Insights' },
  { id: 'goals', icon: '🎯', label: 'Goals' },
]
</script>

<template>
  <nav class="tabbar">
    <button
      v-for="t in tabs.slice(0, 2)" :key="t.id"
      class="tab" :class="{ on: active === t.id }"
      @click="$emit('navigate', t.id)"
    >
      <span class="ic">{{ t.icon }}</span>{{ t.label }}
    </button>

    <button class="fab" aria-label="Log a meal" @click="$emit('log')">＋</button>

    <button
      v-for="t in tabs.slice(2)" :key="t.id"
      class="tab" :class="{ on: active === t.id }"
      @click="$emit('navigate', t.id)"
    >
      <span class="ic">{{ t.icon }}</span>{{ t.label }}
    </button>
  </nav>
</template>

<style scoped>
.tabbar {
  position: fixed; bottom: 0; left: 0; right: 0; height: var(--tabbar-h);
  max-width: var(--maxw); margin: 0 auto;
  background: var(--surface); border-top: 1px solid var(--border);
  display: flex; align-items: center; justify-content: space-around; position: fixed;
  padding-bottom: env(safe-area-inset-bottom);
}
.tab {
  background: none; border: none; flex: 1;
  display: flex; flex-direction: column; align-items: center; gap: 3px;
  font-size: 11px; color: var(--text-muted);
}
.tab.on { color: var(--accent); }
.tab .ic { font-size: 21px; line-height: 1; }
.fab {
  width: 58px; height: 58px; border-radius: 50%; background: var(--accent); color: #fff;
  border: none; font-size: 30px; font-weight: 300; flex: 0 0 auto;
  box-shadow: 0 6px 18px rgba(239, 138, 77, 0.5);
  display: flex; align-items: center; justify-content: center;
  transform: translateY(-14px);
}
</style>
```

- [ ] **Step 2: Rewrite App.vue as the shell**

Replace `ui/src/App.vue` with the following. It preserves the existing auth flow and meal-loading logic, swaps the long scroll for tabbed views, and renders the Log sheet overlay. Placeholder views are inline `<div>`s until their tasks land.

```vue
<script setup>
import { ref, onMounted } from 'vue'
import LoginForm from './components/LoginForm.vue'
import TabBar from './components/TabBar.vue'
import { fetchMealHistory } from './services/api'
import { useAuth } from './stores/auth'

const { isAuthenticated, user, logout, loadAuth } = useAuth()

const meals = ref([])
const isLoadingHistory = ref(false)
const historyError = ref('')
const activeTab = ref('today')
const showLog = ref(false)

const loadMealHistory = async () => {
  if (!isAuthenticated.value) return
  isLoadingHistory.value = true
  historyError.value = ''
  try {
    const response = await fetchMealHistory()
    meals.value = response.data || []
  } catch (error) {
    if (error.response?.status === 401) { handleLogout(); return }
    historyError.value = error.response?.data?.error || 'Failed to load meal history'
  } finally {
    isLoadingHistory.value = false
  }
}

const handleMealSubmitted = (pendingMeal) => { meals.value.unshift(pendingMeal) }
const handleMealAnalyzed = (completed) => {
  const i = meals.value.findIndex((m) => m.id === completed.id)
  if (i !== -1) meals.value[i] = { ...meals.value[i], ...completed, status: 'completed' }
  else meals.value.unshift(completed)
}
const handleMealDeleted = (id) => { meals.value = meals.value.filter((m) => m.id !== id) }
const handleLoginSuccess = () => loadMealHistory()
const handleLogout = () => { logout(); meals.value = []; historyError.value = '' }

onMounted(() => {
  loadAuth()
  if (isAuthenticated.value) loadMealHistory()
})
</script>

<template>
  <div v-if="!isAuthenticated" class="auth-screen">
    <LoginForm @login-success="handleLoginSuccess" />
  </div>

  <div v-else class="app-shell">
    <main class="content">
      <section v-if="activeTab === 'today'" class="view">
        <h1 class="view-title">Today</h1>
        <p class="placeholder">Today view — added in Task 7.</p>
      </section>
      <section v-else-if="activeTab === 'history'" class="view">
        <h1 class="view-title">History</h1>
        <p class="placeholder">History view — added in Task 10.</p>
      </section>
      <section v-else-if="activeTab === 'insights'" class="view">
        <h1 class="view-title">Insights</h1>
        <p class="placeholder">Insights view — added in Task 16.</p>
      </section>
      <section v-else-if="activeTab === 'goals'" class="view">
        <h1 class="view-title">Goals</h1>
        <p class="placeholder">Goals view — added in Task 15.</p>
      </section>
    </main>

    <TabBar :active="activeTab" @navigate="activeTab = $event" @log="showLog = true" />

    <!-- Log sheet overlay placeholder; replaced in Task 8 -->
    <div v-if="showLog" class="sheet-backdrop" @click.self="showLog = false">
      <div class="sheet"><p class="placeholder">Log sheet — added in Task 8.</p>
        <button @click="showLog = false">Close</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.auth-screen { min-height: 100dvh; display: flex; align-items: center; justify-content: center; padding: var(--sp-4); }
.app-shell { max-width: var(--maxw); margin: 0 auto; min-height: 100dvh; }
.content { padding: var(--sp-4) var(--sp-4) calc(var(--tabbar-h) + var(--sp-6)); }
.view-title { font-size: var(--fs-2xl); font-weight: 800; margin-bottom: var(--sp-4); }
.placeholder { color: var(--text-muted); }
.sheet-backdrop { position: fixed; inset: 0; background: rgba(0,0,0,0.35); display: flex; align-items: flex-end; z-index: 50; }
.sheet { background: var(--surface); width: 100%; max-width: var(--maxw); margin: 0 auto; border-radius: var(--r-lg) var(--r-lg) 0 0; padding: var(--sp-6); }
</style>
```

- [ ] **Step 3: Run unit tests + build**

Run (from `ui/`): `npm run test`
Expected: existing tests (auth, api, nutrition) PASS.
Run: `npm run build`
Expected: succeeds.

- [ ] **Step 4: Manual check on a mobile viewport**

Run (from `ui/`): `npm run dev`, open in a mobile-sized viewport (DevTools device toolbar). Log in. Confirm: bottom tab bar with 4 tabs + center ＋, tapping tabs switches the placeholder views, ＋ opens/closes the sheet placeholder.

- [ ] **Step 5: Commit**

```bash
git add ui/src/components/TabBar.vue ui/src/App.vue
git commit -m "feat(ui): tabbed app shell with bottom nav and log sheet slot"
```

---

# Stage 2 — Today + Log

## Task 7: TodayView

**Files:**
- Create: `ui/src/views/TodayView.vue`
- Modify: `ui/src/App.vue` (use the real view + pass props/handlers)

- [ ] **Step 1: Create TodayView**

Create `ui/src/views/TodayView.vue`. Targets come in as a `targets` prop (object or `null`); until Task 14 wires real targets, `App.vue` passes `null`, so the ring/bars gracefully show totals without goals.

```vue
<script setup>
import { computed } from 'vue'
import NutritionRing from '../components/NutritionRing.vue'
import MacroBar from '../components/MacroBar.vue'
import MealCard from '../components/MealCard.vue'
import { mealsForLocalDay, sumNutrition, progressPct } from '../utils/nutrition.js'

const props = defineProps({
  meals: { type: Array, default: () => [] },
  targets: { type: Object, default: null }, // { calories, protein_g, carbs_g, fat_g } or null
})
defineEmits(['log', 'delete', 'retry'])

const todayMeals = computed(() => {
  // show all of today's meals (incl. pending) sorted newest first; totals use completed only
  const today = new Date()
  const same = (m) => m.eaten_at && new Date(m.eaten_at).toDateString() === today.toDateString()
  return (props.meals || []).filter(same).sort((a, b) => new Date(b.eaten_at) - new Date(a.eaten_at))
})
const totals = computed(() => sumNutrition(mealsForLocalDay(props.meals)))
const t = computed(() => props.targets || {})
</script>

<template>
  <section class="view">
    <h1 class="view-title">Today</h1>

    <div class="summary">
      <NutritionRing
        :value="totals.calories"
        :target="t.calories || null"
        :pct="progressPct(totals.calories, t.calories)"
        unit="cal"
      />
      <div class="macros">
        <MacroBar label="Protein" :value="totals.protein_g" :target="t.protein_g || null"
                  :pct="progressPct(totals.protein_g, t.protein_g)" color="var(--macro-protein)" />
        <MacroBar label="Carbs" :value="totals.carbohydrates_g" :target="t.carbs_g || null"
                  :pct="progressPct(totals.carbohydrates_g, t.carbs_g)" color="var(--macro-carbs)" />
        <MacroBar label="Fat" :value="totals.fat_g" :target="t.fat_g || null"
                  :pct="progressPct(totals.fat_g, t.fat_g)" color="var(--macro-fat)" />
      </div>
    </div>

    <h2 class="section-label">Today's meals</h2>
    <div v-if="todayMeals.length" class="meal-list">
      <MealCard v-for="m in todayMeals" :key="m.id" :meal="m"
                @delete="$emit('delete', $event)" @retry="$emit('retry', $event)" />
    </div>
    <div v-else class="empty">
      <p>No meals logged today.</p>
      <button class="empty-cta" @click="$emit('log')">＋ Log your first meal</button>
    </div>
  </section>
</template>

<style scoped>
.view-title { font-size: var(--fs-2xl); font-weight: 800; margin-bottom: var(--sp-4); }
.summary { display: flex; gap: var(--sp-6); align-items: center; margin-bottom: var(--sp-6); }
.macros { display: flex; flex-direction: column; gap: var(--sp-3); flex: 1; }
.section-label { font-size: var(--fs-xs); text-transform: uppercase; letter-spacing: 0.06em; color: var(--text-muted); font-weight: 700; margin-bottom: var(--sp-3); }
.meal-list { display: flex; flex-direction: column; gap: var(--sp-3); }
.empty { text-align: center; color: var(--text-muted); padding: var(--sp-8) 0; }
.empty-cta { margin-top: var(--sp-3); background: var(--accent); color: #fff; border: none; border-radius: var(--r-md); padding: var(--sp-3) var(--sp-6); font-weight: 700; }
</style>
```

- [ ] **Step 2: Wire TodayView into App.vue**

In `ui/src/App.vue`: import the view and replace the `today` placeholder section.

Add to the `<script setup>` imports:
```js
import TodayView from './views/TodayView.vue'
```

Replace the `today` `<section>...</section>` block with:
```vue
      <TodayView
        v-if="activeTab === 'today'"
        :meals="meals"
        :targets="null"
        @log="showLog = true"
        @delete="handleMealDeleted"
        @retry="() => {}"
      />
```
(Real `targets` and a real retry handler arrive in Tasks 14/8. `handleMealDeleted` already exists; it removes from local state. Server-side delete is wired through the Log sheet/`useMeals` in later tasks — for now deletion from Today updates local state and the History task will own the API call.)

> Note: keep the `handleMealDeleted` call to the API consistent — if you prefer the delete to hit the server now, import `deleteMeal` from `services/api` and call it in `handleMealDeleted` before filtering. This is optional polish; functionally the History task formalizes delete.

- [ ] **Step 3: Test + build**

Run (from `ui/`): `npm run test` → PASS. `npm run build` → succeeds.

- [ ] **Step 4: Manual check**

`npm run dev`, mobile viewport: Today shows a ring (no goal yet, just the number), three macro bars, and meal cards / empty state. Tapping a card expands its analysis.

- [ ] **Step 5: Commit**

```bash
git add ui/src/views/TodayView.vue ui/src/App.vue
git commit -m "feat(ui): Today view with calorie ring, macro bars, and meal cards"
```

---

## Task 8: Log sheet (restyled MealForm)

Move the existing `MealForm` logic into a `LogSheet` modal and restyle with tokens/base components. Reuse `useMealImage` and the existing submit + poll flow.

**Files:**
- Create: `ui/src/components/LogSheet.vue`
- Modify: `ui/src/App.vue`

- [ ] **Step 1: Create LogSheet**

Create `ui/src/components/LogSheet.vue`. Port the submit/image logic from `ui/src/components/MealForm.vue` (read its `<script>` for the exact flow), wrapped in a bottom-sheet shell. Key behaviors preserved: default datetime = now; optional photo → server description appended to text; submit returns `{ meal_id, job_id }`; emit `submitted` with a pending meal immediately, then poll and emit `analyzed`.

```vue
<script setup>
import { ref, reactive, onMounted } from 'vue'
import BaseButton from './base/BaseButton.vue'
import { submitMealForAnalysis, waitForMealAnalysis } from '../services/api'
import { useMealImage } from '../composables/useMealImage'

const emit = defineEmits(['close', 'submitted', 'analyzed'])

const description = ref('')
const dateTime = ref('')
const isLoading = ref(false)
const error = ref('')
const image = reactive(useMealImage())
const fileInput = ref(null)

const nowLocal = () => {
  const d = new Date()
  d.setMinutes(d.getMinutes() - d.getTimezoneOffset())
  return d.toISOString().slice(0, 16)
}
onMounted(() => { dateTime.value = nowLocal() })

const pickFile = () => fileInput.value?.click()
const onFile = async (e) => {
  const f = e.target.files?.[0]
  if (!f) return
  const desc = await image.selectFile(f, description.value)
  if (desc) description.value = description.value ? `${description.value}\n\n${desc}` : desc
  e.target.value = ''
}

const submit = async () => {
  if (!description.value.trim()) return
  isLoading.value = true
  error.value = ''
  try {
    const eatenAt = new Date(dateTime.value).toISOString()
    const payload = { description: description.value, eaten_at: eatenAt }
    if (image.s3Key) payload.image_s3_key = image.s3Key
    const start = await submitMealForAnalysis(payload)
    const { meal_id, job_id } = start.data

    const pending = {
      id: meal_id, meal_description: description.value, eaten_at: eatenAt,
      status: 'pending', nutrition: null, image_url: image.previewUrl || null,
    }
    emit('submitted', pending)
    emit('close')

    const result = await waitForMealAnalysis(job_id)
    emit('analyzed', { id: meal_id, ...result.data })
  } catch (e) {
    error.value = e.message || 'Something went wrong. Please try again.'
  } finally {
    isLoading.value = false
  }
}
</script>

<template>
  <div class="backdrop" @click.self="$emit('close')">
    <div class="sheet">
      <div class="grip"></div>
      <h2 class="title">Log a meal</h2>

      <div class="photo">
        <BaseButton v-if="!image.previewUrl" variant="ghost" @click="pickFile" :disabled="isLoading">📷 Add photo</BaseButton>
        <div v-else class="preview">
          <img :src="image.previewUrl" alt="meal photo" />
          <button class="remove" @click="image.reset()" :disabled="isLoading">✕</button>
          <div v-if="image.stage === 'uploading'" class="stage">Uploading…</div>
          <div v-else-if="image.stage === 'describing'" class="stage">Looking at your photo…</div>
        </div>
        <input ref="fileInput" type="file" accept="image/jpeg,image/png,image/webp" hidden @change="onFile" />
      </div>

      <label class="label">What did you eat?</label>
      <textarea v-model="description" class="textarea" rows="4" :disabled="isLoading"
                placeholder="e.g., Grilled chicken with broccoli and quinoa, medium portion"></textarea>

      <label class="label">When?</label>
      <input v-model="dateTime" type="datetime-local" class="input" :disabled="isLoading" />

      <p v-if="error" class="error">⚠️ {{ error }}</p>

      <BaseButton variant="primary" block :disabled="isLoading || !description.trim() || image.stage === 'uploading' || image.stage === 'describing'" @click="submit">
        {{ isLoading ? 'Analyzing…' : '🔍 Analyze nutrition' }}
      </BaseButton>
    </div>
  </div>
</template>

<style scoped>
.backdrop { position: fixed; inset: 0; background: rgba(0,0,0,0.35); display: flex; align-items: flex-end; z-index: 50; }
.sheet { background: var(--surface); width: 100%; max-width: var(--maxw); margin: 0 auto; border-radius: var(--r-lg) var(--r-lg) 0 0; padding: var(--sp-4) var(--sp-4) var(--sp-8); max-height: 92dvh; overflow-y: auto; }
.grip { width: 40px; height: 4px; border-radius: var(--r-pill); background: var(--border); margin: 0 auto var(--sp-4); }
.title { font-size: var(--fs-lg); font-weight: 800; margin-bottom: var(--sp-4); }
.photo { margin-bottom: var(--sp-4); }
.preview { position: relative; width: 100%; border-radius: var(--r-md); overflow: hidden; }
.preview img { width: 100%; display: block; }
.remove { position: absolute; top: var(--sp-2); right: var(--sp-2); background: rgba(0,0,0,0.5); color: #fff; border: none; border-radius: 50%; width: 28px; height: 28px; }
.stage { position: absolute; bottom: 0; left: 0; right: 0; background: rgba(0,0,0,0.55); color: #fff; font-size: var(--fs-sm); padding: var(--sp-2); text-align: center; }
.label { display: block; font-size: var(--fs-sm); font-weight: 600; color: var(--text-muted); margin: var(--sp-3) 0 var(--sp-2); }
.textarea, .input { width: 100%; border: 1px solid var(--border); border-radius: var(--r-md); padding: var(--sp-3); font-size: var(--fs-md); background: var(--bg); color: var(--text); }
.textarea:focus, .input:focus { outline: none; border-color: var(--accent); }
.error { color: var(--error); font-size: var(--fs-sm); margin: var(--sp-3) 0; }
</style>
```

- [ ] **Step 2: Wire LogSheet into App.vue**

In `ui/src/App.vue`:
- Import: `import LogSheet from './components/LogSheet.vue'`
- Replace the placeholder `sheet-backdrop` block with:
```vue
    <LogSheet
      v-if="showLog"
      @close="showLog = false"
      @submitted="handleMealSubmitted"
      @analyzed="handleMealAnalyzed"
    />
```
- The `.sheet-backdrop`/`.sheet` styles in `App.vue` are now unused — delete them.

- [ ] **Step 3: Test + build**

Run (from `ui/`): `npm run test` → PASS. `npm run build` → succeeds.

- [ ] **Step 4: Manual check (against the dev backend)**

Start the dev stack per CLAUDE.md (`../infra` docker compose) or point `VITE_API_URL` at staging. `npm run dev`: tap ＋, add a description, submit. Confirm the sheet closes, a pending card appears on Today, and it flips to completed with nutrition after polling.

- [ ] **Step 5: Commit**

```bash
git add ui/src/components/LogSheet.vue ui/src/App.vue
git commit -m "feat(ui): meal logging as a bottom-sheet modal from the + button"
```

---

# Stage 3 — History

## Task 9: WeekStrip

A horizontal, swipeable 7-day strip showing per-day calories; emits the selected date. Port the day-bucketing math from `WeeklyDashboard.vue` (read it for the grouping approach).

**Files:**
- Create: `ui/src/components/WeekStrip.vue`

- [ ] **Step 1: Create WeekStrip**

Create `ui/src/components/WeekStrip.vue`:

```vue
<script setup>
import { computed } from 'vue'
import { sumNutrition } from '../utils/nutrition.js'

const props = defineProps({
  meals: { type: Array, default: () => [] },
  selected: { type: String, default: '' }, // YYYY-MM-DD
})
defineEmits(['select'])

const dayKey = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`

const days = computed(() => {
  const out = []
  const today = new Date()
  for (let i = 6; i >= 0; i--) {
    const d = new Date(today)
    d.setDate(today.getDate() - i)
    const key = dayKey(d)
    const dayMeals = props.meals.filter(
      (m) => m.status === 'completed' && m.eaten_at && dayKey(new Date(m.eaten_at)) === key
    )
    out.push({
      key,
      name: d.toLocaleDateString([], { weekday: 'short' }),
      date: d.getDate(),
      calories: Math.round(sumNutrition(dayMeals).calories),
    })
  }
  return out
})
</script>

<template>
  <div class="strip">
    <button
      v-for="d in days" :key="d.key"
      class="day" :class="{ on: selected === d.key }"
      @click="$emit('select', d.key)"
    >
      <span class="name">{{ d.name }}</span>
      <span class="num">{{ d.date }}</span>
      <span class="cal">{{ d.calories }}</span>
    </button>
  </div>
</template>

<style scoped>
.strip { display: flex; gap: var(--sp-2); overflow-x: auto; padding-bottom: var(--sp-2); -webkit-overflow-scrolling: touch; }
.day { flex: 0 0 auto; width: 60px; background: var(--surface); border: 1px solid var(--border); border-radius: var(--r-md); padding: var(--sp-2); display: flex; flex-direction: column; align-items: center; gap: 2px; }
.day.on { border-color: var(--accent); background: var(--surface-2); }
.name { font-size: 11px; color: var(--text-muted); }
.num { font-size: var(--fs-md); font-weight: 700; color: var(--text); }
.cal { font-size: 11px; color: var(--accent); font-weight: 700; }
</style>
```

- [ ] **Step 2: Build + commit**

Run (from `ui/`): `npm run build` → succeeds.
```bash
git add ui/src/components/WeekStrip.vue
git commit -m "feat(ui): swipeable week strip with per-day calories"
```

---

## Task 10: HistoryView (replaces the table)

**Files:**
- Create: `ui/src/views/HistoryView.vue`
- Modify: `ui/src/App.vue`

- [ ] **Step 1: Create HistoryView**

Create `ui/src/views/HistoryView.vue`. Defaults the selected day to today; lists that day's meals as `MealCard`s with a daily totals header.

```vue
<script setup>
import { ref, computed } from 'vue'
import WeekStrip from '../components/WeekStrip.vue'
import MealCard from '../components/MealCard.vue'
import { sumNutrition } from '../utils/nutrition.js'

const props = defineProps({ meals: { type: Array, default: () => [] } })
defineEmits(['delete', 'retry'])

const dayKey = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
const selected = ref(dayKey(new Date()))

const dayMeals = computed(() =>
  props.meals
    .filter((m) => m.eaten_at && dayKey(new Date(m.eaten_at)) === selected.value)
    .sort((a, b) => new Date(b.eaten_at) - new Date(a.eaten_at))
)
const totals = computed(() => sumNutrition(dayMeals.value.filter((m) => m.status === 'completed')))
const heading = computed(() => {
  const [y, mo, d] = selected.value.split('-').map(Number)
  return new Date(y, mo - 1, d).toLocaleDateString([], { weekday: 'long', month: 'short', day: 'numeric' })
})
</script>

<template>
  <section class="view">
    <h1 class="view-title">History</h1>
    <WeekStrip :meals="meals" :selected="selected" @select="selected = $event" />

    <div class="day-head">
      <h2>{{ heading }}</h2>
      <span class="total">{{ Math.round(totals.calories) }} cal</span>
    </div>

    <div v-if="dayMeals.length" class="meal-list">
      <MealCard v-for="m in dayMeals" :key="m.id" :meal="m"
                @delete="$emit('delete', $event)" @retry="$emit('retry', $event)" />
    </div>
    <p v-else class="empty">No meals logged this day.</p>
  </section>
</template>

<style scoped>
.view-title { font-size: var(--fs-2xl); font-weight: 800; margin-bottom: var(--sp-4); }
.day-head { display: flex; justify-content: space-between; align-items: baseline; margin: var(--sp-6) 0 var(--sp-3); }
.day-head h2 { font-size: var(--fs-lg); font-weight: 700; }
.total { font-size: var(--fs-md); font-weight: 800; color: var(--accent); }
.meal-list { display: flex; flex-direction: column; gap: var(--sp-3); }
.empty { color: var(--text-muted); padding: var(--sp-6) 0; }
</style>
```

- [ ] **Step 2: Wire into App.vue**

In `ui/src/App.vue`: import `HistoryView` and replace the `history` placeholder section:
```vue
      <HistoryView
        v-else-if="activeTab === 'history'"
        :meals="meals"
        @delete="handleMealDeleted"
        @retry="() => {}"
      />
```

- [ ] **Step 3: Test + build + manual**

`npm run test` → PASS. `npm run build` → succeeds. `npm run dev`: History tab shows the week strip; tapping days changes the list; no `<table>` anywhere.

- [ ] **Step 4: Commit**

```bash
git add ui/src/views/HistoryView.vue ui/src/App.vue
git commit -m "feat(ui): card-based History view with week strip, replacing the table"
```

---

# Stage 4 — Insights, Goals, and backend targets

## Task 11: Migration + Go models for goal targets

**Files:**
- Create: `server/migrations/0005_add_goal_targets.sql`
- Modify: `server/models/models.go`

- [ ] **Step 1: Create the migration**

Create `server/migrations/0005_add_goal_targets.sql`:

```sql
-- Migration: 0005_add_goal_targets
-- Description: Add optional numeric daily nutrition targets to users.

ALTER TABLE users ADD COLUMN IF NOT EXISTS target_calories  INTEGER;
ALTER TABLE users ADD COLUMN IF NOT EXISTS target_protein_g INTEGER;
ALTER TABLE users ADD COLUMN IF NOT EXISTS target_carbs_g   INTEGER;
ALTER TABLE users ADD COLUMN IF NOT EXISTS target_fat_g     INTEGER;
```

- [ ] **Step 2: Add the GoalTargets model and extend goals req/resp**

In `server/models/models.go`, replace the existing `GoalsRequest` / `GoalsResponse` blocks (currently lines ~118-126) with:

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

- [ ] **Step 3: Verify it compiles**

Run (from `server/`): `go build ./...`
Expected: succeeds.

- [ ] **Step 4: Commit**

```bash
git add server/migrations/0005_add_goal_targets.sql server/models/models.go
git commit -m "feat(server): add goal-target columns and models"
```

---

## Task 12: UsersStore target read/write (integration-tested)

Follows the existing positional-param pattern in `users.go` (see named-args note at top). The integration test mirrors `internal/db/meals_test.go` (build tag `integrationTest`, real Postgres via `TEST_DATABASE_URL`).

**Files:**
- Modify: `server/internal/db/users.go`
- Create: `server/internal/db/users_targets_test.go`

- [ ] **Step 1: Write the failing integration test**

Create `server/internal/db/users_targets_test.go`:

```go
//go:build integrationTest

package db_test

import (
	"testing"

	"github.com/mr_mattr/nutrits/server/internal/db"
	"github.com/mr_mattr/nutrits/server/models"
)

func intp(v int) *int { return &v }

func TestUsersStore_GoalTargetsRoundTrip(t *testing.T) {
	sqlDB := newTestDB(t)
	userID := createTestUser(t, sqlDB)
	store := db.NewUsersStore(sqlDB)

	// Unset targets come back as all-nil.
	got, err := store.GetGoalTargets(userID)
	if err != nil {
		t.Fatalf("GetGoalTargets (unset): %v", err)
	}
	if got.Calories != nil || got.ProteinG != nil || got.CarbsG != nil || got.FatG != nil {
		t.Fatalf("expected all-nil targets, got %+v", got)
	}

	// Update and read back.
	want := &models.GoalTargets{Calories: intp(2000), ProteinG: intp(150), CarbsG: intp(220), FatG: intp(60)}
	if err := store.UpdateGoalTargets(userID, want); err != nil {
		t.Fatalf("UpdateGoalTargets: %v", err)
	}
	got, err = store.GetGoalTargets(userID)
	if err != nil {
		t.Fatalf("GetGoalTargets: %v", err)
	}
	if got.Calories == nil || *got.Calories != 2000 || got.ProteinG == nil || *got.ProteinG != 150 ||
		got.CarbsG == nil || *got.CarbsG != 220 || got.FatG == nil || *got.FatG != 60 {
		t.Fatalf("round-trip mismatch: got %+v", got)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails to compile/run**

Run (from `server/`): `go test -tags integrationTest ./internal/db/ -run TestUsersStore_GoalTargets`
Expected: FAIL — `store.GetGoalTargets` / `UpdateGoalTargets` undefined.

- [ ] **Step 3: Implement the store methods**

In `server/internal/db/users.go`, add (after the existing `UpdateGoals` method). Map `sql.NullInt64` ↔ `*int`:

```go
// GetGoalTargets returns the user's optional numeric targets; nil fields when unset.
func (s *UsersStore) GetGoalTargets(userID int) (*models.GoalTargets, error) {
	var cal, pro, carb, fat sql.NullInt64
	err := s.db.QueryRow(
		`SELECT target_calories, target_protein_g, target_carbs_g, target_fat_g
		 FROM users WHERE id = $1`,
		userID,
	).Scan(&cal, &pro, &carb, &fat)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, sql.ErrNoRows
		}
		return nil, fmt.Errorf("failed to get goal targets: %w", err)
	}
	return &models.GoalTargets{
		Calories: nullInt64ToIntPtr(cal),
		ProteinG: nullInt64ToIntPtr(pro),
		CarbsG:   nullInt64ToIntPtr(carb),
		FatG:     nullInt64ToIntPtr(fat),
	}, nil
}

// UpdateGoalTargets writes the user's numeric targets. Nil fields are stored as NULL.
func (s *UsersStore) UpdateGoalTargets(userID int, t *models.GoalTargets) error {
	if t == nil {
		t = &models.GoalTargets{}
	}
	result, err := s.db.Exec(
		`UPDATE users
		 SET target_calories = $1, target_protein_g = $2, target_carbs_g = $3, target_fat_g = $4,
		     updated_at = CURRENT_TIMESTAMP
		 WHERE id = $5`,
		intPtrToNullInt64(t.Calories),
		intPtrToNullInt64(t.ProteinG),
		intPtrToNullInt64(t.CarbsG),
		intPtrToNullInt64(t.FatG),
		userID,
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

func nullInt64ToIntPtr(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}

func intPtrToNullInt64(p *int) sql.NullInt64 {
	if p == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(*p), Valid: true}
}
```

- [ ] **Step 4: Run the test (requires a test DB)**

Apply migrations to your test DB first, then run (from `server/`):
`go test -tags integrationTest ./internal/db/ -run TestUsersStore_GoalTargets`
Expected: PASS when `TEST_DATABASE_URL` is set (the test self-skips if unset — confirm it does not skip in CI where the DB exists).

Also run the standard build/vet: `go build ./...` → succeeds.

- [ ] **Step 5: Commit**

```bash
git add server/internal/db/users.go server/internal/db/users_targets_test.go
git commit -m "feat(server): read/write user goal targets in UsersStore"
```

---

## Task 13: Goals handler round-trips + validates targets (TDD on the validator)

The handler validation is extracted into a pure function so it's unit-testable without a DB.

**Files:**
- Modify: `server/internal/handlers/goals.go`
- Create: `server/internal/handlers/goals_validate_test.go`

- [ ] **Step 1: Write the failing validator test**

Create `server/internal/handlers/goals_validate_test.go`:

```go
package handlers

import (
	"testing"

	"github.com/mr_mattr/nutrits/server/models"
)

func ip(v int) *int { return &v }

func TestValidateTargets(t *testing.T) {
	cases := []struct {
		name    string
		in      *models.GoalTargets
		wantErr bool
	}{
		{"nil is allowed", nil, false},
		{"all nil fields allowed", &models.GoalTargets{}, false},
		{"reasonable values", &models.GoalTargets{Calories: ip(2000), ProteinG: ip(150), CarbsG: ip(220), FatG: ip(60)}, false},
		{"negative rejected", &models.GoalTargets{Calories: ip(-1)}, true},
		{"absurdly large rejected", &models.GoalTargets{Calories: ip(100000)}, true},
		{"macro over cap rejected", &models.GoalTargets{ProteinG: ip(5000)}, true},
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

- [ ] **Step 2: Run the test to verify it fails**

Run (from `server/`): `go test ./internal/handlers/ -run TestValidateTargets`
Expected: FAIL — `validateTargets` undefined.

- [ ] **Step 3: Implement validator + wire the handler**

In `server/internal/handlers/goals.go`:

Add the validator and bounds near the top (after the `maxGoalsLength` const):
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
Add `"fmt"` to the import block if not already present.

In `GetGoals`, after fetching `goals`, also fetch targets and include them:
```go
	targets, err := h.usersStore.GetGoalTargets(userID)
	if err != nil && err != sql.ErrNoRows {
		logger.Error("Failed to get goal targets", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to retrieve goals")
		return
	}
	JSON(w, http.StatusOK, models.GoalsResponse{Goals: goals, Targets: targets})
```
(Replace the existing single-arg `JSON(... GoalsResponse{Goals: goals})` line.)

In `UpdateGoals`, after the `maxGoalsLength` check, validate + persist targets before responding:
```go
	if err := validateTargets(req.Targets); err != nil {
		logger.Warn("Invalid goal targets", "error", err)
		Error(w, http.StatusBadRequest, "Targets must be non-negative and within range")
		return
	}
```
Then after the existing `UpdateGoals` success, add:
```go
	if req.Targets != nil {
		if err := h.usersStore.UpdateGoalTargets(userID, req.Targets); err != nil {
			logger.Error("Failed to update goal targets", "error", err)
			Error(w, http.StatusInternalServerError, "Failed to update goals")
			return
		}
	}
```
And change the final response to echo targets:
```go
	JSON(w, http.StatusOK, models.GoalsResponse{Goals: req.Goals, Targets: req.Targets})
```

- [ ] **Step 4: Run tests + build**

Run (from `server/`): `go test ./internal/handlers/ -run TestValidateTargets` → PASS.
`go build ./...` → succeeds.

- [ ] **Step 5: Commit**

```bash
git add server/internal/handlers/goals.go server/internal/handlers/goals_validate_test.go
git commit -m "feat(server): round-trip and validate goal targets in goals handler"
```

---

## Task 14: Frontend goals API + composable targets (TDD)

**Files:**
- Modify: `ui/src/services/api.js`
- Modify: `ui/src/composables/useUserGoals.js`
- Create: `ui/src/composables/useUserGoals.test.js`

- [ ] **Step 1: Extend the API client**

In `ui/src/services/api.js`, change `updateUserGoals` to accept optional targets and keep backward compatibility:
```js
/**
 * Update user's nutrition goals and optional numeric targets.
 * @param {string} goals
 * @param {object|null} targets - { calories, protein_g, carbs_g, fat_g } or null
 */
export const updateUserGoals = (goals, targets = null) => {
  const body = { goals }
  if (targets) body.targets = targets
  return api.put('/user/goals', body)
}
```
(`getUserGoals` is unchanged — it already returns the whole body, which now includes `targets`.)

- [ ] **Step 2: Write the failing composable test**

Create `ui/src/composables/useUserGoals.test.js`:

```js
import { describe, it, expect, vi, beforeEach } from 'vitest'

vi.mock('../services/api', () => ({
  getUserGoals: vi.fn(),
  updateUserGoals: vi.fn(),
}))

import { getUserGoals, updateUserGoals } from '../services/api'
import { useUserGoals } from './useUserGoals.js'

describe('useUserGoals targets', () => {
  beforeEach(() => vi.clearAllMocks())

  it('loads goals text and targets', async () => {
    getUserGoals.mockResolvedValue({ data: { goals: 'lean bulk', targets: { calories: 2000, protein_g: 150, carbs_g: 220, fat_g: 60 } } })
    const { goals, targets, loadGoals } = useUserGoals()
    await loadGoals()
    expect(goals.value).toBe('lean bulk')
    expect(targets.value).toEqual({ calories: 2000, protein_g: 150, carbs_g: 220, fat_g: 60 })
  })

  it('defaults targets to null when absent', async () => {
    getUserGoals.mockResolvedValue({ data: { goals: 'x' } })
    const { targets, loadGoals } = useUserGoals()
    await loadGoals()
    expect(targets.value).toBeNull()
  })

  it('saves goals and targets together', async () => {
    updateUserGoals.mockResolvedValue({ data: { goals: 'x', targets: { calories: 1800 } } })
    const { saveGoals } = useUserGoals()
    await saveGoals('x', { calories: 1800 })
    expect(updateUserGoals).toHaveBeenCalledWith('x', { calories: 1800 })
  })
})
```

- [ ] **Step 3: Run the test to verify it fails**

Run (from `ui/`): `npm run test -- useUserGoals`
Expected: FAIL — composable does not expose `targets`.

- [ ] **Step 4: Extend the composable**

In `ui/src/composables/useUserGoals.js`:
- Add `const targets = ref(null)` alongside `goals`.
- In `loadGoals`, after setting `goals.value`, add: `targets.value = response.data?.targets || null`.
- Change `saveGoals` to `async (newGoals, newTargets = null) => { ... }`, call `updateUserGoals(newGoals, newTargets)`, and after success add: `targets.value = response.data?.targets ?? newTargets ?? null`.
- Add `targets` to the returned object.

- [ ] **Step 5: Run tests to verify they pass**

Run (from `ui/`): `npm run test -- useUserGoals`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add ui/src/services/api.js ui/src/composables/useUserGoals.js ui/src/composables/useUserGoals.test.js
git commit -m "feat(ui): goal targets support in API client and useUserGoals"
```

---

## Task 15: GoalsView

**Files:**
- Create: `ui/src/views/GoalsView.vue`
- Modify: `ui/src/App.vue`

- [ ] **Step 1: Create GoalsView**

Create `ui/src/views/GoalsView.vue`:

```vue
<script setup>
import { ref, watch, onMounted } from 'vue'
import BaseButton from '../components/base/BaseButton.vue'
import { useUserGoals } from '../composables/useUserGoals.js'
import { useAuth } from '../stores/auth'

defineEmits(['targets-updated'])
const emit = __emit

const { goals, targets, loading, saving, error, loadGoals, saveGoals } = useUserGoals()
const { logout } = useAuth()

const text = ref('')
const form = ref({ calories: '', protein_g: '', carbs_g: '', fat_g: '' })
const savedMsg = ref('')

const toForm = (t) => ({
  calories: t?.calories ?? '', protein_g: t?.protein_g ?? '',
  carbs_g: t?.carbs_g ?? '', fat_g: t?.fat_g ?? '',
})
const toTargets = (f) => {
  const num = (v) => (v === '' || v === null ? null : Number(v))
  return { calories: num(f.calories), protein_g: num(f.protein_g), carbs_g: num(f.carbs_g), fat_g: num(f.fat_g) }
}

onMounted(async () => {
  await loadGoals()
  text.value = goals.value
  form.value = toForm(targets.value)
})
watch(goals, (g) => { text.value = g })
watch(targets, (t) => { form.value = toForm(t) })

const save = async () => {
  savedMsg.value = ''
  const t = toTargets(form.value)
  await saveGoals(text.value, t)
  savedMsg.value = 'Saved'
  emit('targets-updated', targets.value)
}
</script>

<template>
  <section class="view">
    <h1 class="view-title">Goals</h1>

    <h2 class="section-label">Daily targets</h2>
    <div class="grid">
      <label class="field"><span>Calories</span><input type="number" min="0" v-model="form.calories" placeholder="2000" /></label>
      <label class="field"><span>Protein (g)</span><input type="number" min="0" v-model="form.protein_g" placeholder="150" /></label>
      <label class="field"><span>Carbs (g)</span><input type="number" min="0" v-model="form.carbs_g" placeholder="220" /></label>
      <label class="field"><span>Fat (g)</span><input type="number" min="0" v-model="form.fat_g" placeholder="60" /></label>
    </div>

    <h2 class="section-label">Notes &amp; priorities</h2>
    <textarea v-model="text" rows="5" class="textarea" maxlength="2000"
              placeholder="e.g., Losing weight while keeping protein high; mild dairy intolerance."></textarea>

    <p v-if="error" class="error">{{ error }}</p>

    <div class="actions">
      <BaseButton variant="primary" :disabled="saving || loading" @click="save">
        {{ saving ? 'Saving…' : 'Save' }}
      </BaseButton>
      <span v-if="savedMsg" class="saved">{{ savedMsg }}</span>
    </div>

    <button class="signout" @click="logout">Sign out</button>
  </section>
</template>

<style scoped>
.view-title { font-size: var(--fs-2xl); font-weight: 800; margin-bottom: var(--sp-4); }
.section-label { font-size: var(--fs-xs); text-transform: uppercase; letter-spacing: 0.06em; color: var(--text-muted); font-weight: 700; margin: var(--sp-4) 0 var(--sp-3); }
.grid { display: grid; grid-template-columns: 1fr 1fr; gap: var(--sp-3); }
.field { display: flex; flex-direction: column; gap: var(--sp-1); font-size: var(--fs-sm); color: var(--text-muted); }
.field input { border: 1px solid var(--border); border-radius: var(--r-md); padding: var(--sp-3); font-size: var(--fs-md); background: var(--surface); color: var(--text); }
.field input:focus { outline: none; border-color: var(--accent); }
.textarea { width: 100%; border: 1px solid var(--border); border-radius: var(--r-md); padding: var(--sp-3); font-size: var(--fs-md); background: var(--surface); color: var(--text); }
.textarea:focus { outline: none; border-color: var(--accent); }
.error { color: var(--error); font-size: var(--fs-sm); margin-top: var(--sp-3); }
.actions { display: flex; align-items: center; gap: var(--sp-4); margin-top: var(--sp-4); }
.saved { color: var(--success); font-size: var(--fs-sm); }
.signout { margin-top: var(--sp-8); background: none; border: none; color: var(--error); font-weight: 600; }
</style>
```

> Note on `__emit`: `<script setup>` exposes the emit function only via the return of `defineEmits`. Replace the two lines `defineEmits(['targets-updated'])` / `const emit = __emit` with a single line: `const emit = defineEmits(['targets-updated'])`. (Written out here so there's no ambiguity — use exactly `const emit = defineEmits(['targets-updated'])`.)

- [ ] **Step 2: Wire into App.vue and lift targets to the shell**

In `ui/src/App.vue`:
- Add state: `const targets = ref(null)`.
- Import `GoalsView`.
- Replace the `goals` placeholder section:
```vue
      <GoalsView
        v-else-if="activeTab === 'goals'"
        @targets-updated="targets = $event"
      />
```
- Change the `TodayView` binding `:targets="null"` → `:targets="targets"`.
- On mount, load targets so Today reflects them immediately: import `getUserGoals` from `services/api` and in the `if (isAuthenticated.value)` branch of `onMounted`, after `loadMealHistory()`, add:
```js
    try {
      const { data } = await getUserGoals()
      targets.value = data?.targets || null
    } catch (_) { /* non-fatal */ }
```

- [ ] **Step 3: Test + build + manual**

`npm run test` → PASS. `npm run build` → succeeds. `npm run dev`: Goals tab edits targets + notes, Save persists; returning to Today shows the ring/bars now filling toward the targets. Sign out works.

- [ ] **Step 4: Commit**

```bash
git add ui/src/views/GoalsView.vue ui/src/App.vue
git commit -m "feat(ui): Goals view with numeric targets, notes, and sign out"
```

---

## Task 16: InsightsView (restyled chat)

**Files:**
- Create: `ui/src/views/InsightsView.vue`
- Modify: `ui/src/App.vue`

- [ ] **Step 1: Create InsightsView**

Create `ui/src/views/InsightsView.vue`, reusing the existing chat flow from `useMealChat` (read `ui/src/composables/useMealChat.js` for its exact API; it wraps `chatMealHistory`). Render question box + latest answer.

```vue
<script setup>
import { ref } from 'vue'
import BaseButton from '../components/base/BaseButton.vue'
import { chatMealHistory } from '../services/api'

const question = ref('')
const lastQuestion = ref('')
const answer = ref('')
const isLoading = ref(false)
const error = ref('')

const ask = async () => {
  if (!question.value.trim()) return
  isLoading.value = true
  error.value = ''
  lastQuestion.value = question.value
  try {
    const { data } = await chatMealHistory({ question: question.value })
    answer.value = data.response ?? ''
    question.value = ''
  } catch (e) {
    error.value = e.message || 'Could not get an answer. Please try again.'
  } finally {
    isLoading.value = false
  }
}
</script>

<template>
  <section class="view">
    <h1 class="view-title">Insights</h1>
    <p class="sub">Ask about your eating patterns.</p>

    <textarea v-model="question" rows="3" class="textarea" :disabled="isLoading"
              placeholder="e.g., How has my protein intake been this week?"></textarea>
    <BaseButton variant="primary" block :disabled="isLoading || !question.trim()" @click="ask">
      {{ isLoading ? 'Thinking…' : 'Ask' }}
    </BaseButton>

    <p v-if="error" class="error">⚠️ {{ error }}</p>

    <div v-if="answer" class="answer">
      <p class="q">{{ lastQuestion }}</p>
      <p class="a">{{ answer }}</p>
    </div>
  </section>
</template>

<style scoped>
.view-title { font-size: var(--fs-2xl); font-weight: 800; margin-bottom: var(--sp-2); }
.sub { color: var(--text-muted); margin-bottom: var(--sp-4); }
.textarea { width: 100%; border: 1px solid var(--border); border-radius: var(--r-md); padding: var(--sp-3); font-size: var(--fs-md); background: var(--surface); color: var(--text); margin-bottom: var(--sp-3); }
.textarea:focus { outline: none; border-color: var(--accent); }
.error { color: var(--error); font-size: var(--fs-sm); margin-top: var(--sp-3); }
.answer { margin-top: var(--sp-6); }
.answer .q { font-weight: 700; margin-bottom: var(--sp-2); }
.answer .a { background: var(--surface); border-radius: var(--r-md); box-shadow: var(--shadow-sm); padding: var(--sp-4); white-space: pre-wrap; }
</style>
```

> The chat endpoint returns its answer in the `response` field (confirmed in `server/internal/handlers/chat.go` and `useMealChat.js`).

- [ ] **Step 2: Wire into App.vue**

Import `InsightsView`; replace the `insights` placeholder section:
```vue
      <InsightsView v-else-if="activeTab === 'insights'" />
```

- [ ] **Step 3: Test + build + manual**

`npm run test` → PASS. `npm run build` → succeeds. `npm run dev`: Insights tab returns an answer for a question.

- [ ] **Step 4: Commit**

```bash
git add ui/src/views/InsightsView.vue ui/src/App.vue
git commit -m "feat(ui): restyled Insights chat view"
```

---

## Task 17: Include numeric targets in the AI meal prompt

**Files:**
- Modify: `server/internal/async/processor.go`

- [ ] **Step 1: Fetch + format targets alongside goals**

In `server/internal/async/processor.go`, near the existing goals fetch (~line 62), after building `goalsContext`, also fetch targets and append a line when present:
```go
	targets, terr := p.usersStore.GetGoalTargets(event.UserID)
	if terr != nil {
		logger.Warn("Failed to fetch goal targets, continuing without them", "error", terr)
	} else if targets != nil {
		var parts []string
		if targets.Calories != nil {
			parts = append(parts, fmt.Sprintf("%d kcal/day", *targets.Calories))
		}
		if targets.ProteinG != nil {
			parts = append(parts, fmt.Sprintf("%dg protein", *targets.ProteinG))
		}
		if targets.CarbsG != nil {
			parts = append(parts, fmt.Sprintf("%dg carbs", *targets.CarbsG))
		}
		if targets.FatG != nil {
			parts = append(parts, fmt.Sprintf("%dg fat", *targets.FatG))
		}
		if len(parts) > 0 {
			goalsContext += fmt.Sprintf("\nDaily targets: %s.\n", strings.Join(parts, ", "))
		}
	}
```
Ensure `"strings"` is imported.

- [ ] **Step 2: Build + existing tests**

Run (from `server/`): `go build ./...` → succeeds. `go test ./...` → existing unit tests PASS.

- [ ] **Step 3: Commit**

```bash
git add server/internal/async/processor.go
git commit -m "feat(server): include numeric goal targets in the meal-analysis prompt"
```

---

## Task 18: Remove dead components + full verification

Delete the now-unused old components and run the full suite.

**Files:**
- Delete: `ui/src/components/MealForm.vue`, `MealHistory.vue`, `MealHistoryChat.vue`, `WeeklyDashboard.vue`, `UserGoals.vue`

- [ ] **Step 1: Confirm nothing imports the old components**

Run (from `ui/`): `grep -rn "MealForm\|MealHistory\|MealHistoryChat\|WeeklyDashboard\|UserGoals" src --include=*.vue --include=*.js`
Expected: no matches outside the files being deleted (and their own tests, if any). If any remain, fix the import before deleting.

- [ ] **Step 2: Delete the files**

```bash
git rm ui/src/components/MealForm.vue ui/src/components/MealHistory.vue ui/src/components/MealHistoryChat.vue ui/src/components/WeeklyDashboard.vue ui/src/components/UserGoals.vue
```

- [ ] **Step 3: Full frontend verification**

Run (from `ui/`):
- `npm run lint` → no errors (CLAUDE.md: use the all-lint option; this script lints all `.vue/.js`).
- `npm run test` → all PASS.
- `npm run build` → succeeds.

- [ ] **Step 4: Full backend verification**

Run (from `server/`):
- `go build ./...` → succeeds.
- `go test ./...` → unit tests PASS.
- `go vet ./...` → clean.

- [ ] **Step 5: Manual end-to-end on a mobile viewport**

`npm run dev` against the dev/staging API. Verify the full loop: log in → Today (ring vs targets) → ＋ log a meal (pending → completed) → History (week strip + cards) → Insights (ask) → Goals (edit targets, save, reflected on Today) → sign out. Confirm the bottom nav never overlaps content and the ＋ is reachable on every tab.

- [ ] **Step 6: Commit**

```bash
git commit -m "chore(ui): remove legacy single-scroll components after redesign"
```

---

## Self-Review (completed during planning)

- **Spec coverage:** 4-tab nav + center ＋ (Tasks 6, 8); Today ring/macros/cards (Tasks 4,5,7); Log sheet (Task 8); History cards + week strip, table removed (Tasks 9,10,18); Insights restyle (Task 16); Goals numeric + free-text + sign-out (Task 15); design tokens + base components (Tasks 1,3,4,5); backend targets migration/model/store/handler (Tasks 11,12,13); client-side totals + progress math, unit-tested (Task 2); targets in AI prompt (Task 17); mobile-first layout + single breakpoint via `--maxw` centering (Tasks 1,6). All spec sections map to tasks.
- **Out of scope honored:** no router, no dark mode, no new aggregation endpoints, async pipeline/auth untouched.
- **Type consistency:** target field names are consistent everywhere — DB columns `target_calories/target_protein_g/target_carbs_g/target_fat_g`; Go `GoalTargets{Calories,ProteinG,CarbsG,FatG}` with JSON `calories/protein_g/carbs_g/fat_g`; JS targets object `{calories, protein_g, carbs_g, fat_g}`. Meal nutrition fields (`calories, protein_g, carbohydrates_g, fat_g, fiber_g, sodium_mg`) match the existing API shape used across components.
- **Open decision called out inline:** named-args vs lib/pq positional params (top note + Task 12) — a dependency choice for you to confirm. (The chat response field was verified as `response` and is no longer open.)
