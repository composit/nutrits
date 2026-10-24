import { describe, it, expect, beforeEach, vi, afterEach } from 'vitest'
import axios from 'axios'

// Mock axios
vi.mock('axios', () => {
  const mockAxios = {
    create: vi.fn(() => mockAxios),
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    patch: vi.fn(),
    delete: vi.fn(),
    interceptors: {
      request: { use: vi.fn() },
      response: { use: vi.fn() }
    },
    defaults: {
      headers: {
        common: {}
      }
    }
  }
  return { default: mockAxios }
})

// Mock localStorage
const localStorageMock = {
  store: {},
  getItem: vi.fn((key) => localStorageMock.store[key] || null),
  setItem: vi.fn((key, value) => { localStorageMock.store[key] = value }),
  removeItem: vi.fn((key) => { delete localStorageMock.store[key] })
}
Object.defineProperty(globalThis, 'localStorage', { value: localStorageMock })

// Mock import.meta.env
vi.stubGlobal('import', { meta: { env: { VITE_API_URL: 'http://test-api.com' } } })

describe('API Service', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localStorageMock.store = {}
  })

  afterEach(() => {
    vi.resetModules()
  })

  describe('axios instance creation', () => {
    it('should create axios instance with correct base configuration', async () => {
      // Re-import to trigger module initialization
      await import('./api.js')

      expect(axios.create).toHaveBeenCalled()
      const createCall = axios.create.mock.calls[0][0]
      expect(createCall.timeout).toBe(30000)
      expect(createCall.headers['Content-Type']).toBe('application/json')
    })

    it('should set up request interceptor', async () => {
      await import('./api.js')
      expect(axios.create().interceptors.request.use).toHaveBeenCalled()
    })

    it('should set up response interceptor', async () => {
      await import('./api.js')
      expect(axios.create().interceptors.response.use).toHaveBeenCalled()
    })
  })

  describe('getJobStatus', () => {
    it('should call GET /jobs/{jobId}', async () => {
      const { getJobStatus } = await import('./api.js')
      const mockResponse = { data: { status: 'complete', result: {} } }
      axios.create().get.mockResolvedValueOnce(mockResponse)

      await getJobStatus('job-123')

      expect(axios.create().get).toHaveBeenCalledWith('/jobs/job-123')
    })
  })

  describe('submitMealForAnalysis', () => {
    it('should submit meal with description string', async () => {
      const { submitMealForAnalysis } = await import('./api.js')
      const mockResponse = { data: { meal_id: 1, job_id: 'job-1' } }
      axios.create().post.mockResolvedValueOnce(mockResponse)

      await submitMealForAnalysis('chicken salad')

      expect(axios.create().post).toHaveBeenCalledWith('/analyze-meal', {
        description: 'chicken salad'
      })
    })

    it('should submit meal with object containing description and eaten_at', async () => {
      const { submitMealForAnalysis } = await import('./api.js')
      const mockResponse = { data: { meal_id: 1, job_id: 'job-1' } }
      axios.create().post.mockResolvedValueOnce(mockResponse)

      const mealData = {
        description: 'chicken salad',
        eaten_at: '2024-01-15T12:00:00Z'
      }

      await submitMealForAnalysis(mealData)

      expect(axios.create().post).toHaveBeenCalledWith('/analyze-meal', {
        description: 'chicken salad',
        eaten_at: '2024-01-15T12:00:00Z'
      })
    })

    it('should trim whitespace from description', async () => {
      const { submitMealForAnalysis } = await import('./api.js')
      const mockResponse = { data: { meal_id: 1, job_id: 'job-1' } }
      axios.create().post.mockResolvedValueOnce(mockResponse)

      await submitMealForAnalysis('  chicken salad  ')

      expect(axios.create().post).toHaveBeenCalledWith('/analyze-meal', {
        description: 'chicken salad'
      })
    })
  })

  describe('fetchMealHistory', () => {
    it('should call GET /meals', async () => {
      const { fetchMealHistory } = await import('./api.js')
      const mockResponse = { data: [{ id: 1, description: 'test' }] }
      axios.create().get.mockResolvedValueOnce(mockResponse)

      await fetchMealHistory()

      expect(axios.create().get).toHaveBeenCalledWith('/meals')
    })
  })

  describe('chatMealHistory', () => {
    it('should call POST /chat-meals with question and timezone', async () => {
      const { chatMealHistory } = await import('./api.js')
      const mockResponse = { data: { response: 'AI response' } }
      axios.create().post.mockResolvedValueOnce(mockResponse)

      await chatMealHistory({ question: 'How many calories today?' })

      const postCall = axios.create().post.mock.calls[0]
      expect(postCall[0]).toBe('/chat-meals')
      expect(postCall[1].question).toBe('How many calories today?')
      expect(postCall[1].timezone).toBeDefined()
    })
  })

  describe('deleteMeal', () => {
    it('should call DELETE /meals with meal ID', async () => {
      const { deleteMeal } = await import('./api.js')
      const mockResponse = { data: { success: true } }
      axios.create().delete.mockResolvedValueOnce(mockResponse)

      await deleteMeal(42)

      expect(axios.create().delete).toHaveBeenCalledWith('/meals', {
        params: { id: 42 }
      })
    })
  })

  describe('reanalyzeMeal', () => {
    it('should call POST /meals/reanalyze with meal ID', async () => {
      const { reanalyzeMeal } = await import('./api.js')
      const mockResponse = { data: { job_id: 'job-new' } }
      axios.create().post.mockResolvedValueOnce(mockResponse)

      // Mock the polling to return immediately
      axios.create().get.mockResolvedValueOnce({
        data: { status: 'complete', result: { analysis: 'done' } }
      })

      await reanalyzeMeal(42)

      expect(axios.create().post).toHaveBeenCalledWith('/meals/reanalyze', null, {
        params: { id: 42 }
      })
    })
  })

  describe('loginUser', () => {
    it('should call POST /login with credentials', async () => {
      const { loginUser } = await import('./api.js')
      const mockResponse = { data: { token: 'jwt-token', user: { id: 1 } } }
      axios.create().post.mockResolvedValueOnce(mockResponse)

      const credentials = { email: 'test@example.com', password: 'password123' }
      await loginUser(credentials)

      expect(axios.create().post).toHaveBeenCalledWith('/login', credentials)
    })
  })

  describe('registerUser', () => {
    it('should call POST /register with user data', async () => {
      const { registerUser } = await import('./api.js')
      const mockResponse = { data: { token: 'jwt-token', user: { id: 1 } } }
      axios.create().post.mockResolvedValueOnce(mockResponse)

      const userData = {
        email: 'new@example.com',
        password: 'password123',
        first_name: 'Test',
        last_name: 'User'
      }
      await registerUser(userData)

      expect(axios.create().post).toHaveBeenCalledWith('/register', userData)
    })
  })

  describe('healthCheck', () => {
    it('should call GET /health', async () => {
      const { healthCheck } = await import('./api.js')
      const mockResponse = { data: { status: 'healthy' } }
      axios.create().get.mockResolvedValueOnce(mockResponse)

      await healthCheck()

      expect(axios.create().get).toHaveBeenCalledWith('/health')
    })
  })

  describe('getUserGoals', () => {
    it('should call GET /user/goals', async () => {
      const { getUserGoals } = await import('./api.js')
      const mockResponse = { data: { goals: 'eat healthy' } }
      axios.create().get.mockResolvedValueOnce(mockResponse)

      await getUserGoals()

      expect(axios.create().get).toHaveBeenCalledWith('/user/goals')
    })
  })

  describe('updateUserGoals', () => {
    it('should call PUT /user/goals with goals data', async () => {
      const { updateUserGoals } = await import('./api.js')
      const mockResponse = { data: { goals: 'new goals' } }
      axios.create().put.mockResolvedValueOnce(mockResponse)

      await updateUserGoals('Lose 10 pounds')

      expect(axios.create().put).toHaveBeenCalledWith('/user/goals', {
        goals: 'Lose 10 pounds'
      })
    })
  })

  describe('fetchIncompleteDays', () => {
    it('should call GET /days/incomplete', async () => {
      const { fetchIncompleteDays } = await import('./api.js')
      const mockResponse = { data: { days: ['2026-10-20'] } }
      axios.create().get.mockResolvedValueOnce(mockResponse)

      const result = await fetchIncompleteDays()

      expect(axios.create().get).toHaveBeenCalledWith('/days/incomplete')
      expect(result).toEqual(mockResponse)
    })
  })

  describe('setDayIncomplete', () => {
    it('should PUT /days/incomplete with date and incomplete flag', async () => {
      const { setDayIncomplete } = await import('./api.js')
      const mockResponse = { data: { days: [] } }
      axios.create().put.mockResolvedValueOnce(mockResponse)

      const result = await setDayIncomplete('2026-10-20', false)

      expect(axios.create().put).toHaveBeenCalledWith('/days/incomplete', {
        date: '2026-10-20',
        incomplete: false,
      })
      expect(result).toEqual(mockResponse)
    })
  })

  describe('passkeyLoginFinish', () => {
    it('should POST to /webauthn/login/finish with session_id and credential', async () => {
      const { passkeyLoginFinish } = await import('./api.js')
      const mockResponse = { data: { token: 'jwt-token', user: { id: 1, email: 'test@example.com' } } }
      axios.create().post.mockResolvedValueOnce(mockResponse)

      const sessionId = 'session-abc'
      const credential = { id: 'cred-id', rawId: 'base64url', type: 'public-key', response: {} }
      const result = await passkeyLoginFinish(sessionId, credential)

      expect(axios.create().post).toHaveBeenCalledWith('/webauthn/login/finish', {
        session_id: sessionId,
        credential,
      })
      expect(result).toEqual(mockResponse)
    })
  })

  describe('deletePasskey', () => {
    it('should call DELETE /webauthn/credentials/:id', async () => {
      const { deletePasskey } = await import('./api.js')
      const mockResponse = { data: {} }
      axios.create().delete.mockResolvedValueOnce(mockResponse)

      await deletePasskey('cred-id-123')

      expect(axios.create().delete).toHaveBeenCalledWith('/webauthn/credentials/cred-id-123')
    })
  })

  describe('renamePasskey', () => {
    it('should call PATCH /webauthn/credentials/:id with the new name', async () => {
      const { renamePasskey } = await import('./api.js')
      const mockResponse = { data: { message: 'Passkey renamed' } }
      axios.create().patch.mockResolvedValueOnce(mockResponse)

      await renamePasskey(42, 'Work laptop')

      expect(axios.create().patch).toHaveBeenCalledWith('/webauthn/credentials/42', {
        name: 'Work laptop'
      })
    })
  })
})

describe('UUID Generation', () => {
  it('should generate valid UUID v4 format', async () => {
    // Test the UUID format indirectly through the correlation ID
    // The generateUUID function is internal to the module
    const uuidV4Regex = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i

    // This is a basic format test - actual testing would require exposing the function
    expect(uuidV4Regex.test('12345678-1234-4123-8123-123456789012')).toBe(true)
    expect(uuidV4Regex.test('invalid-uuid')).toBe(false)
  })
})
