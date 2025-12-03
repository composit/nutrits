import { ref, computed } from 'vue'
import { analyzeMealNutrition } from '../services/api'

/**
 * Composable for meal nutrition analysis
 * Provides reactive state and methods for analyzing meals
 */
export function useMealAnalysis() {
  const analyzing = ref(false)
  const result = ref(null)
  const error = ref(null)
  const progress = ref(null) // { status, attempt, maxAttempts }

  // Computed status message for UI
  const statusMessage = computed(() => {
    if (!analyzing.value) return null
    if (!progress.value) return 'Starting analysis...'

    const { status, attempt, maxAttempts } = progress.value
    if (status === 'pending') return 'Waiting to start...'
    if (status === 'processing') return `Analyzing meal... (${Math.round((attempt / maxAttempts) * 100)}%)`
    return 'Processing...'
  })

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
    progress.value = null

    try {
      const response = await analyzeMealNutrition(mealData, (progressUpdate) => {
        progress.value = progressUpdate
      })
      result.value = response.data
      return result.value
    } catch (err) {
      error.value = err.message || 'Failed to analyze meal'
      console.error('Error analyzing meal:', err)
      throw err
    } finally {
      analyzing.value = false
      progress.value = null
    }
  }

  /**
   * Clear the current analysis result and errors
   */
  const clear = () => {
    result.value = null
    error.value = null
    analyzing.value = false
    progress.value = null
  }

  return {
    analyzing,
    result,
    error,
    progress,
    statusMessage,
    analyze,
    clear
  }
}
