<script setup>
import { ref, computed } from 'vue'
import WeekStrip from '../components/WeekStrip.vue'
import MealCard from '../components/MealCard.vue'
import { sumNutrition } from '../utils/nutrition.js'

const props = defineProps({ meals: { type: Array, default: () => [] } })
defineEmits(['delete', 'retry', 'log-again'])

const dayKey = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
const selected = ref(dayKey(new Date()))

const dayMeals = computed(() =>
  props.meals
    .filter((m) => m.eaten_at && dayKey(new Date(m.eaten_at)) === selected.value)
    .sort((a, b) => new Date(b.eaten_at) - new Date(a.eaten_at))
)
const totals = computed(() => sumNutrition(dayMeals.value.filter((m) => m.status === 'completed')))
const heading = computed(() => {
  const [y, mo, d] = selected.value.split('-').map(Number)
  return new Date(y, mo - 1, d).toLocaleDateString([], { weekday: 'long', month: 'short', day: 'numeric' })
})
</script>

<template>
  <section class="view">
    <h1 class="view-title">History</h1>
    <WeekStrip :meals="meals" :selected="selected" @select="selected = $event" />

    <div class="day-head">
      <h2>{{ heading }}</h2>
      <span class="total">{{ Math.round(totals.calories) }} cal</span>
    </div>

    <div v-if="dayMeals.length" class="meal-list">
      <MealCard v-for="m in dayMeals" :key="m.id" :meal="m"
                @delete="$emit('delete', $event)" @retry="$emit('retry', $event)"
                @log-again="$emit('log-again', $event)" />
    </div>
    <p v-else class="empty">No meals logged this day.</p>
  </section>
</template>

<style scoped>
.view-title { font-size: var(--fs-2xl); font-weight: 800; margin-bottom: var(--sp-4); }
.day-head { display: flex; justify-content: space-between; align-items: baseline; margin: var(--sp-6) 0 var(--sp-3); }
.day-head h2 { font-size: var(--fs-lg); font-weight: 700; }
.total { font-size: var(--fs-md); font-weight: 800; color: var(--accent); }
.meal-list { display: flex; flex-direction: column; gap: var(--sp-3); }
.empty { color: var(--text-muted); padding: var(--sp-6) 0; }
</style>
