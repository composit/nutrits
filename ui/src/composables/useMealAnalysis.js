import { ref } from 'vue'
import { analyzeMealNutrition } from '../services/api'

/**
 * Composable for meal nutrition analysis
 * Provides reactive state and methods for analyzing meals
 */
export function useMealAnalysis() {
  const analyzing = ref(false)
  const result = ref(null)
  const error = ref(null)

  /**
   * Analyze a meal's nutritional content
   * @param {Object} mealData - Meal data object
   * @param {string} mealData.description - Description of the meal
   * @param {string} mealData.eaten_at - ISO timestamp of when the meal was eaten
   * @returns {Promise<Object>} Analysis result
   */
  const analyze = async (mealData) => {
    analyzing.value = true
    error.value = null
    result.value = null

    try {
      const response = await analyzeMealNutrition(mealData)
      result.value = response.data
      return result.value
    } catch (err) {
      error.value = err.message || 'Failed to analyze meal'
      console.error('Error analyzing meal:', err)
      throw err
    } finally {
      analyzing.value = false
    }
  }

  /**
   * Clear the current analysis result and errors
   */
  const clear = () => {
    result.value = null
    error.value = null
    analyzing.value = false
  }

  return {
    analyzing,
    result,
    error,
    analyze,
    clear
  }
}
