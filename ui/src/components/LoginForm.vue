<template>
  <div class="auth-container">
    <div class="auth-card">
      <h2 class="auth-title">{{ isLogin ? '🔐 Sign In' : '📝 Create Account' }}</h2>
      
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
import { ref, computed } from 'vue'
import { useAuth } from '../stores/auth'
import { loginUser, registerUser } from '../services/api'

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
        
        // Emit success event
        emit('login-success', { token, user })
        
      } catch (err) {
        console.error('Authentication error:', err)
        error.value = err.response?.data?.error || 'Authentication failed. Please try again.'
      } finally {
        isLoading.value = false
      }
    }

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
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 1rem;
}

.auth-card {
  background: rgba(255, 255, 255, 0.95);
  border-radius: 20px;
  padding: 2.5rem;
  box-shadow: 0 20px 40px rgba(0, 0, 0, 0.1);
  backdrop-filter: blur(10px);
  border: 1px solid rgba(255, 255, 255, 0.3);
  width: 100%;
  max-width: 480px;
}

.auth-title {
  font-size: 2rem;
  font-weight: bold;
  color: #333;
  margin-bottom: 2rem;
  text-align: center;
}

.auth-form {
  margin-bottom: 1.5rem;
}

.form-row {
  display: flex;
  gap: 1rem;
  margin-bottom: 1.5rem;
}

.form-group {
  margin-bottom: 1.5rem;
  flex: 1;
}

.form-label {
  display: block;
  font-weight: 600;
  color: #333;
  margin-bottom: 0.5rem;
  font-size: 1rem;
}

.form-input {
  width: 100%;
  padding: 1rem;
  border: 2px solid #e1e5e9;
  border-radius: 12px;
  font-size: 1rem;
  font-family: inherit;
  transition: border-color 0.3s ease, box-shadow 0.3s ease;
}

.form-input:focus {
  outline: none;
  border-color: #667eea;
  box-shadow: 0 0 0 3px rgba(102, 126, 234, 0.1);
}

.form-input:disabled {
  background-color: #f8f9fa;
  cursor: not-allowed;
}

.auth-button {
  width: 100%;
  padding: 1rem 2rem;
  background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
  color: white;
  border: none;
  border-radius: 12px;
  font-size: 1.1rem;
  font-weight: 600;
  cursor: pointer;
  transition: all 0.3s ease;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 0.5rem;
}

.auth-button:hover:not(:disabled) {
  transform: translateY(-2px);
  box-shadow: 0 10px 25px rgba(102, 126, 234, 0.3);
}

.auth-button:disabled {
  opacity: 0.6;
  cursor: not-allowed;
  transform: none;
}

.auth-button.loading {
  opacity: 0.8;
}

.loading-spinner {
  width: 20px;
  height: 20px;
  border: 2px solid rgba(255, 255, 255, 0.3);
  border-top: 2px solid white;
  border-radius: 50%;
  animation: spin 1s linear infinite;
}

@keyframes spin {
  0% { transform: rotate(0deg); }
  100% { transform: rotate(360deg); }
}

.auth-switch {
  text-align: center;
  margin-top: 1.5rem;
}

.auth-switch p {
  color: #666;
  margin: 0;
}

.switch-button {
  background: none;
  border: none;
  color: #667eea;
  font-weight: 600;
  cursor: pointer;
  text-decoration: underline;
  padding: 0;
  margin-left: 0.5rem;
}

.switch-button:hover:not(:disabled) {
  color: #764ba2;
}

.switch-button:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.error-message {
  margin-top: 1rem;
  padding: 1rem;
  background: #fee;
  border: 1px solid #fcc;
  border-radius: 8px;
  color: #c33;
  text-align: center;
}

@media (max-width: 768px) {
  .auth-card {
    margin: 0 1rem;
    padding: 1.5rem;
  }
  
  .auth-title {
    font-size: 1.5rem;
  }
  
  .form-row {
    flex-direction: column;
  }
}
</style>