<script setup>
import { ref, onMounted } from 'vue'
import LoginForm from './components/LoginForm.vue'
import TabBar from './components/TabBar.vue'
import TodayView from './views/TodayView.vue'
import { fetchMealHistory } from './services/api'
import { useAuth } from './stores/auth'

const { isAuthenticated, logout, loadAuth } = useAuth()

const meals = ref([])
const isLoadingHistory = ref(false)
const historyError = ref('')
const activeTab = ref('today')
const showLog = ref(false)

const loadMealHistory = async () => {
  if (!isAuthenticated.value) return
  isLoadingHistory.value = true
  historyError.value = ''
  try {
    const response = await fetchMealHistory()
    meals.value = response.data || []
  } catch (error) {
    console.error('Failed to load meal history:', error)
    if (error.response?.status === 401) { handleLogout(); return }
    historyError.value = error.response?.data?.error || 'Failed to load meal history'
  } finally {
    isLoadingHistory.value = false
  }
}

// eslint-disable-next-line no-unused-vars
const handleMealSubmitted = (pendingMeal) => { meals.value.unshift(pendingMeal) }
// eslint-disable-next-line no-unused-vars
const handleMealAnalyzed = (completed) => {
  const i = meals.value.findIndex((m) => m.id === completed.id)
  if (i !== -1) meals.value[i] = { ...meals.value[i], ...completed, status: 'completed' }
  else meals.value.unshift(completed)
}
const handleMealDeleted = (id) => { meals.value = meals.value.filter((m) => m.id !== id) }
const handleLoginSuccess = () => loadMealHistory()
const handleLogout = () => { logout(); meals.value = []; historyError.value = '' }

onMounted(() => {
  loadAuth()
  if (isAuthenticated.value) loadMealHistory()
})
</script>

<template>
  <div v-if="!isAuthenticated" class="auth-screen">
    <LoginForm @login-success="handleLoginSuccess" />
  </div>

  <div v-else class="app-shell">
    <main class="content">
      <TodayView
        v-if="activeTab === 'today'"
        :meals="meals"
        :targets="null"
        @log="showLog = true"
        @delete="handleMealDeleted"
        @retry="() => {}"
      />
      <section v-else-if="activeTab === 'history'" class="view">
        <h1 class="view-title">History</h1>
        <p class="placeholder">History view — added in Task 10.</p>
      </section>
      <section v-else-if="activeTab === 'insights'" class="view">
        <h1 class="view-title">Insights</h1>
        <p class="placeholder">Insights view — added in Task 16.</p>
      </section>
      <section v-else-if="activeTab === 'goals'" class="view">
        <h1 class="view-title">Goals</h1>
        <p class="placeholder">Goals view — added in Task 15.</p>
      </section>
    </main>

    <TabBar :active="activeTab" @navigate="activeTab = $event" @log="showLog = true" />

    <div v-if="showLog" class="sheet-backdrop" @click.self="showLog = false">
      <div class="sheet"><p class="placeholder">Log sheet — added in Task 8.</p>
        <button @click="showLog = false">Close</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.auth-screen { min-height: 100dvh; display: flex; align-items: center; justify-content: center; padding: var(--sp-4); }
.app-shell { max-width: var(--maxw); margin: 0 auto; min-height: 100dvh; }
.content { padding: var(--sp-4) var(--sp-4) calc(var(--tabbar-h) + var(--sp-6)); }
.view-title { font-size: var(--fs-2xl); font-weight: 800; margin-bottom: var(--sp-4); }
.placeholder { color: var(--text-muted); }
.sheet-backdrop { position: fixed; inset: 0; background: rgba(0,0,0,0.35); display: flex; align-items: flex-end; z-index: 50; }
.sheet { background: var(--surface); width: 100%; max-width: var(--maxw); margin: 0 auto; border-radius: var(--r-lg) var(--r-lg) 0 0; padding: var(--sp-6); }
</style>
