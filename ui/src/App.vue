<template>
  <div id="app">
    <!-- Authentication Screen -->
    <div v-if="!isAuthenticated" class="auth-screen">
      <LoginForm @login-success="handleLoginSuccess" />
    </div>

    <!-- Main App (authenticated users only) -->
    <div v-else class="app-screen">
      <header class="header">
        <div class="container">
          <div class="header-content">
            <div>
              <h1 class="logo">🥗 Nutrits</h1>
              <p class="subtitle">Nutrition Analysis</p>
            </div>
            <div class="user-info">
              <span class="welcome-text">
                Welcome, {{ user?.first_name || user?.email }}!
              </span>
              <button @click="toggleGoals" class="goals-toggle-button" :class="{ active: showGoals }">
                🎯 Goals
              </button>
              <button @click="handleLogout" class="logout-button">
                🚪 Sign Out
              </button>
            </div>
          </div>
        </div>
      </header>

      <!-- Collapsible Goals Panel -->
      <transition name="slide">
        <UserGoals v-if="showGoals" />
      </transition>

      <main class="main">
        <div class="container">
          <MealForm
            @meal-submitted="handleMealSubmitted"
            @meal-analyzed="handleMealAnalyzed"
            @meal-deleted="handleMealDeleted"
          />
          <MealHistoryChat :meals="meals" />
          <WeeklyDashboard :meals="meals" />
          <MealHistory
            :meals="meals"
            :is-loading="isLoadingHistory"
            :error="historyError"
            @refresh="refreshMealHistory"
            @meal-deleted="handleMealDeleted"
          />
        </div>
      </main>

      <footer class="footer">
        <div class="container">
          <p>&copy; 2024 Nutrits. Powered by AWS Bedrock AI.</p>
        </div>
      </footer>
    </div>
  </div>
</template>

<script>
import MealForm from './components/MealForm.vue'
import MealHistory from './components/MealHistory.vue'
import MealHistoryChat from './components/MealHistoryChat.vue'
import WeeklyDashboard from './components/WeeklyDashboard.vue'
import LoginForm from './components/LoginForm.vue'
import UserGoals from './components/UserGoals.vue'
import { ref, onMounted } from 'vue'
import { fetchMealHistory } from './services/api'
import { useAuth } from './stores/auth'

export default {
  name: 'App',
  components: {
    MealForm,
    MealHistory,
    MealHistoryChat,
    WeeklyDashboard,
    LoginForm,
    UserGoals
  },
  setup() {
    const { isAuthenticated, user, logout, loadAuth } = useAuth()
    const meals = ref([])
    const isLoadingHistory = ref(false)
    const historyError = ref('')
    const showGoals = ref(false)

    const toggleGoals = () => {
      showGoals.value = !showGoals.value
    }

    const loadMealHistory = async () => {
      if (!isAuthenticated.value) return
      
      isLoadingHistory.value = true
      historyError.value = ''
      
      try {
        const response = await fetchMealHistory()
        meals.value = response.data || []
      } catch (error) {
        console.error('Failed to load meal history:', error)
        // If we get a 401, the token is likely expired
        if (error.response?.status === 401) {
          handleLogout()
          return
        }
        historyError.value = error.response?.data?.error || 'Failed to load meal history'
      } finally {
        isLoadingHistory.value = false
      }
    }

    const refreshMealHistory = () => {
      loadMealHistory()
    }

    const handleMealSubmitted = (pendingMeal) => {
      // Add the pending meal to the top of the list immediately
      meals.value.unshift(pendingMeal)
    }

    const handleMealAnalyzed = (completedMeal) => {
      // Find and update the existing meal (which was added as pending)
      const index = meals.value.findIndex(m => m.id === completedMeal.id)
      if (index !== -1) {
        // Update the existing meal with completed data
        meals.value[index] = { ...meals.value[index], ...completedMeal, status: 'completed' }
      } else {
        // Fallback: if not found, add it (shouldn't happen normally)
        meals.value.unshift(completedMeal)
      }
    }

    const handleMealDeleted = (mealId) => {
      meals.value = meals.value.filter(meal => meal.id !== mealId)
    }

    const handleLoginSuccess = () => {
      // Load meal history after successful login
      loadMealHistory()
    }

    const handleLogout = () => {
      logout()
      meals.value = []
      historyError.value = ''
    }

    onMounted(() => {
      // Load auth state from localStorage
      loadAuth()
      
      // If already authenticated, load meal history
      if (isAuthenticated.value) {
        loadMealHistory()
      }
    })

    return {
      isAuthenticated,
      user,
      meals,
      isLoadingHistory,
      historyError,
      showGoals,
      toggleGoals,
      handleMealSubmitted,
      handleMealAnalyzed,
      handleMealDeleted,
      handleLoginSuccess,
      handleLogout,
      refreshMealHistory
    }
  }
}
</script>

<style scoped>
.container {
  max-width: 1200px;
  margin: 0 auto;
  padding: 0 20px;
}

.auth-screen {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
}

.app-screen {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
}

.header {
  background: rgba(255, 255, 255, 0.1);
  backdrop-filter: blur(10px);
  border-bottom: 1px solid rgba(255, 255, 255, 0.2);
  padding: 2rem 0;
}

.header-content {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.logo {
  font-size: 3rem;
  font-weight: bold;
  color: white;
  margin-bottom: 0.5rem;
  text-shadow: 2px 2px 4px rgba(0, 0, 0, 0.3);
}

.subtitle {
  font-size: 1.2rem;
  color: rgba(255, 255, 255, 0.9);
  font-weight: 300;
}

.user-info {
  display: flex;
  align-items: center;
  gap: 1rem;
}

.welcome-text {
  color: rgba(255, 255, 255, 0.9);
  font-weight: 500;
}

.logout-button {
  background: rgba(255, 255, 255, 0.2);
  border: 1px solid rgba(255, 255, 255, 0.3);
  color: white;
  padding: 0.5rem 1rem;
  border-radius: 8px;
  cursor: pointer;
  font-weight: 500;
  transition: all 0.3s ease;
}

.logout-button:hover {
  background: rgba(255, 255, 255, 0.3);
  transform: translateY(-1px);
}

.goals-toggle-button {
  background: rgba(255, 255, 255, 0.2);
  border: 1px solid rgba(255, 255, 255, 0.3);
  color: white;
  padding: 0.5rem 1rem;
  border-radius: 8px;
  cursor: pointer;
  font-weight: 500;
  transition: all 0.3s ease;
}

.goals-toggle-button:hover {
  background: rgba(255, 255, 255, 0.3);
  transform: translateY(-1px);
}

.goals-toggle-button.active {
  background: rgba(255, 255, 255, 0.4);
  border-color: rgba(255, 255, 255, 0.5);
}

/* Slide transition for goals panel */
.slide-enter-active,
.slide-leave-active {
  transition: all 0.3s ease;
  max-height: 500px;
  overflow: hidden;
}

.slide-enter-from,
.slide-leave-to {
  max-height: 0;
  opacity: 0;
}

.main {
  flex: 1;
  padding: 3rem 0;
}

.footer {
  background: rgba(0, 0, 0, 0.2);
  color: rgba(255, 255, 255, 0.8);
  text-align: center;
  padding: 1rem 0;
  margin-top: auto;
}

#app {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
}

@media (max-width: 768px) {
  .header-content {
    flex-direction: column;
    gap: 1rem;
    text-align: center;
  }
  
  .logo {
    font-size: 2rem;
  }
  
  .user-info {
    flex-direction: column;
    gap: 0.5rem;
  }
}
</style>
