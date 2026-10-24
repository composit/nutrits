<script setup>
// Chip that marks a day as incomplete (not every meal logged) so Insights
// doesn't treat its totals as a full day's intake.
const props = defineProps({ incomplete: { type: Boolean, default: false } })
defineEmits(['toggle'])
</script>

<template>
  <button
    type="button"
    class="chip"
    :class="{ on: props.incomplete }"
    :aria-pressed="props.incomplete"
    title="Mark this day as missing some meals"
    @click="$emit('toggle', !props.incomplete)"
  >
    {{ props.incomplete ? 'Incomplete ✓' : 'Mark incomplete' }}
  </button>
</template>

<style scoped>
.chip { background: var(--surface-2); color: var(--text-muted); border: 1px solid var(--border); border-radius: var(--r-pill); padding: 2px var(--sp-3); font-size: var(--fs-xs); font-weight: 700; white-space: nowrap; }
.chip.on { background: var(--accent); border-color: var(--accent); color: #fff; }
</style>
