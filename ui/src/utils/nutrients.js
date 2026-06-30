// Single source of truth (frontend mirror of server/internal/nutrients) for the
// nutrients the app tracks. `key` matches the NutritionalData JSON field names.

export const NUTRIENTS = [
  { key: 'calories', label: 'Calories', unit: 'cal', max: 20000 },
  { key: 'protein_g', label: 'Protein', unit: 'g', max: 2000 },
  { key: 'carbohydrates_g', label: 'Carbs', unit: 'g', max: 2000 },
  { key: 'fat_g', label: 'Fat', unit: 'g', max: 2000 },
  { key: 'fiber_g', label: 'Fiber', unit: 'g', max: 500 },
  { key: 'sugar_g', label: 'Sugar', unit: 'g', max: 1000 },
  { key: 'saturated_fat_g', label: 'Saturated Fat', unit: 'g', max: 1000 },
  { key: 'sodium_mg', label: 'Sodium', unit: 'mg', max: 100000 },
  { key: 'cholesterol_mg', label: 'Cholesterol', unit: 'mg', max: 100000 },
  { key: 'vitamin_a_mcg', label: 'Vitamin A', unit: 'mcg', max: 1000000 },
  { key: 'vitamin_c_mg', label: 'Vitamin C', unit: 'mg', max: 100000 },
  { key: 'vitamin_d_mcg', label: 'Vitamin D', unit: 'mcg', max: 1000000 },
  { key: 'calcium_mg', label: 'Calcium', unit: 'mg', max: 100000 },
  { key: 'iron_mg', label: 'Iron', unit: 'mg', max: 100000 },
  { key: 'potassium_mg', label: 'Potassium', unit: 'mg', max: 100000 },
]

export const NUTRIENT_BY_KEY = Object.fromEntries(NUTRIENTS.map((n) => [n.key, n]))
