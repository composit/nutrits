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
    getUserGoals.mockResolvedValue({ data: { goals: 'lean bulk', targets: { calories: 2000, protein_g: 150, carbohydrates_g: 220, fat_g: 60, sodium_mg: 2300 } } })
    const { goals, targets, loadGoals } = useUserGoals()
    await loadGoals()
    expect(goals.value).toBe('lean bulk')
    expect(targets.value).toEqual({ calories: 2000, protein_g: 150, carbohydrates_g: 220, fat_g: 60, sodium_mg: 2300 })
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
