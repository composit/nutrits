<template>
  <div class="meal-history">
    <div class="history-header">
      <h2 class="history-title">Meal History</h2>
      <button
        @click="$emit('refresh')"
        class="refresh-button"
        :disabled="isLoading"
        :class="{ 'loading': isLoading }"
      >
        <span v-if="isLoading" class="loading-spinner"></span>
        {{ isLoading ? 'Loading...' : 'Refresh' }}
      </button>
    </div>

    <div v-if="meals.length === 0 && !isLoading" class="empty-state">
      <div class="empty-icon">🍽️</div>
      <h3>No meals logged yet</h3>
      <p>Start by analyzing your first meal above!</p>
    </div>

    <div v-if="error" class="error-message">
      {{ error }}
      <button @click="$emit('refresh')" class="retry-button">Try Again</button>
    </div>

    <div v-if="meals.length > 0" class="meals-table-container">
      <table class="meals-table">
        <thead>
          <tr>
            <th class="col-time">Time</th>
            <th class="col-description">Description</th>
            <th class="col-nutrient">Calories</th>
            <th class="col-nutrient">Protein</th>
            <th class="col-nutrient">Carbs</th>
            <th class="col-nutrient">Fat</th>
            <th class="col-actions"></th>
          </tr>
        </thead>
        <tbody>
          <template v-for="meal in meals" :key="meal.id">
            <tr
              class="meal-row"
              :class="{ 'expanded': expandedMealId === meal.id }"
              @click="toggleExpand(meal.id)"
            >
              <td class="col-time">
                <span class="time-value">{{ formatMealTime(meal.eaten_at) }}</span>
              </td>
              <td class="col-description">
                <span class="description-text">{{ meal.meal_description }}</span>
              </td>
              <td class="col-nutrient">
                <span class="nutrient-value">{{ Math.round(meal.nutrition.calories) }}</span>
              </td>
              <td class="col-nutrient">
                <span class="nutrient-value">{{ Math.round(meal.nutrition.protein_g) }}g</span>
              </td>
              <td class="col-nutrient">
                <span class="nutrient-value">{{ Math.round(meal.nutrition.carbohydrates_g) }}g</span>
              </td>
              <td class="col-nutrient">
                <span class="nutrient-value">{{ Math.round(meal.nutrition.fat_g) }}g</span>
              </td>
              <td class="col-actions" @click.stop>
                <button
                  @click="confirmDelete(meal.id)"
                  class="meal-delete-button"
                  title="Delete this meal"
                >
                  🗑️
                </button>
              </td>
            </tr>
            <tr v-if="expandedMealId === meal.id" class="expanded-row">
              <td colspan="7">
                <div class="meal-details">
                  <div class="meal-analysis">
                    <h4>Analysis</h4>
                    <p>{{ meal.analysis }}</p>
                  </div>
                  <div class="meal-meta">
                    <span class="meta-item" title="When this was logged">
                      Logged: {{ formatDate(meal.timestamp) }}
                    </span>
                    <span class="meta-item" v-if="meal.correlation_id" :title="meal.correlation_id">
                      ID: {{ meal.correlation_id.substring(0, 8) }}...
                    </span>
                  </div>
                </div>
              </td>
            </tr>
          </template>
        </tbody>
      </table>
    </div>
  </div>
</template>

<script>
import { ref } from 'vue'
import { deleteMeal } from '../services/api'

export default {
  name: 'MealHistory',
  props: {
    meals: {
      type: Array,
      required: true
    },
    isLoading: {
      type: Boolean,
      default: false
    },
    error: {
      type: String,
      default: ''
    }
  },
  emits: ['refresh', 'meal-deleted'],
  setup(props, { emit }) {
    const expandedMealId = ref(null)

    const toggleExpand = (mealId) => {
      expandedMealId.value = expandedMealId.value === mealId ? null : mealId
    }

    const formatDate = (timestamp) => {
      const date = new Date(timestamp)
      return date.toLocaleDateString('en-US', {
        month: 'short',
        day: 'numeric',
        hour: '2-digit',
        minute: '2-digit'
      })
    }

    const formatMealTime = (timestamp) => {
      const date = new Date(timestamp)
      const now = new Date()
      const diffInHours = (now - date) / (1000 * 60 * 60)

      // If meal was eaten today, show time only
      if (date.toDateString() === now.toDateString()) {
        return date.toLocaleTimeString('en-US', {
          hour: 'numeric',
          minute: '2-digit'
        })
      }

      // If meal was eaten yesterday
      if (diffInHours < 48 && date.getDate() === now.getDate() - 1) {
        return 'Yesterday ' + date.toLocaleTimeString('en-US', {
          hour: 'numeric',
          minute: '2-digit'
        })
      }

      // Otherwise show full date and time
      return date.toLocaleDateString('en-US', {
        month: 'short',
        day: 'numeric',
        hour: 'numeric',
        minute: '2-digit'
      })
    }

    const confirmDelete = async (mealId) => {
      if (confirm('Are you sure you want to delete this meal? This action cannot be undone.')) {
        try {
          await deleteMeal(mealId)
          emit('meal-deleted', mealId)
        } catch (err) {
          console.error('Delete error:', err)
          alert(err.response?.data?.error || 'Failed to delete meal. Please try again.')
        }
      }
    }

    return {
      expandedMealId,
      toggleExpand,
      formatDate,
      formatMealTime,
      confirmDelete
    }
  }
}
</script>

<style scoped>
.meal-history {
  margin-top: 3rem;
}

.history-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 1.5rem;
  flex-wrap: wrap;
  gap: 1rem;
}

.history-title {
  font-size: 1.5rem;
  font-weight: 600;
  color: white;
  margin: 0;
}

.refresh-button {
  background: rgba(255, 255, 255, 0.15);
  border: 1px solid rgba(255, 255, 255, 0.2);
  color: white;
  padding: 0.5rem 1rem;
  border-radius: 6px;
  cursor: pointer;
  font-weight: 500;
  font-size: 0.875rem;
  transition: all 0.2s ease;
  display: flex;
  align-items: center;
  gap: 0.5rem;
}

.refresh-button:hover:not(:disabled) {
  background: rgba(255, 255, 255, 0.25);
}

.refresh-button:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.loading-spinner {
  width: 14px;
  height: 14px;
  border: 2px solid rgba(255, 255, 255, 0.3);
  border-top: 2px solid white;
  border-radius: 50%;
  animation: spin 1s linear infinite;
}

@keyframes spin {
  0% { transform: rotate(0deg); }
  100% { transform: rotate(360deg); }
}

.empty-state {
  text-align: center;
  padding: 3rem 2rem;
  color: white;
}

.empty-icon {
  font-size: 3rem;
  margin-bottom: 1rem;
}

.empty-state h3 {
  font-size: 1.25rem;
  margin-bottom: 0.5rem;
  color: white;
}

.empty-state p {
  color: rgba(255, 255, 255, 0.7);
  font-size: 1rem;
}

.error-message {
  margin-bottom: 1.5rem;
  padding: 0.75rem 1rem;
  background: rgba(255, 100, 100, 0.15);
  border: 1px solid rgba(255, 100, 100, 0.3);
  border-radius: 6px;
  color: #ff8a8a;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 1rem;
  flex-wrap: wrap;
}

.retry-button {
  background: rgba(255, 100, 100, 0.3);
  color: white;
  border: none;
  padding: 0.4rem 0.8rem;
  border-radius: 4px;
  cursor: pointer;
  font-weight: 500;
  font-size: 0.875rem;
  transition: background-color 0.2s ease;
}

.retry-button:hover {
  background: rgba(255, 100, 100, 0.5);
}

.meals-table-container {
  background: rgba(255, 255, 255, 0.95);
  border-radius: 12px;
  overflow: hidden;
  box-shadow: 0 4px 20px rgba(0, 0, 0, 0.1);
}

.meals-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 0.9rem;
}

.meals-table thead {
  background: #f8f9fa;
  border-bottom: 1px solid #e9ecef;
}

.meals-table th {
  padding: 0.875rem 1rem;
  text-align: left;
  font-weight: 600;
  color: #495057;
  font-size: 0.8rem;
  text-transform: uppercase;
  letter-spacing: 0.03em;
}

.meals-table th.col-nutrient {
  text-align: right;
}

.meals-table th.col-actions {
  width: 50px;
}

.meal-row {
  border-bottom: 1px solid #f0f0f0;
  cursor: pointer;
  transition: background-color 0.15s ease;
}

.meal-row:hover {
  background: #f8f9fa;
}

.meal-row.expanded {
  background: #f0f4ff;
}

.meal-row td {
  padding: 0.875rem 1rem;
  vertical-align: middle;
}

.col-time {
  white-space: nowrap;
  width: 140px;
}

.time-value {
  color: #666;
  font-size: 0.875rem;
}

.col-description {
  max-width: 300px;
}

.description-text {
  color: #333;
  font-weight: 500;
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.col-nutrient {
  text-align: right;
  white-space: nowrap;
  width: 80px;
}

.nutrient-value {
  color: #495057;
  font-weight: 500;
  font-variant-numeric: tabular-nums;
}

.col-actions {
  text-align: center;
}

.meal-delete-button {
  background: transparent;
  border: none;
  border-radius: 4px;
  width: 32px;
  height: 32px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  font-size: 1rem;
  opacity: 0.5;
  transition: all 0.15s ease;
  padding: 0;
}

.meal-row:hover .meal-delete-button {
  opacity: 1;
}

.meal-delete-button:hover {
  background: rgba(220, 53, 69, 0.1);
}

.expanded-row {
  background: #f8faff;
}

.expanded-row td {
  padding: 0;
}

.meal-details {
  padding: 1rem 1.5rem 1.25rem;
  border-top: 1px solid #e8ecf4;
}

.meal-analysis {
  margin-bottom: 0.75rem;
}

.meal-analysis h4 {
  font-size: 0.75rem;
  font-weight: 600;
  color: #667eea;
  text-transform: uppercase;
  letter-spacing: 0.05em;
  margin: 0 0 0.5rem 0;
}

.meal-analysis p {
  color: #555;
  line-height: 1.6;
  margin: 0;
  font-size: 0.9rem;
}

.meal-meta {
  display: flex;
  gap: 1.5rem;
  flex-wrap: wrap;
}

.meta-item {
  font-size: 0.75rem;
  color: #888;
}

@media (max-width: 768px) {
  .history-header {
    flex-direction: column;
    align-items: stretch;
    text-align: center;
  }

  .refresh-button {
    justify-content: center;
  }

  .meals-table-container {
    border-radius: 8px;
    overflow-x: auto;
  }

  .meals-table {
    min-width: 600px;
  }

  .error-message {
    flex-direction: column;
    gap: 0.5rem;
  }
}
</style>