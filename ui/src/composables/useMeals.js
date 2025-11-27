import { ref } from 'vue'
import { fetchMealHistory, deleteMeal } from '../services/api'

/**
 * Composable for managing meal history
 * Provides reactive state and methods for fetching and deleting meals
 */
export function useMeals() {
  const meals = ref([])
  const loading = ref(false)
  const error = ref(null)

  /**
   * Fetch meal history from the API
   */
  const loadMeals = async () => {
    loading.value = true
    error.value = null

    try {
      const response = await fetchMealHistory()
      meals.value = response.data || []
      return meals.value
    } catch (err) {
      error.value = err.message || 'Failed to load meal history'
      console.error('Error loading meals:', err)
      throw err
    } finally {
      loading.value = false
    }
  }

  /**
   * Delete a meal by ID
   * @param {number} mealId - ID of the meal to delete
   */
  const removeMeal = async (mealId) => {
    loading.value = true
    error.value = null

    try {
      await deleteMeal(mealId)
      // Remove from local state
      meals.value = meals.value.filter(meal => meal.id !== mealId)
      return true
    } catch (err) {
      error.value = err.message || 'Failed to delete meal'
      console.error('Error deleting meal:', err)
      throw err
    } finally {
      loading.value = false
    }
  }

  /**
   * Add a new meal to the local state
   * (typically called after successful meal analysis)
   * @param {Object} meal - Meal object to add
   */
  const addMeal = (meal) => {
    meals.value.unshift(meal)
  }

  return {
    meals,
    loading,
    error,
    loadMeals,
    removeMeal,
    addMeal
  }
}
