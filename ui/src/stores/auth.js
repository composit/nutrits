import { reactive, computed } from 'vue'

// Simple reactive store for authentication state
const state = reactive({
  user: null,
  token: null,
  isAuthenticated: false
})

// Load auth state from localStorage on startup
const loadAuthState = () => {
  const token = localStorage.getItem('auth_token')
  const user = localStorage.getItem('auth_user')
  
  if (token && user) {
    try {
      state.token = token
      state.user = JSON.parse(user)
      state.isAuthenticated = true
    } catch (err) {
      console.error('Failed to parse stored user data:', err)
      clearAuthState()
    }
  }
}

// Save auth state to localStorage
const saveAuthState = (token, user) => {
  localStorage.setItem('auth_token', token)
  localStorage.setItem('auth_user', JSON.stringify(user))
  state.token = token
  state.user = user
  state.isAuthenticated = true
}

// Clear auth state
const clearAuthState = () => {
  localStorage.removeItem('auth_token')
  localStorage.removeItem('auth_user')
  state.token = null
  state.user = null
  state.isAuthenticated = false
}

// Auth store composable
export function useAuth() {
  return {
    // State
    user: computed(() => state.user),
    token: computed(() => state.token),
    isAuthenticated: computed(() => state.isAuthenticated),
    
    // Actions
    login: (token, user) => saveAuthState(token, user),
    logout: () => clearAuthState(),
    loadAuth: () => loadAuthState()
  }
}

// Initialize on module load
loadAuthState()