// Pure helpers for client-side daily nutrition aggregation and goal progress.

import { NUTRIENTS } from './nutrients.js'

const FIELDS = NUTRIENTS.map((n) => n.key)

export const NUTRITION_ZERO = Object.freeze(
  Object.fromEntries(FIELDS.map((f) => [f, 0])),
)

/**
 * Local calendar date of d as YYYY-MM-DD (the key used for per-day grouping and flags).
 */
export const localDayKey = (d) =>
  `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`

const sameLocalDay = (a, b) =>
  a.getFullYear() === b.getFullYear() &&
  a.getMonth() === b.getMonth() &&
  a.getDate() === b.getDate()

/**
 * Completed meals whose eaten_at falls on the same local calendar day as refDate.
 */
export function mealsForLocalDay(meals, refDate = new Date()) {
  return (meals || []).filter(
    (m) => m.status === 'completed' && m.eaten_at && sameLocalDay(new Date(m.eaten_at), refDate)
  )
}

/**
 * Sum all macro fields across meals; meals without a nutrition object are ignored.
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
