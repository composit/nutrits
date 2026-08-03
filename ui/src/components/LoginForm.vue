<template>
  <div class="auth-container">
    <div class="auth-card">
      <div class="brand">
        <span class="brand-mark">🥗 Nutrits</span>
        <span class="brand-tagline">Nutrition tracking, simplified.</span>
      </div>
      <h2 class="auth-title">{{ isLogin ? 'Sign in' : 'Create account' }}</h2>

      <form @submit.prevent="handleSubmit" class="auth-form">
        <div v-if="!isLogin" class="form-row">
          <div class="form-group">
            <label for="firstName" class="form-label">First Name</label>
            <input
              id="firstName"
              v-model="formData.first_name"
              type="text"
              class="form-input"
              placeholder="Enter your first name"
              :disabled="isLoading"
            />
          </div>
          <div class="form-group">
            <label for="lastName" class="form-label">Last Name</label>
            <input
              id="lastName"
              v-model="formData.last_name"
              type="text"
              class="form-input"
              placeholder="Enter your last name"
              :disabled="isLoading"
            />
          </div>
        </div>

        <div class="form-group">
          <label for="email" class="form-label">Email Address</label>
          <input
            id="email"
            v-model="formData.email"
            type="email"
            class="form-input"
            placeholder="Enter your email"
            required
            :disabled="isLoading"
            autocomplete="username webauthn"
          />
        </div>

        <div class="form-group">
          <label for="password" class="form-label">Password</label>
          <input
            id="password"
            v-model="formData.password"
            type="password"
            class="form-input"
            placeholder="Enter your password"
            required
            :disabled="isLoading"
          />
        </div>

        <div v-if="!isLogin" class="form-group">
          <label for="inviteCode" class="form-label">Invite Code</label>
          <input
            id="inviteCode"
            v-model="formData.invite_code"
            type="text"
            class="form-input"
            placeholder="Enter your invite code"
            required
            :disabled="isLoading"
          />
        </div>

        <button 
          type="submit" 
          class="auth-button"
          :disabled="isLoading || !isFormValid"
          :class="{ 'loading': isLoading }"
        >
          <span v-if="isLoading" class="loading-spinner"></span>
          {{ isLoading ? 'Please wait...' : (isLogin ? 'Sign In' : 'Create Account') }}
        </button>
      </form>

      <div class="auth-switch">
        <p>
          {{ isLogin ? "Don't have an account?" : "Already have an account?" }}
          <button @click="toggleMode" class="switch-button" :disabled="isLoading">
            {{ isLogin ? 'Create one' : 'Sign in' }}
          </button>
        </p>
      </div>

      <!-- Error Message -->
      <div v-if="error" class="error-message">
        ⚠️ {{ error }}
      </div>
    </div>
  </div>
</template>

<script>
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { useAuth } from '../stores/auth'
import { loginUser, registerUser } from '../services/api'
import { loginWithPasskey, conditionalUiAvailable } from '../composables/usePasskeys'

export default {
  name: 'LoginForm',
  emits: ['login-success'],
  setup(props, { emit }) {
    const { login } = useAuth()
    
    const isLogin = ref(true)
    const isLoading = ref(false)
    const error = ref('')
    
    const formData = ref({
      email: '',
      password: '',
      first_name: '',
      last_name: '',
      invite_code: ''
    })

    const isFormValid = computed(() => {
      const basicValid = formData.value.email.trim() && formData.value.password.trim()
      if (!isLogin.value) {
        return basicValid && formData.value.invite_code.trim()
      }
      return basicValid
    })

    const toggleMode = () => {
      isLogin.value = !isLogin.value
      error.value = ''
      // Clear form when switching modes
      formData.value = {
        email: '',
        password: '',
        first_name: '',
        last_name: '',
        invite_code: ''
      }
    }

    const handleSubmit = async () => {
      if (!isFormValid.value) return

      isLoading.value = true
      error.value = ''

      try {
        const apiCall = isLogin.value ? loginUser : registerUser
        const payload = isLogin.value 
          ? { email: formData.value.email, password: formData.value.password }
          : formData.value

        const response = await apiCall(payload)
        const { token, user } = response.data

        // Store auth state
        login(token, user)

        // Emit success event — include registered flag so App.vue can offer passkey enrollment
        emit('login-success', { token, user, registered: !isLogin.value })
        
      } catch (err) {
        console.error('Authentication error:', err)
        error.value = err.response?.data?.error || 'Authentication failed. Please try again.'
      } finally {
        isLoading.value = false
      }
    }

    // Conditional-UI (autofill) passkey login — background enhancement only.
    let passkeyAbortController = null

    onMounted(async () => {
      if (!(await conditionalUiAvailable())) return
      passkeyAbortController = new AbortController()
      try {
        const result = await loginWithPasskey({
          signal: passkeyAbortController.signal,
          conditional: true,
        })
        if (!result) return
        const { token, user } = result
        login(token, user)
        emit('login-success', { token, user })
      } catch (err) {
        if (err.name === 'AbortError' || err.name === 'NotAllowedError') return
        console.error('Passkey autofill error:', err)
      }
    })

    onUnmounted(() => {
      if (passkeyAbortController) passkeyAbortController.abort()
    })

    return {
      isLogin,
      isLoading,
      error,
      formData,
      isFormValid,
      toggleMode,
      handleSubmit
    }
  }
}
</script>

<style scoped>
.auth-container {
  min-height: 100dvh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: var(--sp-4);
}

.auth-card {
  background: var(--surface);
  border-radius: var(--r-lg);
  padding: var(--sp-8) var(--sp-6);
  box-shadow: var(--shadow-md);
  width: 100%;
  max-width: var(--maxw);
}

.brand {
  text-align: center;
  margin-bottom: var(--sp-6);
}

.brand-mark {
  display: block;
  font-size: var(--fs-2xl);
  font-weight: 800;
  color: var(--text);
}

.brand-tagline {
  display: block;
  margin-top: var(--sp-1);
  font-size: var(--fs-sm);
  color: var(--text-muted);
}

.auth-title {
  font-size: var(--fs-lg);
  font-weight: 700;
  color: var(--text);
  margin-bottom: var(--sp-6);
  text-align: center;
}

.auth-form {
  margin-bottom: var(--sp-4);
}

.form-row {
  display: flex;
  gap: var(--sp-3);
}

.form-group {
  margin-bottom: var(--sp-4);
  flex: 1;
}

.form-label {
  display: block;
  font-weight: 600;
  color: var(--text-muted);
  margin-bottom: var(--sp-2);
  font-size: var(--fs-sm);
}

.form-input {
  width: 100%;
  padding: var(--sp-3);
  border: 1px solid var(--border);
  border-radius: var(--r-md);
  font-size: var(--fs-md);
  font-family: inherit;
  background: var(--bg);
  color: var(--text);
  transition: border-color 0.2s ease;
}

.form-input:focus {
  outline: none;
  border-color: var(--accent);
}

.form-input:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.auth-button {
  width: 100%;
  padding: var(--sp-3) var(--sp-6);
  background: var(--accent);
  color: #fff;
  border: none;
  border-radius: var(--r-md);
  font-size: var(--fs-md);
  font-weight: 700;
  cursor: pointer;
  box-shadow: var(--shadow-sm);
  transition: transform 0.12s ease, opacity 0.12s ease;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: var(--sp-2);
}

.auth-button:active:not(:disabled) {
  transform: translateY(1px);
}

.auth-button:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.loading-spinner {
  width: 18px;
  height: 18px;
  border: 2px solid rgba(255, 255, 255, 0.4);
  border-top: 2px solid #fff;
  border-radius: 50%;
  animation: spin 1s linear infinite;
}

@keyframes spin {
  0% { transform: rotate(0deg); }
  100% { transform: rotate(360deg); }
}

.auth-switch {
  text-align: center;
  margin-top: var(--sp-4);
}

.auth-switch p {
  color: var(--text-muted);
  margin: 0;
  font-size: var(--fs-sm);
}

.switch-button {
  background: none;
  border: none;
  color: var(--accent);
  font-weight: 700;
  cursor: pointer;
  padding: 0;
  margin-left: var(--sp-1);
}

.switch-button:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.error-message {
  margin-top: var(--sp-4);
  padding: var(--sp-3);
  background: var(--error-bg);
  border-radius: var(--r-sm);
  color: var(--error);
  text-align: center;
  font-size: var(--fs-sm);
}

@media (max-width: 768px) {
  .form-row {
    flex-direction: column;
    gap: 0;
  }
}
</style>