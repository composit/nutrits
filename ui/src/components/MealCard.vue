<script setup>
import { ref, computed } from 'vue'

const props = defineProps({
  meal: { type: Object, required: true },
})
defineEmits(['delete', 'retry', 'log-again'])

const expanded = ref(false)
const toggle = () => { expanded.value = !expanded.value }

const time = computed(() => {
  if (!props.meal.eaten_at) return ''
  return new Date(props.meal.eaten_at).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })
})
const calories = computed(() => Math.round(props.meal.nutrition?.calories || 0))
const isCompleted = computed(() => props.meal.status === 'completed')
const isFailed = computed(() => props.meal.status === 'failed')
const isPending = computed(() => props.meal.status === 'pending' || props.meal.status === 'analyzing')
</script>

<template>
  <div class="meal" @click="toggle">
    <div class="thumb" :class="{ ph: !meal.image_url }">
      <img v-if="meal.image_url" :src="meal.image_url" alt="meal" loading="lazy" />
    </div>
    <div class="body">
      <b class="desc">{{ meal.meal_description }}</b>
      <span class="time">
        {{ time }}
        <span v-if="isPending" class="badge">Analyzing…</span>
        <span v-else-if="isFailed" class="badge badge--fail">Failed</span>
      </span>
    </div>
    <div class="cal" v-if="isCompleted">{{ calories }}</div>
    <div class="cal cal--muted" v-else>—</div>

    <div class="details" v-if="expanded" @click.stop>
      <p v-if="isCompleted" class="analysis">{{ meal.analysis }}</p>
      <p v-else-if="isFailed" class="analysis err">{{ meal.error_message || 'Analysis failed.' }}</p>
      <p v-else class="analysis">Analysis in progress…</p>
      <div class="actions">
        <button class="link" @click="$emit('log-again', meal.meal_description)">Log again</button>
        <button v-if="isFailed" class="link" @click="$emit('retry', meal.id)">Retry</button>
        <button class="link danger" @click="$emit('delete', meal.id)">Delete</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.meal {
  background: var(--surface); border-radius: var(--r-md); box-shadow: var(--shadow-sm);
  padding: var(--sp-3) var(--sp-4); display: grid;
  grid-template-columns: 48px 1fr auto; align-items: center; gap: var(--sp-3);
}
.thumb { width: 48px; height: 48px; border-radius: var(--r-sm); overflow: hidden; background: var(--surface-2); }
.thumb img { width: 100%; height: 100%; object-fit: cover; }
.body { min-width: 0; }
.desc { font-size: var(--fs-md); color: var(--text); display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.time { font-size: var(--fs-xs); color: var(--text-muted); display: flex; gap: var(--sp-2); align-items: center; }
.badge { background: var(--surface-2); color: var(--text-muted); border-radius: var(--r-pill); padding: 1px 8px; font-size: 11px; }
.badge--fail { background: var(--error-bg); color: var(--error); }
.cal { font-size: var(--fs-md); font-weight: 800; color: var(--accent); }
.cal--muted { color: var(--text-muted); }
.details { grid-column: 1 / -1; border-top: 1px solid var(--border); padding-top: var(--sp-3); }
.analysis { font-size: var(--fs-sm); color: var(--text); }
.analysis.err { color: var(--error); }
.actions { display: flex; gap: var(--sp-4); margin-top: var(--sp-2); }
.link { background: none; border: none; color: var(--text-muted); font-size: var(--fs-sm); font-weight: 600; }
.link.danger { color: var(--error); }
</style>
