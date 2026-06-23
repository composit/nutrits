<script setup>
import { ref, reactive, onMounted } from 'vue'
import BaseButton from './base/BaseButton.vue'
import { submitMealForAnalysis, waitForMealAnalysis } from '../services/api'
import { useMealImage } from '../composables/useMealImage'

const emit = defineEmits(['close', 'submitted', 'analyzed', 'failed'])

const description = ref('')
const dateTime = ref('')
const isLoading = ref(false)
const error = ref('')
const image = reactive(useMealImage())
const fileInput = ref(null)

const nowLocal = () => {
  const d = new Date()
  d.setMinutes(d.getMinutes() - d.getTimezoneOffset())
  return d.toISOString().slice(0, 16)
}
onMounted(() => { dateTime.value = nowLocal() })

const pickFile = () => fileInput.value?.click()
const onFile = async (e) => {
  const f = e.target.files?.[0]
  if (!f) return
  const desc = await image.selectFile(f, description.value)
  if (desc) description.value = description.value ? `${description.value}\n\n${desc}` : desc
  e.target.value = ''
}

const submit = async () => {
  if (!description.value.trim()) return
  isLoading.value = true
  error.value = ''
  // Tracks whether the meal row exists yet. Once it does, the sheet has closed,
  // so a later poll failure must be surfaced on the card — not in this (unmounted) sheet.
  let mealId = null
  try {
    const eatenAt = new Date(dateTime.value).toISOString()
    const payload = { description: description.value, eaten_at: eatenAt }
    if (image.s3Key) payload.image_s3_key = image.s3Key
    const start = await submitMealForAnalysis(payload)
    const { meal_id, job_id } = start.data
    mealId = meal_id

    const pending = {
      id: meal_id, meal_description: description.value, eaten_at: eatenAt,
      status: 'pending', nutrition: null, image_url: image.previewUrl || null,
    }
    emit('submitted', pending)
    emit('close')

    const result = await waitForMealAnalysis(job_id)
    emit('analyzed', { id: meal_id, ...result.data })
  } catch (e) {
    const message = e.message || 'Something went wrong. Please try again.'
    if (mealId !== null) {
      // Submit succeeded and the sheet already closed; mark the pending card failed.
      emit('failed', { id: mealId, error: message })
    } else {
      error.value = message
    }
  } finally {
    isLoading.value = false
  }
}
</script>

<template>
  <div class="backdrop" @click.self="$emit('close')">
    <div class="sheet">
      <div class="grip"></div>
      <h2 class="title">Log a meal</h2>

      <div class="photo">
        <BaseButton v-if="!image.previewUrl" variant="ghost" @click="pickFile" :disabled="isLoading">📷 Add photo</BaseButton>
        <div v-else class="preview">
          <img :src="image.previewUrl" alt="meal photo" />
          <button class="remove" aria-label="Remove photo" @click="image.reset()" :disabled="isLoading">✕</button>
          <div v-if="image.stage === 'uploading'" class="stage">Uploading…</div>
          <div v-else-if="image.stage === 'describing'" class="stage">Looking at your photo…</div>
        </div>
        <input ref="fileInput" type="file" accept="image/jpeg,image/png,image/webp" hidden @change="onFile" />
      </div>

      <label class="label" for="log-description">What did you eat?</label>
      <textarea id="log-description" v-model="description" class="textarea" rows="4" :disabled="isLoading"
                placeholder="e.g., Grilled chicken with broccoli and quinoa, medium portion"></textarea>

      <label class="label" for="log-datetime">When?</label>
      <input id="log-datetime" v-model="dateTime" type="datetime-local" class="input" :disabled="isLoading" />

      <p v-if="error" class="error">⚠️ {{ error }}</p>

      <BaseButton variant="primary" block :disabled="isLoading || !description.trim() || image.stage === 'uploading' || image.stage === 'describing'" @click="submit">
        {{ isLoading ? 'Analyzing…' : '🔍 Analyze nutrition' }}
      </BaseButton>
    </div>
  </div>
</template>

<style scoped>
.backdrop { position: fixed; inset: 0; background: rgba(0,0,0,0.35); display: flex; align-items: flex-end; z-index: 50; }
.sheet { background: var(--surface); width: 100%; max-width: var(--maxw); margin: 0 auto; border-radius: var(--r-lg) var(--r-lg) 0 0; padding: var(--sp-4) var(--sp-4) var(--sp-8); max-height: 92dvh; overflow-y: auto; }
.grip { width: 40px; height: 4px; border-radius: var(--r-pill); background: var(--border); margin: 0 auto var(--sp-4); }
.title { font-size: var(--fs-lg); font-weight: 800; margin-bottom: var(--sp-4); }
.photo { margin-bottom: var(--sp-4); }
.preview { position: relative; width: 100%; border-radius: var(--r-md); overflow: hidden; }
.preview img { width: 100%; display: block; }
.remove { position: absolute; top: var(--sp-2); right: var(--sp-2); background: rgba(0,0,0,0.5); color: #fff; border: none; border-radius: 50%; width: 28px; height: 28px; }
.stage { position: absolute; bottom: 0; left: 0; right: 0; background: rgba(0,0,0,0.55); color: #fff; font-size: var(--fs-sm); padding: var(--sp-2); text-align: center; }
.label { display: block; font-size: var(--fs-sm); font-weight: 600; color: var(--text-muted); margin: var(--sp-3) 0 var(--sp-2); }
.textarea, .input { width: 100%; border: 1px solid var(--border); border-radius: var(--r-md); padding: var(--sp-3); font-size: var(--fs-md); background: var(--bg); color: var(--text); }
.textarea:focus, .input:focus { outline: none; border-color: var(--accent); }
.error { color: var(--error); font-size: var(--fs-sm); margin: var(--sp-3) 0; }
</style>
