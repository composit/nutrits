import axios from 'axios'

/**
 * Generate a UUID v4
 * @returns {string} UUID string
 */
function generateUUID() {
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, function(c) {
    const r = Math.random() * 16 | 0
    const v = c === 'x' ? r : (r & 0x3 | 0x8)
    return v.toString(16)
  })
}

// Create axios instance with base configuration
const api = axios.create({
  baseURL: import.meta.env.VITE_API_URL || 'https://your-api-gateway-url.amazonaws.com/prod',
  timeout: 30000, // 30 seconds for AI analysis
  headers: {
    'Content-Type': 'application/json',
  }
})

// Request interceptor for correlation ID and logging
api.interceptors.request.use(
  (config) => {
    // Generate correlation ID for each request
    const correlationId = generateUUID()
    config.headers['X-Correlation-ID'] = correlationId
    
    // Store correlation ID for response logging
    config.metadata = { correlationId }
    
    console.log(`[${correlationId}] API Request: ${config.method?.toUpperCase()} ${config.url}`)
    return config
  },
  (error) => {
    console.error('API Request Error:', error)
    return Promise.reject(error)
  }
)

// Response interceptor for error handling
api.interceptors.response.use(
  (response) => {
    const correlationId = response.config.metadata?.correlationId || 'unknown'
    console.log(`[${correlationId}] API Response: ${response.status} ${response.config.url}`)
    return response
  },
  (error) => {
    const correlationId = error.config?.metadata?.correlationId || 'unknown'
    console.error(`[${correlationId}] API Response Error:`, error.response?.data || error.message)
    
    // Handle different error types
    if (error.response?.status === 400) {
      error.message = 'Invalid request. Please check your input.'
    } else if (error.response?.status === 500) {
      error.message = 'Server error. Please try again later.'
    } else if (error.code === 'ECONNABORTED') {
      error.message = 'Request timeout. The analysis is taking longer than expected.'
    } else if (!error.response) {
      error.message = 'Network error. Please check your connection.'
    }
    
    return Promise.reject(error)
  }
)

/**
 * Analyze meal nutrition using AI
 * @param {Object} mealData - Meal data object
 * @param {string} mealData.description - Description of the meal
 * @param {string} mealData.eaten_at - ISO timestamp of when the meal was eaten
 * @returns {Promise} - Analysis result with nutrition data
 */
export const analyzeMealNutrition = (mealData) => {
  // Handle both old string format and new object format for backwards compatibility
  if (typeof mealData === 'string') {
    return api.post('/analyze-meal', {
      description: mealData.trim()
    })
  }
  
  return api.post('/analyze-meal', {
    description: mealData.description.trim(),
    eaten_at: mealData.eaten_at
  })
}

/**
 * Fetch meal history
 * @returns {Promise} - Array of previous meal analyses
 */
export const fetchMealHistory = () => {
  return api.get('/meals')
}

/**
 * Health check endpoint
 * @returns {Promise} - API health status
 */
export const healthCheck = () => {
  return api.get('/health')
}

export default api