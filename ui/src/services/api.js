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

// Polling configuration
const POLL_INTERVAL_MS = 2000 // Poll every 2 seconds
const MAX_POLL_ATTEMPTS = 90 // Max 3 minutes of polling (90 * 2s)

// Create axios instance with base configuration
const api = axios.create({
  baseURL: import.meta.env.VITE_API_URL || 'https://your-api-gateway-url.amazonaws.com/prod',
  timeout: 30000, // 30 seconds - API Gateway max is 29s, so we wait slightly longer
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
 * Get job status by ID
 * @param {string} jobId - The job ID to check
 * @returns {Promise} - Job status and result if complete
 */
export const getJobStatus = (jobId) => {
  return api.get(`/jobs/${jobId}`)
}

/**
 * Poll for job completion
 * @param {string} jobId - The job ID to poll
 * @param {function} onProgress - Optional callback for progress updates
 * @returns {Promise} - Resolves with job result when complete
 */
const pollForJobCompletion = async (jobId, onProgress) => {
  let attempts = 0

  while (attempts < MAX_POLL_ATTEMPTS) {
    attempts++

    try {
      const response = await getJobStatus(jobId)
      const job = response.data

      if (onProgress) {
        onProgress({ status: job.status, attempt: attempts, maxAttempts: MAX_POLL_ATTEMPTS })
      }

      if (job.status === 'complete') {
        // Parse the result if it's a string (JSON stored in DynamoDB)
        let result = job.result
        if (typeof result === 'string') {
          result = JSON.parse(result)
        }
        return { data: result }
      }

      if (job.status === 'failed') {
        throw new Error(job.error || 'Meal analysis failed')
      }

      // Still processing, wait before next poll
      await new Promise(resolve => setTimeout(resolve, POLL_INTERVAL_MS))
    } catch (error) {
      // If it's a job failure, rethrow
      if (error.message && error.message !== 'Network Error') {
        throw error
      }
      // Network errors during polling - wait and retry
      await new Promise(resolve => setTimeout(resolve, POLL_INTERVAL_MS))
    }
  }

  throw new Error('Meal analysis timed out. Please check your meal history.')
}

/**
 * Submit a meal for analysis - returns immediately with pending meal info
 * @param {Object} mealData - Meal data object
 * @param {string} mealData.description - Description of the meal
 * @param {string} mealData.eaten_at - ISO timestamp of when the meal was eaten
 * @returns {Promise} - Immediate response with meal_id and job_id
 */
export const submitMealForAnalysis = async (mealData) => {
  if (typeof mealData === 'string') {
    return api.post('/analyze-meal', { description: mealData.trim() })
  }
  const requestData = { description: mealData.description.trim(), eaten_at: mealData.eaten_at }
  if (mealData.image_s3_key) {
    requestData.image_s3_key = mealData.image_s3_key
  }
  return api.post('/analyze-meal', requestData)
}

/**
 * Wait for meal analysis to complete by polling the job
 * @param {string} jobId - The job ID to poll
 * @param {function} onProgress - Optional callback for progress updates
 * @returns {Promise} - Analysis result with nutrition data
 */
export const waitForMealAnalysis = async (jobId, onProgress) => {
  if (onProgress) {
    onProgress({ status: 'pending', message: 'Analysis in progress...' })
  }
  return pollForJobCompletion(jobId, onProgress)
}

/**
 * Analyze meal nutrition using AI (async with polling)
 * @param {Object} mealData - Meal data object
 * @param {string} mealData.description - Description of the meal
 * @param {string} mealData.eaten_at - ISO timestamp of when the meal was eaten
 * @param {function} onProgress - Optional callback for progress updates
 * @returns {Promise} - Analysis result with nutrition data
 */
export const analyzeMealNutrition = async (mealData, onProgress) => {
  // Handle both old string format and new object format for backwards compatibility
  const requestData = typeof mealData === 'string'
    ? { description: mealData.trim() }
    : { description: mealData.description.trim(), eaten_at: mealData.eaten_at }

  // Start the analysis job
  const startResponse = await api.post('/analyze-meal', requestData)

  // Check if we got a job ID (async) or direct result (legacy)
  if (startResponse.data.job_id) {
    // New async flow - poll for completion
    if (onProgress) {
      onProgress({ status: 'pending', message: 'Analysis started...' })
    }
    return pollForJobCompletion(startResponse.data.job_id, onProgress)
  }

  // Legacy direct response
  return startResponse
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
  // Include user's timezone so the backend can display times correctly
  const requestData = {
    ...chatData,
    timezone: Intl.DateTimeFormat().resolvedOptions().timeZone
  }
  return api.post('/chat-meals', requestData)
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
 * Reanalyze a failed or pending meal
 * @param {number} mealId - ID of the meal to reanalyze
 * @param {function} onProgress - Optional callback for progress updates
 * @returns {Promise} - Reanalysis result
 */
export const reanalyzeMeal = async (mealId, onProgress) => {
  // Start the reanalysis
  const startResponse = await api.post('/meals/reanalyze', null, {
    params: { id: mealId }
  })

  // Poll for completion if we got a job ID
  if (startResponse.data.job_id) {
    if (onProgress) {
      onProgress({ status: 'pending', message: 'Reanalysis started...' })
    }
    return pollForJobCompletion(startResponse.data.job_id, onProgress)
  }

  return startResponse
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

/**
 * Get user's nutrition goals
 * @returns {Promise} - User's goals data
 */
export const getUserGoals = () => {
  return api.get('/user/goals')
}

/**
 * Update user's nutrition goals and optional numeric targets.
 * @param {string} goals
 * @param {object|null} targets - Map of nutrient key -> integer target, or null to leave unchanged
 */
export const updateUserGoals = (goals, targets = null) => {
  const body = { goals }
  if (targets) body.targets = targets
  return api.put('/user/goals', body)
}

/**
 * Fetch the local calendar days the user has marked incomplete.
 * @returns {Promise} - axios response with { days: ['YYYY-MM-DD', ...] }
 */
export const fetchIncompleteDays = () => {
  return api.get('/days/incomplete')
}

/**
 * Mark or unmark a local calendar day as incomplete (not every meal logged).
 * @param {string} date - YYYY-MM-DD in the user's local timezone
 * @param {boolean} incomplete
 * @returns {Promise} - axios response with the updated { days: [...] }
 */
export const setDayIncomplete = (date, incomplete) => {
  return api.put('/days/incomplete', { date, incomplete })
}

/**
 * Request a presigned S3 PUT URL for a meal image.
 * @param {{ contentType: string, contentLength: number }} req
 * @returns {Promise<{ s3_key: string, upload_url: string, required_headers: Object<string,string> }>}
 */
export const requestMealImageUpload = async ({ contentType, contentLength }) => {
  const { data } = await api.post('/uploads/meal-image', {
    content_type: contentType,
    content_length: contentLength,
  })
  return data
}

/**
 * Upload the image file directly to S3 via the presigned URL.
 * Uses fetch (not the api axios instance) to avoid sending auth/correlation headers to S3.
 */
export const uploadMealImage = async (uploadUrl, requiredHeaders, file) => {
  const resp = await fetch(uploadUrl, {
    method: 'PUT',
    headers: requiredHeaders,
    body: file,
  })
  if (!resp.ok) {
    throw new Error(`S3 upload failed: ${resp.status} ${resp.statusText}`)
  }
}

/**
 * Ask the server to describe the uploaded image using the vision model.
 * @param {{ s3Key: string, userText?: string }} req
 * @returns {Promise<string>} description
 */
export const describeMealImage = async ({ s3Key, userText = '' }) => {
  const { data } = await api.post('/describe-meal-image', {
    s3_key: s3Key,
    user_text: userText,
  })
  return data.description
}

/**
 * Get a presigned GET URL for an existing meal's image.
 * @returns {Promise<string>} url
 */
export const getMealImageUrl = async (mealId) => {
  const { data } = await api.get(`/meals/${mealId}/image-url`)
  return data.url
}

/**
 * Begin passkey registration — returns {session_id, options}.
 * Requires auth token (JWT interceptor handles it).
 * @returns {Promise} - axios response with {session_id, options}
 */
export const passkeyRegisterBegin = () => {
  return api.post('/webauthn/register/begin', {})
}

/**
 * Finish passkey registration.
 * @param {string} sessionId
 * @param {string} name - human-readable name for the credential
 * @param {Object} credential - encoded PublicKeyCredential from encodeCredential()
 * @returns {Promise}
 */
export const passkeyRegisterFinish = (sessionId, name, credential) => {
  return api.post('/webauthn/register/finish', { session_id: sessionId, name, credential })
}

/**
 * Begin passkey login — public endpoint (no auth token required).
 * Works without a JWT because the interceptor only adds Authorization when
 * localStorage has a token — unauthenticated callers simply won't have one.
 * @returns {Promise} - axios response with {session_id, options}
 */
export const passkeyLoginBegin = () => {
  return api.post('/webauthn/login/begin', {})
}

/**
 * Finish passkey login.
 * @param {string} sessionId
 * @param {Object} credential - encoded PublicKeyCredential from encodeCredential()
 * @returns {Promise} - axios response with {token, user}
 */
export const passkeyLoginFinish = (sessionId, credential) => {
  return api.post('/webauthn/login/finish', { session_id: sessionId, credential })
}

/**
 * List passkeys registered for the current user.
 * @returns {Promise} - axios response with array of credential descriptors
 */
export const listPasskeys = () => {
  return api.get('/webauthn/credentials')
}

/**
 * Delete a passkey by ID.
 * @param {number} id - numeric DB row id of the passkey (from listPasskeys)
 * @returns {Promise}
 */
export const deletePasskey = (id) => {
  return api.delete(`/webauthn/credentials/${id}`)
}

/**
 * Rename a passkey.
 * @param {number} id - numeric DB row id of the passkey (from listPasskeys)
 * @param {string} name - new human-readable name for the passkey
 * @returns {Promise}
 */
export const renamePasskey = (id, name) => {
  return api.patch(`/webauthn/credentials/${id}`, { name })
}

export default api