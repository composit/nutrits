<script setup>
defineProps({ active: { type: String, required: true } })
defineEmits(['navigate', 'log'])

const tabs = [
  { id: 'today', icon: '🏠', label: 'Today' },
  { id: 'history', icon: '📅', label: 'History' },
  { id: 'insights', icon: '💬', label: 'Insights' },
  { id: 'goals', icon: '🎯', label: 'Goals' },
]
</script>

<template>
  <nav class="tabbar">
    <button
      v-for="t in tabs.slice(0, 2)" :key="t.id"
      class="tab" :class="{ on: active === t.id }"
      @click="$emit('navigate', t.id)"
    >
      <span class="ic">{{ t.icon }}</span>{{ t.label }}
    </button>

    <button class="fab" aria-label="Log a meal" @click="$emit('log')">＋</button>

    <button
      v-for="t in tabs.slice(2)" :key="t.id"
      class="tab" :class="{ on: active === t.id }"
      @click="$emit('navigate', t.id)"
    >
      <span class="ic">{{ t.icon }}</span>{{ t.label }}
    </button>
  </nav>
</template>

<style scoped>
.tabbar {
  position: fixed; bottom: 0; left: 0; right: 0; height: var(--tabbar-h);
  max-width: var(--maxw); margin: 0 auto;
  background: var(--surface); border-top: 1px solid var(--border);
  display: flex; align-items: center; justify-content: space-around;
  padding-bottom: env(safe-area-inset-bottom);
}
.tab {
  background: none; border: none; flex: 1;
  display: flex; flex-direction: column; align-items: center; gap: 3px;
  font-size: 11px; color: var(--text-muted);
}
.tab.on { color: var(--accent); }
.tab .ic { font-size: 21px; line-height: 1; }
.fab {
  width: 58px; height: 58px; border-radius: 50%; background: var(--accent); color: #fff;
  border: none; font-size: 30px; font-weight: 300; flex: 0 0 auto;
  box-shadow: 0 6px 18px rgba(239, 138, 77, 0.5);
  display: flex; align-items: center; justify-content: center;
  transform: translateY(-14px);
}
</style>
