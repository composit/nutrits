<template>
  <div class="passkey-prompt">
    <p class="pp-title">Add a passkey for faster sign-in</p>
    <p class="pp-sub">Use Face ID, Touch ID, or your device PIN next time.</p>
    <div class="pp-actions">
      <BaseButton :disabled="busy" @click="add">Add a passkey</BaseButton>
      <button class="pp-skip" :disabled="busy" @click="$emit('dismiss')">Not now</button>
    </div>
    <p v-if="error" class="pp-error">⚠️ {{ error }}</p>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import BaseButton from './base/BaseButton.vue'
import { enrollPasskey } from '../composables/usePasskeys'

const emit = defineEmits(['done', 'dismiss'])
const busy = ref(false)
const error = ref('')

async function add() {
  busy.value = true
  error.value = ''
  try {
    await enrollPasskey(defaultPasskeyName())
    emit('done')
  } catch (e) {
    if (e.name === 'NotAllowedError') {
      emit('dismiss') // user cancelled the browser dialog
      return
    }
    error.value = 'Could not add a passkey. You can try again later from your account.'
  } finally {
    busy.value = false
  }
}

function defaultPasskeyName() {
  return navigator.userAgentData?.platform || 'This device'
}
</script>

<style scoped>
.passkey-prompt {
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--r-lg);
  padding: var(--sp-4) var(--sp-6);
  box-shadow: var(--shadow-md);
  display: flex;
  flex-direction: column;
  gap: var(--sp-3);
}

.pp-title {
  font-size: var(--fs-md);
  font-weight: 700;
  color: var(--text);
}

.pp-sub {
  font-size: var(--fs-sm);
  color: var(--text-muted);
}

.pp-actions {
  display: flex;
  align-items: center;
  gap: var(--sp-4);
}

.pp-skip {
  background: none;
  border: none;
  color: var(--text-muted);
  font-size: var(--fs-sm);
  font-weight: 600;
  cursor: pointer;
  padding: 0;
}

.pp-skip:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.pp-error {
  font-size: var(--fs-sm);
  color: var(--error);
  background: var(--error-bg);
  border-radius: var(--r-sm);
  padding: var(--sp-2) var(--sp-3);
}
</style>
