<script setup>
import { ref, watch, onMounted, computed } from 'vue'
import BaseButton from '../components/base/BaseButton.vue'
import { useUserGoals } from '../composables/useUserGoals.js'
import { useAuth } from '../stores/auth'
import { NUTRIENTS, NUTRIENT_BY_KEY } from '../utils/nutrients.js'

const emit = defineEmits(['targets-updated'])

const { goals, targets, loading, saving, error, loadGoals, saveGoals } = useUserGoals()
const { logout } = useAuth()

const text = ref('')
const savedMsg = ref('')
// rows: ordered list of { key, value } the user is targeting.
const rows = ref([])
const pickKey = ref('')

// Build rows from a targets map, in canonical registry order.
const rowsFromTargets = (tg) =>
  NUTRIENTS.filter((n) => tg && tg[n.key] != null).map((n) => ({ key: n.key, value: String(tg[n.key]) }))

const available = computed(() =>
  NUTRIENTS.filter((n) => !rows.value.some((r) => r.key === n.key)),
)

const meta = (key) => NUTRIENT_BY_KEY[key]

const addTarget = () => {
  if (!pickKey.value) return
  rows.value.push({ key: pickKey.value, value: '' })
  pickKey.value = ''
}
const removeTarget = (key) => {
  rows.value = rows.value.filter((r) => r.key !== key)
}

const toTargets = () => {
  const out = {}
  for (const r of rows.value) {
    const v = r.value === '' || r.value === null ? null : Number(r.value)
    if (v != null && v > 0) out[r.key] = Math.round(v)
  }
  return out
}

onMounted(async () => {
  await loadGoals()
  text.value = goals.value
  rows.value = rowsFromTargets(targets.value)
})
watch(goals, (g) => { text.value = g })
watch(targets, (tg) => { rows.value = rowsFromTargets(tg) })

const save = async () => {
  savedMsg.value = ''
  await saveGoals(text.value, toTargets())
  savedMsg.value = 'Saved'
  emit('targets-updated', targets.value)
}
</script>

<template>
  <section class="view">
    <h1 class="view-title">Goals</h1>

    <h2 class="section-label">Daily targets</h2>
    <div class="targets">
      <div v-for="r in rows" :key="r.key" class="target-row">
        <label class="field">
          <span>{{ meta(r.key).label }} ({{ meta(r.key).unit }})</span>
          <input type="number" min="0" :max="meta(r.key).max" v-model="r.value" placeholder="0" />
        </label>
        <button type="button" class="remove" @click="removeTarget(r.key)" aria-label="Remove target">✕</button>
      </div>

      <div v-if="available.length" class="add-row">
        <select v-model="pickKey" class="picker">
          <option value="">Add a target…</option>
          <option v-for="n in available" :key="n.key" :value="n.key">{{ n.label }} ({{ n.unit }})</option>
        </select>
        <button type="button" class="add" :disabled="!pickKey" @click="addTarget">Add</button>
      </div>
    </div>

    <h2 class="section-label">Notes &amp; priorities</h2>
    <textarea v-model="text" rows="5" class="textarea" maxlength="2000"
              placeholder="e.g., Losing weight while keeping protein high; mild dairy intolerance."></textarea>

    <p v-if="error" class="error">{{ error }}</p>

    <div class="actions">
      <BaseButton variant="primary" :disabled="saving || loading" @click="save">
        {{ saving ? 'Saving…' : 'Save' }}
      </BaseButton>
      <span v-if="savedMsg" class="saved">{{ savedMsg }}</span>
    </div>

    <button class="signout" @click="logout">Sign out</button>
  </section>
</template>

<style scoped>
.view-title { font-size: var(--fs-2xl); font-weight: 800; margin-bottom: var(--sp-4); }
.section-label { font-size: var(--fs-xs); text-transform: uppercase; letter-spacing: 0.06em; color: var(--text-muted); font-weight: 700; margin: var(--sp-4) 0 var(--sp-3); }
.grid { display: grid; grid-template-columns: 1fr 1fr; gap: var(--sp-3); }
.targets { display: flex; flex-direction: column; gap: var(--sp-3); }
.target-row { display: flex; align-items: flex-end; gap: var(--sp-3); }
.target-row .field { flex: 1; }
.remove { background: none; border: none; color: var(--error); font-size: var(--fs-md); padding: var(--sp-3); }
.add-row { display: flex; gap: var(--sp-3); align-items: center; }
.picker { flex: 1; border: 1px solid var(--border); border-radius: var(--r-md); padding: var(--sp-3); font-size: var(--fs-md); background: var(--surface); color: var(--text); }
.add { background: var(--accent); color: #fff; border: none; border-radius: var(--r-md); padding: var(--sp-3) var(--sp-4); font-weight: 700; }
.add:disabled { opacity: 0.5; }
.field { display: flex; flex-direction: column; gap: var(--sp-1); font-size: var(--fs-sm); color: var(--text-muted); }
.field input { border: 1px solid var(--border); border-radius: var(--r-md); padding: var(--sp-3); font-size: var(--fs-md); background: var(--surface); color: var(--text); }
.field input:focus { outline: none; border-color: var(--accent); }
.textarea { width: 100%; border: 1px solid var(--border); border-radius: var(--r-md); padding: var(--sp-3); font-size: var(--fs-md); background: var(--surface); color: var(--text); }
.textarea:focus { outline: none; border-color: var(--accent); }
.error { color: var(--error); font-size: var(--fs-sm); margin-top: var(--sp-3); }
.actions { display: flex; align-items: center; gap: var(--sp-4); margin-top: var(--sp-4); }
.saved { color: var(--success); font-size: var(--fs-sm); }
.signout { margin-top: var(--sp-8); background: none; border: none; color: var(--error); font-weight: 600; }
</style>
