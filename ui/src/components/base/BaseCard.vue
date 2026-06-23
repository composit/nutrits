<template>
  <div class="card"><slot /></div>
</template>

<style scoped>
.card {
  background: var(--surface);
  border-radius: var(--r-md);
  box-shadow: var(--shadow-sm);
  padding: var(--sp-4);
}
</style>
