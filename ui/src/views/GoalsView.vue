<script setup>
import { ref, watch, onMounted } from 'vue'
import BaseButton from '../components/base/BaseButton.vue'
import { useUserGoals } from '../composables/useUserGoals.js'
import { useAuth } from '../stores/auth'

const emit = defineEmits(['targets-updated'])

const { goals, targets, loading, saving, error, loadGoals, saveGoals } = useUserGoals()
const { logout } = useAuth()

const text = ref('')
const form = ref({ calories: '', protein_g: '', carbs_g: '', fat_g: '' })
const savedMsg = ref('')

const toForm = (t) => ({
  calories: t?.calories ?? '', protein_g: t?.protein_g ?? '',
  carbs_g: t?.carbs_g ?? '', fat_g: t?.fat_g ?? '',
})
const toTargets = (f) => {
  const num = (v) => (v === '' || v === null ? null : Number(v))
  return { calories: num(f.calories), protein_g: num(f.protein_g), carbs_g: num(f.carbs_g), fat_g: num(f.fat_g) }
}

onMounted(async () => {
  await loadGoals()
  text.value = goals.value
  form.value = toForm(targets.value)
})
watch(goals, (g) => { text.value = g })
watch(targets, (t) => { form.value = toForm(t) })

const save = async () => {
  savedMsg.value = ''
  const t = toTargets(form.value)
  await saveGoals(text.value, t)
  savedMsg.value = 'Saved'
  emit('targets-updated', targets.value)
}
</script>

<template>
  <section class="view">
    <h1 class="view-title">Goals</h1>

    <h2 class="section-label">Daily targets</h2>
    <div class="grid">
      <label class="field"><span>Calories</span><input type="number" min="0" v-model="form.calories" placeholder="2000" /></label>
      <label class="field"><span>Protein (g)</span><input type="number" min="0" v-model="form.protein_g" placeholder="150" /></label>
      <label class="field"><span>Carbs (g)</span><input type="number" min="0" v-model="form.carbs_g" placeholder="220" /></label>
      <label class="field"><span>Fat (g)</span><input type="number" min="0" v-model="form.fat_g" placeholder="60" /></label>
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
