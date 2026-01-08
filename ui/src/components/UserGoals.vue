<template>
  <div class="goals-panel">
    <div class="goals-content">
      <div class="goals-header">
        <h3 class="goals-title">Your Nutrition Goals</h3>
        <span class="char-count" :class="{ 'near-limit': charCount > 1800 }">
          {{ charCount }} / 2000
        </span>
      </div>

      <p class="goals-subtitle">
        Describe your nutrition goals and priorities. The AI will consider these when analyzing your meals.
      </p>

      <textarea
        v-model="editableGoals"
        class="goals-textarea"
        placeholder="e.g., I'm trying to lose weight and build muscle. I want to eat around 2000 calories per day with high protein (150g+). I'm avoiding added sugars and trying to increase my fiber intake. I have a mild dairy intolerance."
        rows="4"
        :disabled="saving"
        maxlength="2000"
      ></textarea>

      <div class="goals-actions">
        <button
          @click="handleSave"
          class="save-btn"
          :disabled="saving || !hasChanges"
          :class="{ 'loading': saving }"
        >
          <span v-if="saving" class="loading-spinner"></span>
          {{ saving ? 'Saving...' : 'Save Goals' }}
        </button>

        <span v-if="savedMessage" class="saved-message">
          {{ savedMessage }}
        </span>
      </div>

      <div v-if="error" class="error-message">
        {{ error }}
      </div>
    </div>
  </div>
</template>

<script>
import { ref, computed, watch, onMounted } from 'vue'
import { useUserGoals } from '../composables/useUserGoals'

export default {
  name: 'UserGoals',
  setup() {
    const { goals, loading, saving, error, loadGoals, saveGoals } = useUserGoals()
    const editableGoals = ref('')
    const savedMessage = ref('')

    const charCount = computed(() => editableGoals.value.length)

    const hasChanges = computed(() => editableGoals.value !== goals.value)

    // Load goals on mount
    onMounted(async () => {
      try {
        await loadGoals()
        editableGoals.value = goals.value
      } catch (err) {
        // Error is handled by composable
      }
    })

    // Sync editableGoals when goals are loaded
    watch(goals, (newGoals) => {
      if (!hasChanges.value) {
        editableGoals.value = newGoals
      }
    })

    const handleSave = async () => {
      savedMessage.value = ''
      try {
        await saveGoals(editableGoals.value)
        savedMessage.value = 'Saved!'
        setTimeout(() => {
          savedMessage.value = ''
        }, 3000)
      } catch (err) {
        // Error is handled by composable
      }
    }

    return {
      editableGoals,
      saving,
      error,
      charCount,
      hasChanges,
      savedMessage,
      handleSave
    }
  }
}
</script>

<style scoped>
.goals-panel {
  background: rgba(255, 255, 255, 0.95);
  border-bottom: 1px solid rgba(102, 126, 234, 0.2);
  overflow: hidden;
}

.goals-content {
  max-width: 800px;
  margin: 0 auto;
  padding: 1.5rem 2rem;
}

.goals-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 0.5rem;
}

.goals-title {
  font-size: 1.25rem;
  font-weight: 600;
  color: #333;
  margin: 0;
}

.char-count {
  font-size: 0.85rem;
  color: #888;
}

.char-count.near-limit {
  color: #e67700;
}

.goals-subtitle {
  color: #666;
  font-size: 0.9rem;
  margin-bottom: 1rem;
  line-height: 1.5;
}

.goals-textarea {
  width: 100%;
  padding: 1rem;
  border: 2px solid #e1e5e9;
  border-radius: 12px;
  font-size: 1rem;
  font-family: inherit;
  line-height: 1.5;
  resize: vertical;
  transition: border-color 0.3s ease, box-shadow 0.3s ease;
  min-height: 100px;
}

.goals-textarea:focus {
  outline: none;
  border-color: #667eea;
  box-shadow: 0 0 0 3px rgba(102, 126, 234, 0.1);
}

.goals-textarea:disabled {
  background-color: #f8f9fa;
  cursor: not-allowed;
}

.goals-textarea::placeholder {
  color: #aaa;
  font-style: italic;
}

.goals-actions {
  display: flex;
  align-items: center;
  gap: 1rem;
  margin-top: 1rem;
}

.save-btn {
  padding: 0.75rem 1.5rem;
  background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
  color: white;
  border: none;
  border-radius: 10px;
  font-size: 1rem;
  font-weight: 600;
  cursor: pointer;
  transition: all 0.3s ease;
  display: flex;
  align-items: center;
  gap: 0.5rem;
}

.save-btn:hover:not(:disabled) {
  transform: translateY(-1px);
  box-shadow: 0 5px 15px rgba(102, 126, 234, 0.3);
}

.save-btn:disabled {
  opacity: 0.5;
  cursor: not-allowed;
  transform: none;
}

.loading-spinner {
  width: 16px;
  height: 16px;
  border: 2px solid rgba(255, 255, 255, 0.3);
  border-top: 2px solid white;
  border-radius: 50%;
  animation: spin 1s linear infinite;
}

@keyframes spin {
  0% { transform: rotate(0deg); }
  100% { transform: rotate(360deg); }
}

.saved-message {
  color: #22c55e;
  font-weight: 500;
  font-size: 0.95rem;
}

.error-message {
  margin-top: 1rem;
  padding: 0.75rem 1rem;
  background: #fee;
  border: 1px solid #fcc;
  border-radius: 8px;
  color: #c33;
  font-size: 0.9rem;
}

@media (max-width: 768px) {
  .goals-content {
    padding: 1rem;
  }

  .goals-header {
    flex-direction: column;
    align-items: flex-start;
    gap: 0.25rem;
  }
}
</style>
