<script setup>
import { ref, onMounted } from 'vue'
import LoginForm from './components/LoginForm.vue'
import LogSheet from './components/LogSheet.vue'
import TabBar from './components/TabBar.vue'
import TodayView from './views/TodayView.vue'
import HistoryView from './views/HistoryView.vue'
import GoalsView from './views/GoalsView.vue'
import InsightsView from './views/InsightsView.vue'
import { fetchMealHistory, getUserGoals, deleteMeal, reanalyzeMeal } from './services/api'
import { useAuth } from './stores/auth'

const { isAuthenticated, logout, loadAuth } = useAuth()

const meals = ref([])
const targets = ref(null)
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

const handleMealSubmitted = (pendingMeal) => { meals.value.unshift(pendingMeal) }
const handleMealAnalyzed = (completed) => {
  const i = meals.value.findIndex((m) => m.id === completed.id)
  if (i !== -1) meals.value[i] = { ...meals.value[i], ...completed, status: 'completed' }
  else meals.value.unshift(completed)
}
const handleMealFailed = ({ id, error }) => {
  const i = meals.value.findIndex((m) => m.id === id)
  if (i !== -1) meals.value[i] = { ...meals.value[i], status: 'failed', error_message: error }
}
const handleMealDeleted = async (id) => {
  const prev = meals.value
  meals.value = meals.value.filter((m) => m.id !== id)
  try {
    await deleteMeal(id)
  } catch (e) {
    console.error('Failed to delete meal:', e)
    meals.value = prev // roll back the optimistic removal
  }
}
const handleMealRetry = async (id) => {
  const i = meals.value.findIndex((m) => m.id === id)
  if (i !== -1) meals.value[i] = { ...meals.value[i], status: 'analyzing', error_message: null }
  try {
    const result = await reanalyzeMeal(id)
    handleMealAnalyzed({ id, ...result.data })
  } catch (e) {
    handleMealFailed({ id, error: e.message })
  }
}
const handleLoginSuccess = () => loadMealHistory()
const handleLogout = () => { logout(); meals.value = []; historyError.value = '' }

onMounted(async () => {
  loadAuth()
  if (isAuthenticated.value) {
    await loadMealHistory()
    try {
      const { data } = await getUserGoals()
      targets.value = data?.targets || null
    } catch (e) {
      console.error('Failed to preload goal targets:', e)
    }
  }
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
        :targets="targets"
        @log="showLog = true"
        @delete="handleMealDeleted"
        @retry="handleMealRetry"
      />
      <HistoryView
        v-else-if="activeTab === 'history'"
        :meals="meals"
        @delete="handleMealDeleted"
        @retry="handleMealRetry"
      />
      <InsightsView v-else-if="activeTab === 'insights'" />
      <GoalsView
        v-else-if="activeTab === 'goals'"
        @targets-updated="targets = $event"
      />
    </main>

    <TabBar :active="activeTab" @navigate="activeTab = $event" @log="showLog = true" />

    <LogSheet
      v-if="showLog"
      @close="showLog = false"
      @submitted="handleMealSubmitted"
      @analyzed="handleMealAnalyzed"
      @failed="handleMealFailed"
    />
  </div>
</template>

<style scoped>
.auth-screen { min-height: 100dvh; display: flex; align-items: center; justify-content: center; padding: var(--sp-4); }
.app-shell { max-width: var(--maxw); margin: 0 auto; min-height: 100dvh; }
.content { padding: var(--sp-4) var(--sp-4) calc(var(--tabbar-h) + var(--sp-6)); }
.view-title { font-size: var(--fs-2xl); font-weight: 800; margin-bottom: var(--sp-4); }
.placeholder { color: var(--text-muted); }
</style>
