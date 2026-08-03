<script setup>
import { ref, onMounted } from 'vue'
import BaseButton from './base/BaseButton.vue'
import { listPasskeys, deletePasskey, renamePasskey } from '../services/api'
import { enrollPasskey } from '../composables/usePasskeys'

defineEmits(['close'])

const passkeys = ref([])
const busy = ref(false)
const error = ref('')
const webAuthnSupported = !!window.PublicKeyCredential

function formatDate(s) {
  return new Date(s).toLocaleDateString()
}

async function load() {
  try {
    const { data } = await listPasskeys()
    passkeys.value = data
  } catch {
    error.value = 'Could not load passkeys.'
  }
}
onMounted(load)

async function add() {
  busy.value = true
  error.value = ''
  try {
    await enrollPasskey(navigator.userAgentData?.platform || 'This device')
    await load()
  } catch (e) {
    if (e.name !== 'NotAllowedError') error.value = 'Could not add a passkey.'
  } finally {
    busy.value = false
  }
}

async function remove(id) {
  busy.value = true
  error.value = ''
  try {
    await deletePasskey(id)
    await load()
  } catch {
    error.value = 'Could not remove passkey.'
  } finally {
    busy.value = false
  }
}

const editingId = ref(null)
const editName = ref('')

function startRename(k) {
  editingId.value = k.id
  editName.value = k.name || ''
}

function cancelRename() {
  editingId.value = null
}

async function saveRename() {
  if (busy.value || editingId.value === null) return
  busy.value = true
  error.value = ''
  try {
    await renamePasskey(editingId.value, editName.value)
    editingId.value = null
    await load()
  } catch {
    error.value = 'Could not rename passkey.'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="backdrop" @click.self="$emit('close')">
    <div class="sheet">
      <div class="grip"></div>

      <header class="ap-head">
        <h2 class="title">Passkeys</h2>
        <button class="ap-close" aria-label="Close" @click="$emit('close')">✕</button>
      </header>

      <ul class="ap-list">
        <li v-for="k in passkeys" :key="k.id" class="ap-item">
          <div class="ap-info">
            <div v-if="editingId === k.id" class="ap-edit">
              <input
                v-model="editName"
                class="ap-input"
                aria-label="Passkey name"
                @keyup.enter="saveRename"
                @keyup.esc="cancelRename"
              >
              <button class="ap-rename" :disabled="busy" @click="saveRename">Save</button>
              <button class="ap-rename" :disabled="busy" @click="cancelRename">Cancel</button>
            </div>
            <div v-else class="ap-name">{{ k.name || 'Passkey' }}</div>
            <div class="ap-meta">
              Added {{ formatDate(k.created_at) }}
              <span v-if="k.last_used_at"> · Last used {{ formatDate(k.last_used_at) }}</span>
            </div>
          </div>
          <template v-if="editingId !== k.id">
            <button class="ap-rename" :disabled="busy" @click="startRename(k)">Rename</button>
            <button class="ap-remove" :disabled="busy" @click="remove(k.id)">Remove</button>
          </template>
        </li>
        <li v-if="!passkeys.length" class="ap-empty">No passkeys yet.</li>
      </ul>

      <BaseButton :disabled="busy || !webAuthnSupported" @click="add">Add a passkey</BaseButton>
      <p v-if="error" class="ap-error">⚠️ {{ error }}</p>
    </div>
  </div>
</template>

<style scoped>
.backdrop { position: fixed; inset: 0; background: rgba(0,0,0,0.35); display: flex; align-items: flex-end; z-index: 50; }
.sheet { background: var(--surface); width: 100%; max-width: var(--maxw); margin: 0 auto; border-radius: var(--r-lg) var(--r-lg) 0 0; padding: var(--sp-4) var(--sp-4) var(--sp-8); max-height: 92dvh; overflow-y: auto; }
.grip { width: 40px; height: 4px; border-radius: var(--r-pill); background: var(--border); margin: 0 auto var(--sp-4); }
.ap-head { display: flex; align-items: center; justify-content: space-between; margin-bottom: var(--sp-4); }
.title { font-size: var(--fs-lg); font-weight: 800; }
.ap-close { background: var(--surface-2); border: none; border-radius: 50%; width: 32px; height: 32px; font-size: var(--fs-md); color: var(--text-muted); display: flex; align-items: center; justify-content: center; }
.ap-list { list-style: none; margin-bottom: var(--sp-4); }
.ap-item { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-3); padding: var(--sp-3) 0; border-bottom: 1px solid var(--border); }
.ap-item:last-child { border-bottom: none; }
.ap-info { flex: 1; min-width: 0; }
.ap-name { font-size: var(--fs-md); font-weight: 600; }
.ap-meta { font-size: var(--fs-sm); color: var(--text-muted); margin-top: 2px; }
.ap-empty { padding: var(--sp-4) 0; color: var(--text-muted); font-size: var(--fs-sm); }
.ap-remove { background: var(--error-bg); color: var(--error); border: none; border-radius: var(--r-sm); padding: var(--sp-2) var(--sp-3); font-size: var(--fs-sm); font-weight: 600; white-space: nowrap; flex-shrink: 0; }
.ap-remove:disabled { opacity: 0.5; cursor: not-allowed; }
.ap-rename { background: none; border: none; color: var(--text-muted); font-size: var(--fs-sm); font-weight: 600; padding: var(--sp-2); white-space: nowrap; flex-shrink: 0; }
.ap-rename:disabled { opacity: 0.5; cursor: not-allowed; }
.ap-edit { display: flex; align-items: center; gap: var(--sp-2); }
.ap-input { flex: 1; min-width: 0; font-size: var(--fs-md); font-weight: 600; padding: var(--sp-2); border: 1px solid var(--border); border-radius: var(--r-sm); background: var(--surface); color: inherit; }
.ap-error { color: var(--error); font-size: var(--fs-sm); margin-top: var(--sp-3); }
</style>
