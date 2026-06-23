<script setup>
import { computed } from 'vue'

const props = defineProps({
  label: { type: String, required: true },
  value: { type: Number, required: true },
  target: { type: Number, default: null },
  unit: { type: String, default: 'g' },
  pct: { type: Number, default: null },
  color: { type: String, default: 'var(--macro-protein)' },
})

const widthStyle = computed(() => ({ width: `${props.pct ?? 0}%`, background: props.color }))
const caption = computed(() =>
  props.target
    ? `${Math.round(props.value)} / ${props.target}${props.unit}`
    : `${Math.round(props.value)}${props.unit}`
)
</script>

<template>
  <div class="macro">
    <small>{{ label }} {{ caption }}</small>
    <div class="bar"><i :style="widthStyle"></i></div>
  </div>
</template>

<style scoped>
.macro { display: flex; flex-direction: column; gap: var(--sp-1); }
.macro small { font-size: var(--fs-sm); color: var(--text-muted); }
.bar { height: 10px; border-radius: var(--r-sm); background: var(--surface-2); overflow: hidden; }
.bar i { display: block; height: 100%; border-radius: var(--r-sm); transition: width 0.3s ease; }
</style>
