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
