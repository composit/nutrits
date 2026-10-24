import { describe, it, expect, beforeEach, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'

// Mock the api module so App's onMounted loads and the analysis poll are controllable.
vi.mock('./services/api', () => ({
  fetchMealHistory: vi.fn(() => Promise.resolve({ data: [] })),
  getUserGoals: vi.fn(() => Promise.resolve({ data: { targets: null } })),
  getMealImageUrl: vi.fn(() => Promise.resolve(null)),
  deleteMeal: vi.fn(() => Promise.resolve()),
  reanalyzeMeal: vi.fn(() => Promise.resolve({ data: {} })),
  waitForMealAnalysis: vi.fn(),
  fetchIncompleteDays: vi.fn(() => Promise.resolve({ data: { days: [] } })),
  setDayIncomplete: vi.fn(() => Promise.resolve({ data: { days: [] } })),
}))

import App from './App.vue'
import * as api from './services/api'

// Seed the real auth store (reads localStorage on loadAuth) so App renders the
// authenticated shell where LogSheet/TodayView live.
const localStorageMock = {
  store: {},
  getItem: vi.fn((k) => localStorageMock.store[k] ?? null),
  setItem: vi.fn((k, v) => { localStorageMock.store[k] = v }),
  removeItem: vi.fn((k) => { delete localStorageMock.store[k] }),
}
Object.defineProperty(globalThis, 'localStorage', { value: localStorageMock })

const mountAuthenticatedApp = async () => {
  localStorageMock.store = {
    auth_token: 'test-token',
    auth_user: JSON.stringify({ id: 'u1', email: 'a@b.c' }),
  }
  const wrapper = mount(App, {
    global: {
      stubs: {
        LoginForm: true, TabBar: true, TodayView: true, HistoryView: true,
        GoalsView: true, InsightsView: true, LogSheet: true,
      },
    },
  })
  await flushPromises() // resolve onMounted loadAuth/loadMealHistory/loadTargets
  return wrapper
}

// Open the log sheet and emit a 'submitted' pending meal carrying a job_id,
// mirroring what LogSheet.vue now emits.
const submitPendingMeal = async (wrapper, jobId = 'job-1') => {
  wrapper.findComponent({ name: 'TabBar' }).vm.$emit('log')
  await flushPromises()
  const sheet = wrapper.findComponent({ name: 'LogSheet' })
  sheet.vm.$emit('submitted', {
    id: 'meal-1', meal_description: 'eggs', eaten_at: '2026-06-25T12:00:00.000Z',
    status: 'pending', nutrition: null, image_url: null, job_id: jobId,
  })
  await flushPromises()
}

const mealsFromToday = (wrapper) =>
  wrapper.findComponent({ name: 'TodayView' }).props('meals')

describe('App.vue handleMealSubmitted (Bug 1 regression)', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    api.fetchMealHistory.mockResolvedValue({ data: [] })
    api.getUserGoals.mockResolvedValue({ data: { targets: null } })
  })

  it('transitions the pending meal to completed when analysis resolves', async () => {
    api.waitForMealAnalysis.mockResolvedValue({
      data: { nutrition: { calories: 200 } },
    })
    const wrapper = await mountAuthenticatedApp()

    await submitPendingMeal(wrapper, 'job-1')

    expect(api.waitForMealAnalysis).toHaveBeenCalledWith('job-1')
    const meals = mealsFromToday(wrapper)
    expect(meals).toHaveLength(1)
    expect(meals[0].id).toBe('meal-1')
    expect(meals[0].status).toBe('completed')
    expect(meals[0].nutrition).toEqual({ calories: 200 })
    // job_id must not leak onto the stored meal object.
    expect(meals[0].job_id).toBeUndefined()
  })

  it('marks the pending meal failed when analysis rejects', async () => {
    api.waitForMealAnalysis.mockRejectedValue(new Error('analysis blew up'))
    const wrapper = await mountAuthenticatedApp()

    await submitPendingMeal(wrapper, 'job-2')

    expect(api.waitForMealAnalysis).toHaveBeenCalledWith('job-2')
    const meals = mealsFromToday(wrapper)
    expect(meals).toHaveLength(1)
    expect(meals[0].status).toBe('failed')
    expect(meals[0].error_message).toBe('analysis blew up')
  })
})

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

describe('App.vue incomplete days', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    api.fetchMealHistory.mockResolvedValue({ data: [] })
    api.getUserGoals.mockResolvedValue({ data: { targets: null } })
    api.fetchIncompleteDays.mockResolvedValue({ data: { days: ['2026-10-20'] } })
    api.setDayIncomplete.mockResolvedValue({ data: { days: [] } })
  })

  const incompleteFromToday = (wrapper) =>
    wrapper.findComponent({ name: 'TodayView' }).props('incompleteDays')

  it('loads incomplete days on mount and passes them to TodayView', async () => {
    const wrapper = await mountAuthenticatedApp()

    expect(api.fetchIncompleteDays).toHaveBeenCalled()
    expect([...incompleteFromToday(wrapper)]).toEqual(['2026-10-20'])
  })

  it('applies a toggle optimistically and persists it', async () => {
    const wrapper = await mountAuthenticatedApp()

    wrapper.findComponent({ name: 'TodayView' }).vm.$emit('toggle-incomplete', { date: '2026-10-21', incomplete: true })
    await flushPromises()

    expect(api.setDayIncomplete).toHaveBeenCalledWith('2026-10-21', true)
    expect([...incompleteFromToday(wrapper)].sort()).toEqual(['2026-10-20', '2026-10-21'])
  })

  it('rolls back the toggle when the API call fails', async () => {
    api.setDayIncomplete.mockRejectedValue(new Error('nope'))
    const wrapper = await mountAuthenticatedApp()

    wrapper.findComponent({ name: 'TodayView' }).vm.$emit('toggle-incomplete', { date: '2026-10-20', incomplete: false })
    await flushPromises()

    expect(api.setDayIncomplete).toHaveBeenCalledWith('2026-10-20', false)
    expect([...incompleteFromToday(wrapper)]).toEqual(['2026-10-20'])
  })
})
