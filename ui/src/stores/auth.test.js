import { describe, it, expect, beforeEach, vi } from 'vitest'
import { useAuth } from './auth.js'

// Mock localStorage
const localStorageMock = {
  store: {},
  getItem: vi.fn((key) => localStorageMock.store[key] || null),
  setItem: vi.fn((key, value) => {
    localStorageMock.store[key] = value
  }),
  removeItem: vi.fn((key) => {
    delete localStorageMock.store[key]
  }),
  clear: vi.fn(() => {
    localStorageMock.store = {}
  })
}

Object.defineProperty(globalThis, 'localStorage', {
  value: localStorageMock,
  writable: true
})

describe('useAuth', () => {
  beforeEach(() => {
    // Clear localStorage mock before each test
    localStorageMock.store = {}
    localStorageMock.getItem.mockClear()
    localStorageMock.setItem.mockClear()
    localStorageMock.removeItem.mockClear()
  })

  it('should return initial unauthenticated state', () => {
    const auth = useAuth()

    expect(auth.isAuthenticated.value).toBe(false)
    expect(auth.user.value).toBeNull()
    expect(auth.token.value).toBeNull()
  })

  it('should login and save auth state', () => {
    const auth = useAuth()
    const testUser = { id: 1, email: 'test@example.com' }
    const testToken = 'test-jwt-token'

    auth.login(testToken, testUser)

    expect(auth.isAuthenticated.value).toBe(true)
    expect(auth.user.value).toEqual(testUser)
    expect(auth.token.value).toBe(testToken)
    expect(localStorageMock.setItem).toHaveBeenCalledWith('auth_token', testToken)
    expect(localStorageMock.setItem).toHaveBeenCalledWith('auth_user', JSON.stringify(testUser))
  })

  it('should logout and clear auth state', () => {
    const auth = useAuth()
    const testUser = { id: 1, email: 'test@example.com' }
    const testToken = 'test-jwt-token'

    // First login
    auth.login(testToken, testUser)
    expect(auth.isAuthenticated.value).toBe(true)

    // Then logout
    auth.logout()

    expect(auth.isAuthenticated.value).toBe(false)
    expect(auth.user.value).toBeNull()
    expect(auth.token.value).toBeNull()
    expect(localStorageMock.removeItem).toHaveBeenCalledWith('auth_token')
    expect(localStorageMock.removeItem).toHaveBeenCalledWith('auth_user')
  })

  it('should load auth state from localStorage', () => {
    const testUser = { id: 2, email: 'loaded@example.com' }
    const testToken = 'loaded-jwt-token'

    localStorageMock.store['auth_token'] = testToken
    localStorageMock.store['auth_user'] = JSON.stringify(testUser)

    const auth = useAuth()
    auth.loadAuth()

    expect(auth.isAuthenticated.value).toBe(true)
    expect(auth.token.value).toBe(testToken)
    expect(auth.user.value).toEqual(testUser)
  })

  it('should handle invalid stored user data gracefully', () => {
    localStorageMock.store['auth_token'] = 'some-token'
    localStorageMock.store['auth_user'] = 'invalid-json'

    const auth = useAuth()
    auth.loadAuth()

    // Should clear invalid state
    expect(auth.isAuthenticated.value).toBe(false)
    expect(localStorageMock.removeItem).toHaveBeenCalled()
  })

  it('should not load auth state if only token is present', () => {
    localStorageMock.store['auth_token'] = 'token-only'
    // No user stored

    const auth = useAuth()
    auth.loadAuth()

    expect(auth.isAuthenticated.value).toBe(false)
  })

  it('should return computed values that react to state changes', () => {
    const auth = useAuth()

    // Initial state
    expect(auth.isAuthenticated.value).toBe(false)

    // After login
    auth.login('token', { id: 1 })
    expect(auth.isAuthenticated.value).toBe(true)

    // After logout
    auth.logout()
    expect(auth.isAuthenticated.value).toBe(false)
  })
})
