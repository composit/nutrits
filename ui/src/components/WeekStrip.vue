<script setup>
import { computed } from 'vue'
import { sumNutrition } from '../utils/nutrition.js'

const props = defineProps({
  meals: { type: Array, default: () => [] },
  selected: { type: String, default: '' }, // YYYY-MM-DD
})
defineEmits(['select'])

const dayKey = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`

const days = computed(() => {
  const out = []
  const today = new Date()
  for (let i = 6; i >= 0; i--) {
    const d = new Date(today)
    d.setDate(today.getDate() - i)
    const key = dayKey(d)
    const dayMeals = props.meals.filter(
      (m) => m.status === 'completed' && m.eaten_at && dayKey(new Date(m.eaten_at)) === key
    )
    out.push({
      key,
      name: d.toLocaleDateString([], { weekday: 'short' }),
      date: d.getDate(),
      calories: Math.round(sumNutrition(dayMeals).calories),
    })
  }
  return out
})
</script>

<template>
  <div class="strip">
    <button
      v-for="d in days" :key="d.key"
      class="day" :class="{ on: selected === d.key }"
      @click="$emit('select', d.key)"
    >
      <span class="name">{{ d.name }}</span>
      <span class="num">{{ d.date }}</span>
      <span class="cal">{{ d.calories }}</span>
    </button>
  </div>
</template>

<style scoped>
.strip { display: flex; gap: var(--sp-2); overflow-x: auto; padding-bottom: var(--sp-2); -webkit-overflow-scrolling: touch; }
.day { flex: 0 0 auto; width: 60px; background: var(--surface); border: 1px solid var(--border); border-radius: var(--r-md); padding: var(--sp-2); display: flex; flex-direction: column; align-items: center; gap: 2px; }
.day.on { border-color: var(--accent); background: var(--surface-2); }
.name { font-size: 11px; color: var(--text-muted); }
.num { font-size: var(--fs-md); font-weight: 700; color: var(--text); }
.cal { font-size: 11px; color: var(--accent); font-weight: 700; }
</style>
