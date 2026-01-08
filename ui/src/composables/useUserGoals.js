import { ref } from 'vue'
import { getUserGoals, updateUserGoals } from '../services/api'

/**
 * Composable for managing user nutrition goals
 * Provides reactive state and methods for fetching and updating goals
 */
export function useUserGoals() {
  const goals = ref('')
  const loading = ref(false)
  const saving = ref(false)
  const error = ref(null)

  /**
   * Fetch user goals from the API
   */
  const loadGoals = async () => {
    loading.value = true
    error.value = null

    try {
      const response = await getUserGoals()
      goals.value = response.data?.goals || ''
      return goals.value
    } catch (err) {
      error.value = err.message || 'Failed to load goals'
      console.error('Error loading goals:', err)
      throw err
    } finally {
      loading.value = false
    }
  }

  /**
   * Save user goals to the API
   * @param {string} newGoals - The goals text to save
   */
  const saveGoals = async (newGoals) => {
    saving.value = true
    error.value = null

    try {
      const response = await updateUserGoals(newGoals)
      goals.value = response.data?.goals || newGoals
      return goals.value
    } catch (err) {
      error.value = err.message || 'Failed to save goals'
      console.error('Error saving goals:', err)
      throw err
    } finally {
      saving.value = false
    }
  }

  return {
    goals,
    loading,
    saving,
    error,
    loadGoals,
    saveGoals
  }
}
