# "Log again" from a past meal — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let a user open the "Log a meal" sheet with a past meal's description prefilled, via a "Log again" action on each meal card.

**Architecture:** Frontend-only. A new `log-again` event bubbles `MealCard → TodayView/HistoryView → App.vue` (mirroring the existing `retry`/`delete` events). `App.vue` stores the chosen description in a `logPrefill` ref and passes it to `LogSheet` as `initialDescription`, which seeds its description textarea. No backend change — submitting re-uses the normal `POST /analyze-meal` flow.

**Tech Stack:** Vue 3 (`<script setup>`), Vite, Vitest + `@vue/test-utils` (happy-dom).

**Spec:** `docs/superpowers/specs/2026-08-03-log-again-from-meal-design.md`

**Working directory:** All paths are relative to the repo root of the `feat/log-again` worktree (`trees/log-again/`). All `npm`/test commands run from `ui/`.

---

### Task 0: Install frontend dependencies

This worktree is freshly created and has no `node_modules`. Install once so tests can run.

- [ ] **Step 1: Install deps**

Run (from `ui/`):
```bash
npm install
```

- [ ] **Step 2: Verify the test runner works**

Run (from `ui/`):
```bash
npm test
```
Expected: the existing suite runs and passes (e.g. `App.test.js`, `api.test.js`, `useUserGoals.test.js`, `nutrients.test.js`, `nutrition.test.js`). No commit for this task.

---

### Task 1: `LogSheet` accepts an `initialDescription` prop

**Files:**
- Create: `ui/src/components/LogSheet.test.js`
- Modify: `ui/src/components/LogSheet.vue`

- [ ] **Step 1: Write the failing test**

Create `ui/src/components/LogSheet.test.js`:
```js
import { describe, it, expect, vi } from 'vitest'
import { mount } from '@vue/test-utils'

// Isolate the sheet from the network layer; submit is not exercised here.
vi.mock('../services/api', () => ({
  submitMealForAnalysis: vi.fn(),
}))

import LogSheet from './LogSheet.vue'

describe('LogSheet initialDescription', () => {
  it('seeds the description textarea from the initialDescription prop', () => {
    const wrapper = mount(LogSheet, {
      props: { initialDescription: 'Grilled chicken with broccoli' },
    })
    const textarea = wrapper.get('#log-description')
    expect(textarea.element.value).toBe('Grilled chicken with broccoli')
  })

  it('enables Analyze when prefilled and the sheet is idle', () => {
    const wrapper = mount(LogSheet, {
      props: { initialDescription: 'Grilled chicken with broccoli' },
    })
    // The primary action is the last BaseButton; it should not be disabled.
    const buttons = wrapper.findAllComponents({ name: 'BaseButton' })
    const analyze = buttons[buttons.length - 1]
    expect(analyze.props('disabled')).toBe(false)
  })

  it('defaults to an empty textarea when no prop is given', () => {
    const wrapper = mount(LogSheet)
    expect(wrapper.get('#log-description').element.value).toBe('')
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

Run (from `ui/`):
```bash
npm test -- LogSheet
```
Expected: FAIL — the first test asserts the textarea value equals the prop, but `description` currently starts as `''`, so the value is empty.

- [ ] **Step 3: Add the prop and seed the ref**

In `ui/src/components/LogSheet.vue`, replace the emit declaration and `description` initialization. Change:
```js
const emit = defineEmits(['close', 'submitted'])

const description = ref('')
```
to:
```js
const props = defineProps({
  initialDescription: { type: String, default: '' },
})
const emit = defineEmits(['close', 'submitted'])

const description = ref(props.initialDescription)
```

No other change is needed: `App` mounts `LogSheet` fresh via `v-if="showLog"`, so seeding at setup always reflects the latest prefill. `emit` is still used by `submit()`.

- [ ] **Step 4: Run test to verify it passes**

Run (from `ui/`):
```bash
npm test -- LogSheet
```
Expected: PASS (all three tests).

- [ ] **Step 5: Commit**

```bash
git add ui/src/components/LogSheet.vue ui/src/components/LogSheet.test.js
git commit -m "feat(ui): LogSheet accepts initialDescription prop"
```

---

### Task 2: `MealCard` emits `log-again` with the description

**Files:**
- Create: `ui/src/components/MealCard.test.js`
- Modify: `ui/src/components/MealCard.vue`

- [ ] **Step 1: Write the failing test**

Create `ui/src/components/MealCard.test.js`:
```js
import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import MealCard from './MealCard.vue'

const meal = {
  id: 'm1',
  meal_description: 'Grilled chicken with broccoli',
  eaten_at: '2026-08-03T12:00:00.000Z',
  status: 'completed',
  nutrition: { calories: 400 },
}

// The actions live inside the expanded details, revealed by clicking the card.
const expand = async (wrapper) => {
  await wrapper.get('.meal').trigger('click')
}

describe('MealCard log-again', () => {
  it('emits log-again with the meal description when "Log again" is clicked', async () => {
    const wrapper = mount(MealCard, { props: { meal } })
    await expand(wrapper)

    const logAgain = wrapper.findAll('button').find((b) => b.text() === 'Log again')
    expect(logAgain).toBeTruthy()
    await logAgain.trigger('click')

    expect(wrapper.emitted('log-again')).toBeTruthy()
    expect(wrapper.emitted('log-again')[0]).toEqual(['Grilled chicken with broccoli'])
  })

  it('offers "Log again" even for a failed meal', async () => {
    const failed = { ...meal, status: 'failed', error_message: 'boom' }
    const wrapper = mount(MealCard, { props: { meal: failed } })
    await expand(wrapper)

    const labels = wrapper.findAll('button').map((b) => b.text())
    expect(labels).toContain('Log again')
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

Run (from `ui/`):
```bash
npm test -- MealCard
```
Expected: FAIL — there is no "Log again" button, so `logAgain` is `undefined` and `expect(logAgain).toBeTruthy()` fails.

- [ ] **Step 3: Add the emit and the button**

In `ui/src/components/MealCard.vue`, update the emits declaration. Change:
```js
defineEmits(['delete', 'retry'])
```
to:
```js
defineEmits(['delete', 'retry', 'log-again'])
```

Then in the template, add the "Log again" button as the first action in the `.actions` row. Change:
```html
      <div class="actions">
        <button v-if="isFailed" class="link" @click="$emit('retry', meal.id)">Retry</button>
        <button class="link danger" @click="$emit('delete', meal.id)">Delete</button>
      </div>
```
to:
```html
      <div class="actions">
        <button class="link" @click="$emit('log-again', meal.meal_description)">Log again</button>
        <button v-if="isFailed" class="link" @click="$emit('retry', meal.id)">Retry</button>
        <button class="link danger" @click="$emit('delete', meal.id)">Delete</button>
      </div>
```

No new CSS: the button reuses the existing `.link` class. The `.actions` container already has `@click.stop` on the parent `.details`, so clicking it won't toggle the card.

- [ ] **Step 4: Run test to verify it passes**

Run (from `ui/`):
```bash
npm test -- MealCard
```
Expected: PASS (both tests).

- [ ] **Step 5: Commit**

```bash
git add ui/src/components/MealCard.vue ui/src/components/MealCard.test.js
git commit -m "feat(ui): add 'Log again' action to MealCard"
```

---

### Task 3: `TodayView` and `HistoryView` forward `log-again`

**Files:**
- Modify: `ui/src/views/TodayView.vue`
- Modify: `ui/src/views/HistoryView.vue`
- Create: `ui/src/views/logAgainForwarding.test.js`

- [ ] **Step 1: Write the failing test**

Create `ui/src/views/logAgainForwarding.test.js`:
```js
import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import TodayView from './TodayView.vue'
import HistoryView from './HistoryView.vue'
import MealCard from '../components/MealCard.vue'

const meal = {
  id: 'm1',
  meal_description: 'Oatmeal with berries',
  // Use "today" so it survives both views' date filters.
  eaten_at: new Date().toISOString(),
  status: 'completed',
  nutrition: { calories: 300 },
}

describe('views forward log-again from MealCard', () => {
  it('TodayView re-emits log-again with the description', () => {
    const wrapper = mount(TodayView, { props: { meals: [meal], targets: null } })
    wrapper.findComponent(MealCard).vm.$emit('log-again', meal.meal_description)
    expect(wrapper.emitted('log-again')[0]).toEqual(['Oatmeal with berries'])
  })

  it('HistoryView re-emits log-again with the description', () => {
    const wrapper = mount(HistoryView, { props: { meals: [meal] } })
    wrapper.findComponent(MealCard).vm.$emit('log-again', meal.meal_description)
    expect(wrapper.emitted('log-again')[0]).toEqual(['Oatmeal with berries'])
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

Run (from `ui/`):
```bash
npm test -- logAgainForwarding
```
Expected: FAIL — neither view declares or forwards `log-again`, so `wrapper.emitted('log-again')` is `undefined` and indexing `[0]` throws.

- [ ] **Step 3: Wire `TodayView`**

In `ui/src/views/TodayView.vue`, update emits. Change:
```js
defineEmits(['log', 'delete', 'retry'])
```
to:
```js
defineEmits(['log', 'delete', 'retry', 'log-again'])
```

Then forward it on the card. Change:
```html
      <MealCard v-for="m in todayMeals" :key="m.id" :meal="m"
                @delete="$emit('delete', $event)" @retry="$emit('retry', $event)" />
```
to:
```html
      <MealCard v-for="m in todayMeals" :key="m.id" :meal="m"
                @delete="$emit('delete', $event)" @retry="$emit('retry', $event)"
                @log-again="$emit('log-again', $event)" />
```

- [ ] **Step 4: Wire `HistoryView`**

In `ui/src/views/HistoryView.vue`, update emits. Change:
```js
defineEmits(['delete', 'retry'])
```
to:
```js
defineEmits(['delete', 'retry', 'log-again'])
```

Then forward it on the card. Change:
```html
      <MealCard v-for="m in dayMeals" :key="m.id" :meal="m"
                @delete="$emit('delete', $event)" @retry="$emit('retry', $event)" />
```
to:
```html
      <MealCard v-for="m in dayMeals" :key="m.id" :meal="m"
                @delete="$emit('delete', $event)" @retry="$emit('retry', $event)"
                @log-again="$emit('log-again', $event)" />
```

- [ ] **Step 5: Run test to verify it passes**

Run (from `ui/`):
```bash
npm test -- logAgainForwarding
```
Expected: PASS (both tests).

- [ ] **Step 6: Commit**

```bash
git add ui/src/views/TodayView.vue ui/src/views/HistoryView.vue ui/src/views/logAgainForwarding.test.js
git commit -m "feat(ui): forward log-again through Today/History views"
```

---

### Task 4: `App` opens the sheet prefilled (and blank from the `+`)

**Files:**
- Modify: `ui/src/App.vue`
- Modify: `ui/src/App.test.js`

- [ ] **Step 1: Write the failing test**

Append these tests to `ui/src/App.test.js` (after the existing `describe` block, reusing the file's existing `mountAuthenticatedApp` helper and imports):
```js
describe('App.vue log-again prefill', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    api.fetchMealHistory.mockResolvedValue({ data: [] })
    api.getUserGoals.mockResolvedValue({ data: { targets: null } })
  })

  it('opens the sheet with the description when TodayView emits log-again', async () => {
    const wrapper = await mountAuthenticatedApp()

    wrapper.findComponent({ name: 'TodayView' }).vm.$emit('log-again', 'Reheated lasagna')
    await flushPromises()

    const sheet = wrapper.findComponent({ name: 'LogSheet' })
    expect(sheet.exists()).toBe(true)
    expect(sheet.props('initialDescription')).toBe('Reheated lasagna')
  })

  it('opens a blank sheet from the TabBar + after a prior prefill', async () => {
    const wrapper = await mountAuthenticatedApp()

    // First open via log-again (sets a prefill)...
    wrapper.findComponent({ name: 'TodayView' }).vm.$emit('log-again', 'Reheated lasagna')
    await flushPromises()
    // ...close it...
    wrapper.findComponent({ name: 'LogSheet' }).vm.$emit('close')
    await flushPromises()
    // ...then open via the plain + button.
    wrapper.findComponent({ name: 'TabBar' }).vm.$emit('log')
    await flushPromises()

    const sheet = wrapper.findComponent({ name: 'LogSheet' })
    expect(sheet.exists()).toBe(true)
    expect(sheet.props('initialDescription')).toBe('')
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

Run (from `ui/`):
```bash
npm test -- App
```
Expected: FAIL — `LogSheet` is stubbed and receives no `initialDescription` prop (and `log-again` isn't handled, so the sheet never opens), so `sheet.props('initialDescription')` is `undefined`, not the expected string.

- [ ] **Step 3: Add prefill state and handlers in the script**

In `ui/src/App.vue`, add the ref next to `showLog`. Change:
```js
const showLog = ref(false)
```
to:
```js
const showLog = ref(false)
const logPrefill = ref('')
```

Then add two handlers. Place them just before `const handleLoginSuccess`:
```js
const openLog = () => { logPrefill.value = ''; showLog.value = true }
const handleLogAgain = (description) => { logPrefill.value = description; showLog.value = true }
```

- [ ] **Step 4: Wire the template**

In `ui/src/App.vue`, route the `+` triggers through `openLog` and add `@log-again` to both views. Change the `TodayView` opening tag:
```html
      <TodayView
        v-if="activeTab === 'today'"
        :meals="meals"
        :targets="targets"
        @log="showLog = true"
        @delete="handleMealDeleted"
        @retry="handleMealRetry"
      />
```
to:
```html
      <TodayView
        v-if="activeTab === 'today'"
        :meals="meals"
        :targets="targets"
        @log="openLog"
        @delete="handleMealDeleted"
        @retry="handleMealRetry"
        @log-again="handleLogAgain"
      />
```

Change the `HistoryView` opening tag:
```html
      <HistoryView
        v-else-if="activeTab === 'history'"
        :meals="meals"
        @delete="handleMealDeleted"
        @retry="handleMealRetry"
      />
```
to:
```html
      <HistoryView
        v-else-if="activeTab === 'history'"
        :meals="meals"
        @delete="handleMealDeleted"
        @retry="handleMealRetry"
        @log-again="handleLogAgain"
      />
```

Change the `TabBar` to open blank:
```html
    <TabBar :active="activeTab" @navigate="activeTab = $event" @log="showLog = true" />
```
to:
```html
    <TabBar :active="activeTab" @navigate="activeTab = $event" @log="openLog" />
```

Pass the prefill into the sheet:
```html
    <LogSheet
      v-if="showLog"
      @close="showLog = false"
      @submitted="handleMealSubmitted"
    />
```
to:
```html
    <LogSheet
      v-if="showLog"
      :initial-description="logPrefill"
      @close="showLog = false"
      @submitted="handleMealSubmitted"
    />
```

- [ ] **Step 5: Run test to verify it passes**

Run (from `ui/`):
```bash
npm test -- App
```
Expected: PASS — both new tests plus the existing `handleMealSubmitted` regression tests. (The `submitPendingMeal` helper opens via `TabBar @log`, which now routes through `openLog`; behavior is unchanged.)

- [ ] **Step 6: Commit**

```bash
git add ui/src/App.vue ui/src/App.test.js
git commit -m "feat(ui): open LogSheet prefilled from 'Log again'"
```

---

### Task 5: Full verification

- [ ] **Step 1: Run the entire test suite**

Run (from `ui/`):
```bash
npm test
```
Expected: PASS — all suites green (`App`, `LogSheet`, `MealCard`, `logAgainForwarding`, and the pre-existing `api`, `useUserGoals`, `nutrients`, `nutrition`).

- [ ] **Step 2: Lint**

Run (from `ui/`):
```bash
npm run lint
```
Expected: no errors (eslint `--fix` may auto-format; re-stage/commit if it changes files).

- [ ] **Step 3: Production build sanity check**

Run (from `ui/`):
```bash
npm run build
```
Expected: build succeeds with no errors.

- [ ] **Step 4: Commit any lint fixups (only if `npm run lint` changed files)**

```bash
git add -A
git commit -m "chore(ui): lint fixups for log-again"
```

---

## Manual smoke test (optional, after automated verification)

1. `npm run dev` (from `ui/`), log in.
2. Expand a meal on Today (or History) → tap **Log again** → the sheet opens with that meal's description prefilled, time defaulting to now, no photo.
3. Edit the text, tap **Analyze nutrition** → a new pending meal appears and resolves normally.
4. Tap the `+` in the tab bar → the sheet opens **blank** (no stale prefill).
