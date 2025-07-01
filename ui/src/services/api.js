import axios from 'axios'

// Create axios instance with base configuration
const api = axios.create({
  baseURL: import.meta.env.VITE_API_URL || 'https://your-api-gateway-url.amazonaws.com/prod',
  timeout: 30000, // 30 seconds for AI analysis
  headers: {
    'Content-Type': 'application/json',
  }
})

// Request interceptor for logging
api.interceptors.request.use(
  (config) => {
    console.log(`API Request: ${config.method?.toUpperCase()} ${config.url}`)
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
    console.log(`API Response: ${response.status} ${response.config.url}`)
    return response
  },
  (error) => {
    console.error('API Response Error:', error.response?.data || error.message)
    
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
 * @param {string} description - Description of the meal
 * @returns {Promise} - Analysis result with nutrition data
 */
export const analyzeMealNutrition = (description) => {
  return api.post('/analyze-meal', {
    description: description.trim()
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