<template>
  <div class="meal-history">
    <h2 class="history-title">📚 Meal History</h2>
    
    <div class="meals-grid">
      <div 
        v-for="meal in meals" 
        :key="meal.id"
        class="meal-card"
      >
        <div class="meal-header">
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
export default {
  name: 'MealHistory',
  props: {
    meals: {
      type: Array,
      required: true
    }
  },
  setup() {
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

    return {
      formatDate,
      formatMealTime
    }
  }
}
</script>

<style scoped>
.meal-history {
  margin-top: 3rem;
}

.history-title {
  font-size: 2rem;
  font-weight: bold;
  color: white;
  text-align: center;
  margin-bottom: 2rem;
  text-shadow: 2px 2px 4px rgba(0, 0, 0, 0.3);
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
  margin-bottom: 1rem;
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
}
</style>