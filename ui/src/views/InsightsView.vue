<script setup>
import { ref } from 'vue'
import BaseButton from '../components/base/BaseButton.vue'
import { chatMealHistory } from '../services/api'

const question = ref('')
const lastQuestion = ref('')
const answer = ref('')
const isLoading = ref(false)
const error = ref('')

const ask = async () => {
  if (!question.value.trim()) return
  isLoading.value = true
  error.value = ''
  lastQuestion.value = question.value
  try {
    const { data } = await chatMealHistory({ question: question.value })
    answer.value = data.response ?? ''
    question.value = ''
  } catch (e) {
    error.value = e.message || 'Could not get an answer. Please try again.'
  } finally {
    isLoading.value = false
  }
}
</script>

<template>
  <section class="view">
    <h1 class="view-title">Insights</h1>
    <p class="sub">Ask about your eating patterns.</p>

    <textarea v-model="question" rows="3" class="textarea" :disabled="isLoading"
              placeholder="e.g., How has my protein intake been this week?"></textarea>
    <BaseButton variant="primary" block :disabled="isLoading || !question.trim()" @click="ask">
      {{ isLoading ? 'Thinking…' : 'Ask' }}
    </BaseButton>

    <p v-if="error" class="error">⚠️ {{ error }}</p>

    <div v-if="answer" class="answer">
      <p class="q">{{ lastQuestion }}</p>
      <p class="a">{{ answer }}</p>
    </div>
  </section>
</template>

<style scoped>
.view-title { font-size: var(--fs-2xl); font-weight: 800; margin-bottom: var(--sp-2); }
.sub { color: var(--text-muted); margin-bottom: var(--sp-4); }
.textarea { width: 100%; border: 1px solid var(--border); border-radius: var(--r-md); padding: var(--sp-3); font-size: var(--fs-md); background: var(--surface); color: var(--text); margin-bottom: var(--sp-3); }
.textarea:focus { outline: none; border-color: var(--accent); }
.error { color: var(--error); font-size: var(--fs-sm); margin-top: var(--sp-3); }
.answer { margin-top: var(--sp-6); }
.answer .q { font-weight: 700; margin-bottom: var(--sp-2); }
.answer .a { background: var(--surface); border-radius: var(--r-md); box-shadow: var(--shadow-sm); padding: var(--sp-4); white-space: pre-wrap; }
</style>
