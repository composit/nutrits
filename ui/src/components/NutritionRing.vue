<script setup>
import { computed } from 'vue'

const props = defineProps({
  value: { type: Number, required: true },   // consumed, e.g. calories
  target: { type: Number, default: null },   // null when no goal set
  pct: { type: Number, default: null },      // 0..100 or null
  unit: { type: String, default: 'cal' },
})

const ringStyle = computed(() => {
  const filled = props.pct ?? 0
  return {
    background: `conic-gradient(var(--accent) 0 ${filled}%, var(--surface-2) ${filled}% 100%)`,
  }
})
const caption = computed(() =>
  props.target ? `of ${props.target} ${props.unit}` : props.unit
)
</script>

<template>
  <div class="ring" :style="ringStyle">
    <div class="inner">
      <b>{{ Math.round(value) }}</b>
      <span>{{ caption }}</span>
    </div>
  </div>
</template>

<style scoped>
.ring {
  width: 140px; height: 140px; border-radius: 50%;
  display: flex; align-items: center; justify-content: center; flex: 0 0 auto;
}
.inner {
  width: 108px; height: 108px; border-radius: 50%; background: var(--bg);
  display: flex; flex-direction: column; align-items: center; justify-content: center;
}
.inner b { font-size: var(--fs-xl); color: var(--text); line-height: 1; }
.inner span { font-size: var(--fs-xs); color: var(--text-muted); margin-top: 3px; }
</style>
