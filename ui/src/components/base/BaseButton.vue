<script setup>
defineProps({
  variant: { type: String, default: 'primary' }, // primary | ghost | danger
  block: { type: Boolean, default: false },
  disabled: { type: Boolean, default: false },
})
</script>

<template>
  <button class="btn" :class="[`btn--${variant}`, { 'btn--block': block }]" :disabled="disabled">
    <slot />
  </button>
</template>

<style scoped>
.btn {
  border: none;
  border-radius: var(--r-md);
  padding: var(--sp-3) var(--sp-6);
  font-size: var(--fs-md);
  font-weight: 700;
  transition: transform 0.12s ease, opacity 0.12s ease;
}
.btn:active { transform: translateY(1px); }
.btn:disabled { opacity: 0.5; cursor: not-allowed; }
.btn--block { width: 100%; }
.btn--primary { background: var(--accent); color: #fff; box-shadow: var(--shadow-sm); }
.btn--ghost { background: var(--surface-2); color: var(--text); }
.btn--danger { background: var(--error-bg); color: var(--error); }
</style>
