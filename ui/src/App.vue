<script setup>
import { ref, onMounted } from 'vue'
import LoginForm from './components/LoginForm.vue'
import LogSheet from './components/LogSheet.vue'
import TabBar from './components/TabBar.vue'
import TodayView from './views/TodayView.vue'
import HistoryView from './views/HistoryView.vue'
import GoalsView from './views/GoalsView.vue'
import InsightsView from './views/InsightsView.vue'
import PasskeyPrompt from './components/PasskeyPrompt.vue'
import AccountPanel from './components/AccountPanel.vue'
import { fetchMealHistory, getUserGoals, getMealImageUrl, deleteMeal, reanalyzeMeal, waitForMealAnalysis, fetchCompleteDays, setDayComplete } from './services/api'
import { useAuth } from './stores/auth'

const { isAuthenticated, logout, loadAuth } = useAuth()

const meals = ref([])
const targets = ref(null)
const completeDays = ref(new Set()) // YYYY-MM-DD local dates marked complete
const isLoadingHistory = ref(false)
const historyError = ref('')
const activeTab = ref('today')
const showLog = ref(false)
const logPrefill = ref('')
const showPasskeyPrompt = ref(false)
const showAccount = ref(false)

const loadMealHistory = async () => {
  if (!isAuthenticated.value) return
  isLoadingHistory.value = true
  historyError.value = ''
  try {
    const response = await fetchMealHistory()
    meals.value = response.data || []
    resolveMealImages() // fire-and-forget: fill in presigned photo URLs as they resolve
  } catch (error) {
    console.error('Failed to load meal history:', error)
    if (error.response?.status === 401) { handleLogout(); return }
    historyError.value = error.response?.data?.error || 'Failed to load meal history'
  } finally {
    isLoadingHistory.value = false
  }
}

// Meals come back with image_s3_key; resolve each to a presigned GET URL for display.
const resolveMealImages = async () => {
  await Promise.all(
    meals.value
      .filter((m) => m.image_s3_key && !m.image_url)
      .map(async (m) => {
        try {
          m.image_url = await getMealImageUrl(m.id)
        } catch (e) {
          console.error('Failed to load meal image:', e)
        }
      })
  )
}

const loadTargets = async () => {
  try {
    const { data } = await getUserGoals()
    targets.value = data?.targets || null
  } catch (e) {
    console.error('Failed to load goal targets:', e)
  }
}

const loadCompleteDays = async () => {
  try {
    const { data } = await fetchCompleteDays()
    completeDays.value = new Set(data?.days || [])
  } catch (e) {
    console.error('Failed to load complete days:', e)
  }
}

const handleToggleComplete = async ({ date, complete }) => {
  const prev = completeDays.value
  const next = new Set(prev)
  if (complete) next.add(date)
  else next.delete(date)
  completeDays.value = next
  try {
    await setDayComplete(date, complete)
  } catch (e) {
    console.error('Failed to update complete day:', e)
    completeDays.value = prev // roll back the optimistic toggle
  }
}

const handleMealSubmitted = async (pendingMeal) => {
  const { job_id, ...meal } = pendingMeal
  meals.value.unshift(meal)
  if (!job_id) return
  try {
    const result = await waitForMealAnalysis(job_id)
    handleMealAnalyzed({ id: meal.id, ...result.data })
  } catch (e) {
    handleMealFailed({ id: meal.id, error: e.message })
  }
}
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
const openLog = () => { logPrefill.value = ''; showLog.value = true }
const handleLogAgain = (description) => { logPrefill.value = description; showLog.value = true }
const closeLog = () => { showLog.value = false; logPrefill.value = '' }
const handleLoginSuccess = async ({ registered } = {}) => {
  await loadMealHistory()
  await loadTargets()
  await loadCompleteDays()
  if (registered && window.PublicKeyCredential) {
    showPasskeyPrompt.value = true
  }
}
const handleLogout = () => { logout(); meals.value = []; targets.value = null; completeDays.value = new Set(); historyError.value = '' }

onMounted(async () => {
  loadAuth()
  if (isAuthenticated.value) {
    await loadMealHistory()
    await loadTargets()
    await loadCompleteDays()
  }
})
</script>

<template>
  <div v-if="!isAuthenticated" class="auth-screen">
    <LoginForm @login-success="handleLoginSuccess" />
  </div>

  <div v-else class="app-shell">
    <div v-if="showPasskeyPrompt" class="passkey-prompt-overlay">
      <PasskeyPrompt
        @done="showPasskeyPrompt = false"
        @dismiss="showPasskeyPrompt = false"
      />
    </div>

    <AccountPanel v-if="showAccount" @close="showAccount = false" />

    <header class="app-header">
      <button class="hdr-btn" aria-label="Account" @click="showAccount = true">⚙️</button>
      <button class="hdr-btn hdr-logout" aria-label="Log out" @click="handleLogout">Sign out</button>
    </header>

    <main class="content">
      <TodayView
        v-if="activeTab === 'today'"
        :meals="meals"
        :targets="targets"
        :complete-days="completeDays"
        @log="openLog"
        @delete="handleMealDeleted"
        @retry="handleMealRetry"
        @log-again="handleLogAgain"
        @toggle-complete="handleToggleComplete"
      />
      <HistoryView
        v-else-if="activeTab === 'history'"
        :meals="meals"
        :complete-days="completeDays"
        @toggle-complete="handleToggleComplete"
        @delete="handleMealDeleted"
        @retry="handleMealRetry"
        @log-again="handleLogAgain"
      />
      <InsightsView v-else-if="activeTab === 'insights'" />
      <GoalsView
        v-else-if="activeTab === 'goals'"
        @targets-updated="targets = $event"
      />
    </main>

    <TabBar :active="activeTab" @navigate="activeTab = $event" @log="openLog" />

    <LogSheet
      v-if="showLog"
      :initial-description="logPrefill"
      @close="closeLog"
      @submitted="handleMealSubmitted"
    />
  </div>
</template>

<style scoped>
.auth-screen { min-height: 100dvh; display: flex; align-items: center; justify-content: center; padding: var(--sp-4); }
.app-shell { max-width: var(--maxw); margin: 0 auto; min-height: 100dvh; }
.app-header { display: flex; align-items: center; justify-content: flex-end; gap: var(--sp-2); padding: var(--sp-2) var(--sp-4); }
.hdr-btn { background: none; border: none; font-size: var(--fs-md); color: var(--text-muted); padding: var(--sp-1) var(--sp-2); border-radius: var(--r-sm); }
.hdr-logout { font-size: var(--fs-sm); font-weight: 600; }
.content { padding: 0 var(--sp-4) calc(var(--tabbar-h) + var(--sp-6)); }
.passkey-prompt-overlay {
  position: fixed;
  top: var(--sp-4);
  left: 50%;
  transform: translateX(-50%);
  width: calc(100% - var(--sp-8));
  max-width: calc(var(--maxw) - var(--sp-8));
  z-index: 100;
}
</style>
