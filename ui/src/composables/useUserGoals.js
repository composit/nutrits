import { ref } from 'vue'
import { getUserGoals, updateUserGoals } from '../services/api'

/**
 * Composable for managing user nutrition goals
 * Provides reactive state and methods for fetching and updating goals
 */
export function useUserGoals() {
  const goals = ref('')
  const targets = ref(null)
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
      targets.value = response.data?.targets || null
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
   * @param {object|null} newTargets - Optional map of nutrient key -> integer target, e.g. { calories: 2000, sodium_mg: 2300 }
   */
  const saveGoals = async (newGoals, newTargets = null) => {
    saving.value = true
    error.value = null

    try {
      const response = await updateUserGoals(newGoals, newTargets)
      goals.value = response.data?.goals || newGoals
      targets.value = response.data?.targets ?? newTargets ?? null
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
    targets,
    loading,
    saving,
    error,
    loadGoals,
    saveGoals
  }
}
