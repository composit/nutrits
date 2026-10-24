import { describe, it, expect } from 'vitest'
import { mealsForLocalDay, sumNutrition, progressPct, localDayKey, NUTRITION_ZERO } from './nutrition.js'
import { NUTRIENTS } from './nutrients.js'

const meal = (eaten_at, status, nutrition) => ({ eaten_at, status, nutrition })
const zero = () => Object.fromEntries(NUTRIENTS.map((n) => [n.key, 0]))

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

describe('localDayKey', () => {
  it('formats the local calendar date as zero-padded YYYY-MM-DD', () => {
    expect(localDayKey(new Date(2026, 0, 5, 9, 0))).toBe('2026-01-05')
    expect(localDayKey(new Date(2026, 11, 31, 23, 59))).toBe('2026-12-31')
  })

  it('uses the local date, not the UTC date', () => {
    const lateNight = new Date(2026, 9, 20, 23, 30) // local Oct 20, 23:30
    expect(localDayKey(lateNight)).toBe('2026-10-20')
  })
})
