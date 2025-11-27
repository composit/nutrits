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
  timeout: 130000, // 130 seconds for AI analysis (Lambda timeout is 120s)
  headers: {
    'Content-Type': 'application/json',
  }
})

// Request interceptor for correlation ID, auth token, and logging
api.interceptors.request.use(
  (config) => {
    // Generate correlation ID for each request
    const correlationId = generateUUID()
    config.headers['X-Correlation-ID'] = correlationId
    
    // Add auth token if available
    const token = localStorage.getItem('auth_token')
    if (token) {
      config.headers['Authorization'] = `Bearer ${token}`
    }
    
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
    if (error.response?.status === 401) {
      // Token expired or invalid - clear auth state and redirect to login
      localStorage.removeItem('auth_token')
      localStorage.removeItem('auth_user')
      error.message = 'Your session has expired. Please log in again.'

      // Redirect to login page if not already there
      if (window.location.pathname !== '/login') {
        window.location.href = '/login'
      }
    } else if (error.response?.status === 400) {
      error.message = 'Invalid request. Please check your input.'
    } else if (error.response?.status === 500) {
      error.message = 'Server error. Please try again later.'
    } else if (error.code === 'ECONNABORTED') {
      error.message = 'Request timeout. Your meal may still be processing - try reloading the page to check your meal history.'
      error.isTimeout = true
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
 * Chat about meal history with AI agent
 * @param {Object} chatData - Chat request data
 * @param {string} chatData.question - Question about meal history
 * @returns {Promise} - AI agent's analysis response
 */
export const chatMealHistory = (chatData) => {
  return api.post('/chat-meals', chatData)
}

/**
 * Delete a meal from history
 * @param {number} mealId - ID of the meal to delete
 * @returns {Promise} - Deletion result
 */
export const deleteMeal = (mealId) => {
  return api.delete('/meals', {
    params: { id: mealId }
  })
}

/**
 * Register a new user
 * @param {Object} userData - User registration data
 * @param {string} userData.email - User email
 * @param {string} userData.password - User password
 * @param {string} userData.first_name - User first name (optional)
 * @param {string} userData.last_name - User last name (optional)
 * @returns {Promise} - Registration result with token and user data
 */
export const registerUser = (userData) => {
  return api.post('/register', userData)
}

/**
 * Login user
 * @param {Object} credentials - Login credentials
 * @param {string} credentials.email - User email
 * @param {string} credentials.password - User password
 * @returns {Promise} - Login result with token and user data
 */
export const loginUser = (credentials) => {
  return api.post('/login', credentials)
}

/**
 * Health check endpoint
 * @returns {Promise} - API health status
 */
export const healthCheck = () => {
  return api.get('/health')
}

export default api