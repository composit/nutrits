<template>
  <div class="meal-history">
    <div class="history-header">
      <h2 class="history-title">📚 Meal History</h2>
      <button 
        @click="$emit('refresh')" 
        class="refresh-button"
        :disabled="isLoading"
        :class="{ 'loading': isLoading }"
      >
        <span v-if="isLoading" class="loading-spinner"></span>
        {{ isLoading ? 'Loading...' : '🔄 Refresh' }}
      </button>
    </div>
    
    <div v-if="meals.length === 0 && !isLoading" class="empty-state">
      <div class="empty-icon">🍽️</div>
      <h3>No meals logged yet</h3>
      <p>Start by analyzing your first meal above!</p>
    </div>
    
    <div v-if="error" class="error-message">
      ⚠️ {{ error }}
      <button @click="$emit('refresh')" class="retry-button">Try Again</button>
    </div>
    
    <div v-if="meals.length > 0" class="meals-grid">
      <div 
        v-for="meal in meals" 
        :key="meal.id"
        class="meal-card"
      >
        <div class="meal-header">
          <div class="meal-header-content">
            <h3 class="meal-description">{{ meal.meal_description }}</h3>
            <div class="meal-meta">
              <span class="meal-eaten-at" title="When you ate this meal">
                🍽️ {{ formatMealTime(meal.eaten_at) }}
              </span>
              <span class="meal-date" title="When this was logged">
                📝 {{ formatDate(meal.timestamp) }}
              </span>
              <span class="meal-correlation" v-if="meal.correlation_id" :title="meal.correlation_id">
                ID: {{ meal.correlation_id.substring(0, 8) }}...
              </span>
            </div>
          </div>
          <button
            @click="confirmDelete(meal.id)"
            class="meal-delete-button"
            title="Delete this meal"
          >
            🗑️
          </button>
        </div>
        
        <div class="meal-analysis">
          <p>{{ meal.analysis }}</p>
        </div>
        
        <div class="meal-nutrition">
          <div class="nutrition-summary">
            <span class="nutrition-item">
              <strong>{{ Math.round(meal.nutrition.calories) }}</strong> cal
            </span>
            <span class="nutrition-item">
              <strong>{{ Math.round(meal.nutrition.protein_g) }}</strong>g protein
            </span>
            <span class="nutrition-item">
              <strong>{{ Math.round(meal.nutrition.carbohydrates_g) }}</strong>g carbs
            </span>
            <span class="nutrition-item">
              <strong>{{ Math.round(meal.nutrition.fat_g) }}</strong>g fat
            </span>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script>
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
  margin-bottom: 2rem;
  flex-wrap: wrap;
  gap: 1rem;
}

.history-title {
  font-size: 2rem;
  font-weight: bold;
  color: white;
  text-shadow: 2px 2px 4px rgba(0, 0, 0, 0.3);
  margin: 0;
}

.refresh-button {
  background: rgba(255, 255, 255, 0.2);
  border: 1px solid rgba(255, 255, 255, 0.3);
  color: white;
  padding: 0.75rem 1.5rem;
  border-radius: 8px;
  cursor: pointer;
  font-weight: 500;
  transition: all 0.3s ease;
  display: flex;
  align-items: center;
  gap: 0.5rem;
}

.refresh-button:hover:not(:disabled) {
  background: rgba(255, 255, 255, 0.3);
  transform: translateY(-1px);
}

.refresh-button:disabled {
  opacity: 0.6;
  cursor: not-allowed;
  transform: none;
}

.refresh-button.loading {
  opacity: 0.8;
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

.empty-state {
  text-align: center;
  padding: 3rem 2rem;
  color: white;
}

.empty-icon {
  font-size: 4rem;
  margin-bottom: 1rem;
}

.empty-state h3 {
  font-size: 1.5rem;
  margin-bottom: 0.5rem;
  color: white;
}

.empty-state p {
  color: rgba(255, 255, 255, 0.8);
  font-size: 1.1rem;
}

.error-message {
  margin-bottom: 2rem;
  padding: 1rem;
  background: rgba(255, 0, 0, 0.1);
  border: 1px solid rgba(255, 0, 0, 0.3);
  border-radius: 8px;
  color: #ff6b6b;
  text-align: center;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 1rem;
  flex-wrap: wrap;
}

.retry-button {
  background: #ff6b6b;
  color: white;
  border: none;
  padding: 0.5rem 1rem;
  border-radius: 4px;
  cursor: pointer;
  font-weight: 500;
  transition: background-color 0.3s ease;
}

.retry-button:hover {
  background: #ff5252;
}

.meals-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(350px, 1fr));
  gap: 1.5rem;
}

.meal-card {
  background: rgba(255, 255, 255, 0.95);
  border-radius: 15px;
  padding: 1.5rem;
  box-shadow: 0 10px 30px rgba(0, 0, 0, 0.1);
  backdrop-filter: blur(10px);
  border: 1px solid rgba(255, 255, 255, 0.3);
  transition: transform 0.3s ease, box-shadow 0.3s ease;
}

.meal-card:hover {
  transform: translateY(-5px);
  box-shadow: 0 15px 40px rgba(0, 0, 0, 0.15);
}

.meal-header {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 1rem;
  margin-bottom: 1rem;
}

.meal-header-content {
  flex: 1;
}

.meal-delete-button {
  background: rgba(255, 240, 240, 0.8);
  border: 1px solid #ffcccc;
  border-radius: 8px;
  width: 36px;
  height: 36px;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  font-size: 1.1rem;
  color: #c33;
  transition: all 0.2s ease;
  flex-shrink: 0;
  padding: 0;
}

.meal-delete-button:hover {
  background: #fff0f0;
  border-color: #ffaaaa;
  transform: scale(1.1);
  box-shadow: 0 2px 8px rgba(204, 51, 51, 0.2);
}

.meal-description {
  font-size: 1.2rem;
  font-weight: 600;
  color: #333;
  margin-bottom: 0.5rem;
  line-height: 1.4;
}

.meal-meta {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 1rem;
  flex-wrap: wrap;
}

.meal-date {
  font-size: 0.875rem;
  color: #666;
  font-weight: 500;
}

.meal-correlation {
  font-size: 0.75rem;
  color: #888;
  font-family: monospace;
  background: #f0f0f0;
  padding: 0.2rem 0.5rem;
  border-radius: 4px;
  cursor: help;
}

.meal-analysis {
  margin-bottom: 1rem;
  padding: 1rem;
  background: #f8f9ff;
  border-radius: 8px;
  border-left: 4px solid #667eea;
}

.meal-analysis p {
  color: #555;
  line-height: 1.6;
  margin: 0;
}

.nutrition-summary {
  display: flex;
  flex-wrap: wrap;
  gap: 1rem;
  justify-content: space-between;
}

.nutrition-item {
  display: flex;
  flex-direction: column;
  align-items: center;
  font-size: 0.875rem;
  color: #666;
}

.nutrition-item strong {
  font-size: 1.1rem;
  color: #333;
  font-weight: 600;
}

@media (max-width: 768px) {
  .history-header {
    flex-direction: column;
    align-items: center;
    text-align: center;
  }
  
  .history-title {
    font-size: 1.5rem;
  }
  
  .meals-grid {
    grid-template-columns: 1fr;
    gap: 1rem;
  }
  
  .meal-card {
    margin: 0 1rem;
  }
  
  .nutrition-summary {
    justify-content: space-around;
    gap: 0.5rem;
  }
  
  .error-message {
    flex-direction: column;
    gap: 0.5rem;
  }
}
</style>