<script setup>
import { ref, onMounted } from 'vue'
import LoginForm from './components/LoginForm.vue'
import LogSheet from './components/LogSheet.vue'
import TabBar from './components/TabBar.vue'
import TodayView from './views/TodayView.vue'
import HistoryView from './views/HistoryView.vue'
import GoalsView from './views/GoalsView.vue'
import { fetchMealHistory, getUserGoals } from './services/api'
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
const handleMealDeleted = (id) => { meals.value = meals.value.filter((m) => m.id !== id) }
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
        @retry="() => {}"
      />
      <HistoryView
        v-else-if="activeTab === 'history'"
        :meals="meals"
        @delete="handleMealDeleted"
        @retry="() => {}"
      />
      <section v-else-if="activeTab === 'insights'" class="view">
        <h1 class="view-title">Insights</h1>
        <p class="placeholder">Insights view — added in Task 16.</p>
      </section>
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
