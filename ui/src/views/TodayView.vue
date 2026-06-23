<script setup>
import { computed } from 'vue'
import NutritionRing from '../components/NutritionRing.vue'
import MacroBar from '../components/MacroBar.vue'
import MealCard from '../components/MealCard.vue'
import { mealsForLocalDay, sumNutrition, progressPct } from '../utils/nutrition.js'

const props = defineProps({
  meals: { type: Array, default: () => [] },
  targets: { type: Object, default: null }, // { calories, protein_g, carbs_g, fat_g } or null
})
defineEmits(['log', 'delete', 'retry'])

const todayMeals = computed(() => {
  const today = new Date()
  const same = (m) => m.eaten_at && new Date(m.eaten_at).toDateString() === today.toDateString()
  return (props.meals || []).filter(same).sort((a, b) => new Date(b.eaten_at) - new Date(a.eaten_at))
})
const totals = computed(() => sumNutrition(mealsForLocalDay(props.meals)))
const t = computed(() => props.targets || {})
</script>

<template>
  <section class="view">
    <h1 class="view-title">Today</h1>

    <div class="summary">
      <NutritionRing
        :value="totals.calories"
        :target="t.calories || null"
        :pct="progressPct(totals.calories, t.calories)"
        unit="cal"
      />
      <div class="macros">
        <MacroBar label="Protein" :value="totals.protein_g" :target="t.protein_g || null"
                  :pct="progressPct(totals.protein_g, t.protein_g)" color="var(--macro-protein)" />
        <MacroBar label="Carbs" :value="totals.carbohydrates_g" :target="t.carbs_g || null"
                  :pct="progressPct(totals.carbohydrates_g, t.carbs_g)" color="var(--macro-carbs)" />
        <MacroBar label="Fat" :value="totals.fat_g" :target="t.fat_g || null"
                  :pct="progressPct(totals.fat_g, t.fat_g)" color="var(--macro-fat)" />
      </div>
    </div>

    <h2 class="section-label">Today's meals</h2>
    <div v-if="todayMeals.length" class="meal-list">
      <MealCard v-for="m in todayMeals" :key="m.id" :meal="m"
                @delete="$emit('delete', $event)" @retry="$emit('retry', $event)" />
    </div>
    <div v-else class="empty">
      <p>No meals logged today.</p>
      <button class="empty-cta" @click="$emit('log')">＋ Log your first meal</button>
    </div>
  </section>
</template>

<style scoped>
.view-title { font-size: var(--fs-2xl); font-weight: 800; margin-bottom: var(--sp-4); }
.summary { display: flex; gap: var(--sp-6); align-items: center; margin-bottom: var(--sp-6); }
.macros { display: flex; flex-direction: column; gap: var(--sp-3); flex: 1; }
.section-label { font-size: var(--fs-xs); text-transform: uppercase; letter-spacing: 0.06em; color: var(--text-muted); font-weight: 700; margin-bottom: var(--sp-3); }
.meal-list { display: flex; flex-direction: column; gap: var(--sp-3); }
.empty { text-align: center; color: var(--text-muted); padding: var(--sp-8) 0; }
.empty-cta { margin-top: var(--sp-3); background: var(--accent); color: #fff; border: none; border-radius: var(--r-md); padding: var(--sp-3) var(--sp-6); font-weight: 700; }
</style>
