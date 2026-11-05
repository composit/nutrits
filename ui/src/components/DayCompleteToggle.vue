<script setup>
// Chip that marks a day as complete (every meal logged). Days are incomplete by
// default, so Insights only treats marked days' totals as a full day's intake.
const props = defineProps({ complete: { type: Boolean, default: false } })
defineEmits(['toggle'])
</script>

<template>
  <button
    type="button"
    class="chip"
    :class="{ on: props.complete }"
    :aria-pressed="props.complete"
    title="Mark this day as having every meal logged"
    @click="$emit('toggle', !props.complete)"
  >
    {{ props.complete ? 'Complete ✓' : 'Mark complete' }}
  </button>
</template>

<style scoped>
.chip { background: var(--surface-2); color: var(--text-muted); border: 1px solid var(--border); border-radius: var(--r-pill); padding: 2px var(--sp-3); font-size: var(--fs-xs); font-weight: 700; white-space: nowrap; }
.chip.on { background: var(--accent); border-color: var(--accent); color: #fff; }
</style>
