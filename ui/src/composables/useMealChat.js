import { ref } from 'vue'
import { chatMealHistory } from '../services/api'

/**
 * Composable for chatting about meal history
 * Provides reactive state and methods for AI-powered meal insights
 */
export function useMealChat() {
  const chatting = ref(false)
  const response = ref(null)
  const error = ref(null)
  const history = ref([])

  /**
   * Ask a question about meal history
   * @param {string} question - Question about meal history
   * @returns {Promise<Object>} Chat response
   */
  const ask = async (question) => {
    chatting.value = true
    error.value = null

    try {
      const result = await chatMealHistory({ question })

      // Add to chat history
      const chatEntry = {
        question,
        response: result.data.response,
        mealsAnalyzed: result.data.meals_analyzed,
        timestamp: new Date().toISOString()
      }

      history.value.push(chatEntry)
      response.value = result.data.response

      return result.data
    } catch (err) {
      error.value = err.message || 'Failed to process question'
      console.error('Error chatting about meals:', err)
      throw err
    } finally {
      chatting.value = false
    }
  }

  /**
   * Clear chat history and state
   */
  const clear = () => {
    history.value = []
    response.value = null
    error.value = null
    chatting.value = false
  }

  return {
    chatting,
    response,
    error,
    history,
    ask,
    clear
  }
}
