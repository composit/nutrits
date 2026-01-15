<template>
  <div class="weekly-dashboard">
    <div class="dashboard-header">
      <h2 class="dashboard-title">📊 Weekly Overview</h2>
      <div class="date-range">
        {{ formatDateRange() }}
      </div>
    </div>

    <div class="days-grid">
      <div
        v-for="day in weeklyData"
        :key="day.date"
        class="day-card"
        :class="{ 'active': selectedDay?.date === day.date, 'has-meals': day.meals.length > 0 }"
        @click="selectDay(day)"
      >
        <div class="day-header">
          <div class="day-name">{{ day.dayName }}</div>
          <div class="day-date">{{ day.dayDate }}</div>
        </div>
        <div class="day-calories">
          <span class="calorie-count">{{ Math.round(day.totalCalories) }}</span>
          <span class="calorie-label">cal</span>
        </div>
        <div class="meal-count">
          {{ day.meals.length }} meal{{ day.meals.length !== 1 ? 's' : '' }}
        </div>
      </div>
    </div>

    <!-- Detailed Day View -->
    <div v-if="selectedDay" class="day-details">
      <div class="details-header">
        <h3>{{ selectedDay.dayName }}, {{ selectedDay.fullDate }}</h3>
        <button @click="selectedDay = null" class="close-button">✕</button>
      </div>

      <div v-if="selectedDay.meals.length === 0" class="no-meals">
        <div class="no-meals-icon">🍽️</div>
        <p>No meals logged for this day</p>
      </div>

      <div v-else>
        <!-- Daily Nutrition Summary -->
        <div class="nutrition-summary-grid">
          <div class="nutrition-card primary">
            <span class="nutrition-label">Calories</span>
            <span class="nutrition-value">{{ Math.round(selectedDay.totalCalories) }}</span>
            <span class="nutrition-unit">kcal</span>
          </div>
          
          <div class="nutrition-card">
            <span class="nutrition-label">Protein</span>
            <span class="nutrition-value">{{ Math.round(selectedDay.totals.protein_g) }}</span>
            <span class="nutrition-unit">g</span>
          </div>
          
          <div class="nutrition-card">
            <span class="nutrition-label">Carbs</span>
            <span class="nutrition-value">{{ Math.round(selectedDay.totals.carbohydrates_g) }}</span>
            <span class="nutrition-unit">g</span>
          </div>
          
          <div class="nutrition-card">
            <span class="nutrition-label">Fat</span>
            <span class="nutrition-value">{{ Math.round(selectedDay.totals.fat_g) }}</span>
            <span class="nutrition-unit">g</span>
          </div>
          
          <div class="nutrition-card">
            <span class="nutrition-label">Fiber</span>
            <span class="nutrition-value">{{ Math.round(selectedDay.totals.fiber_g) }}</span>
            <span class="nutrition-unit">g</span>
          </div>
          
          <div class="nutrition-card">
            <span class="nutrition-label">Sodium</span>
            <span class="nutrition-value">{{ Math.round(selectedDay.totals.sodium_mg) }}</span>
            <span class="nutrition-unit">mg</span>
          </div>
        </div>

        <!-- Meals for the Day -->
        <div class="day-meals">
          <h4>Meals for this day:</h4>
          <div class="meals-list">
            <div
              v-for="meal in selectedDay.meals"
              :key="meal.id"
              class="meal-item"
            >
              <div class="meal-info">
                <div class="meal-description">{{ meal.meal_description }}</div>
                <div class="meal-time">{{ formatMealTime(meal.eaten_at) }}</div>
              </div>
              <div class="meal-calories">
                {{ Math.round(meal.nutrition.calories) }} cal
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script>
import { ref, computed, watch } from 'vue'

export default {
  name: 'WeeklyDashboard',
  props: {
    meals: {
      type: Array,
      required: true
    }
  },
  setup(props) {
    const selectedDay = ref(null)

    // Helper to get local date string (YYYY-MM-DD) without UTC conversion
    // This ensures meals are grouped by the user's local calendar day, not UTC
    const getLocalDateString = (date) => {
      const d = new Date(date)
      const year = d.getFullYear()
      const month = String(d.getMonth() + 1).padStart(2, '0')
      const day = String(d.getDate()).padStart(2, '0')
      return `${year}-${month}-${day}`
    }

    // Generate last 7 days
    const getLast7Days = () => {
      const days = []
      const today = new Date()
      
      for (let i = 6; i >= 0; i--) {
        const date = new Date(today)
        date.setDate(today.getDate() - i)
        
        const dateString = getLocalDateString(date)
        
        days.push({
          date: dateString,
          dateObj: date,
          dayName: date.toLocaleDateString('en-US', { weekday: 'short' }),
          dayDate: date.getDate(),
          fullDate: date.toLocaleDateString('en-US', { 
            weekday: 'long', 
            month: 'long', 
            day: 'numeric' 
          }),
          meals: [],
          totalCalories: 0,
          totals: {
            calories: 0,
            protein_g: 0,
            carbohydrates_g: 0,
            fat_g: 0,
            fiber_g: 0,
            sugar_g: 0,
            saturated_fat_g: 0,
            sodium_mg: 0,
            cholesterol_mg: 0,
            vitamin_a_mcg: 0,
            vitamin_c_mg: 0,
            vitamin_d_mcg: 0,
            calcium_mg: 0,
            iron_mg: 0,
            potassium_mg: 0
          }
        })
      }
      
      return days
    }

    // Calculate weekly data from meals
    const weeklyData = computed(() => {
      const days = getLast7Days()
      
      // Group meals by day
      props.meals.forEach(meal => {
        const mealDate = getLocalDateString(meal.eaten_at)
        const day = days.find(d => d.date === mealDate)
        
        if (day) {
          day.meals.push(meal)
          
          // Add to totals
          const nutrition = meal.nutrition
          day.totalCalories += nutrition.calories || 0
          day.totals.calories += nutrition.calories || 0
          day.totals.protein_g += nutrition.protein_g || 0
          day.totals.carbohydrates_g += nutrition.carbohydrates_g || 0
          day.totals.fat_g += nutrition.fat_g || 0
          day.totals.fiber_g += nutrition.fiber_g || 0
          day.totals.sugar_g += nutrition.sugar_g || 0
          day.totals.saturated_fat_g += nutrition.saturated_fat_g || 0
          day.totals.sodium_mg += nutrition.sodium_mg || 0
          day.totals.cholesterol_mg += nutrition.cholesterol_mg || 0
          day.totals.vitamin_a_mcg += nutrition.vitamin_a_mcg || 0
          day.totals.vitamin_c_mg += nutrition.vitamin_c_mg || 0
          day.totals.vitamin_d_mcg += nutrition.vitamin_d_mcg || 0
          day.totals.calcium_mg += nutrition.calcium_mg || 0
          day.totals.iron_mg += nutrition.iron_mg || 0
          day.totals.potassium_mg += nutrition.potassium_mg || 0
        }
      })
      
      // Sort meals by time eaten
      days.forEach(day => {
        day.meals.sort((a, b) => new Date(a.eaten_at) - new Date(b.eaten_at))
      })
      
      return days
    })

    const selectDay = (day) => {
      selectedDay.value = selectedDay.value?.date === day.date ? null : day
    }

    const formatDateRange = () => {
      const days = weeklyData.value
      if (days.length === 0) return ''
      
      const firstDay = days[0].dateObj
      const lastDay = days[days.length - 1].dateObj
      
      return `${firstDay.toLocaleDateString('en-US', { month: 'short', day: 'numeric' })} - ${lastDay.toLocaleDateString('en-US', { month: 'short', day: 'numeric' })}`
    }

    const formatMealTime = (timestamp) => {
      const date = new Date(timestamp)
      return date.toLocaleTimeString('en-US', {
        hour: 'numeric',
        minute: '2-digit'
      })
    }

    // Watch for meals changes and update selected day if needed
    watch(() => props.meals, () => {
      if (selectedDay.value) {
        const updatedDay = weeklyData.value.find(d => d.date === selectedDay.value.date)
        if (updatedDay) {
          selectedDay.value = updatedDay
        }
      }
    }, { deep: true })

    return {
      selectedDay,
      weeklyData,
      selectDay,
      formatDateRange,
      formatMealTime
    }
  }
}
</script>

<style scoped>
.weekly-dashboard {
  margin-top: 3rem;
}

.dashboard-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 2rem;
  flex-wrap: wrap;
  gap: 1rem;
}

.dashboard-title {
  font-size: 2rem;
  font-weight: bold;
  color: white;
  text-shadow: 2px 2px 4px rgba(0, 0, 0, 0.3);
  margin: 0;
}

.date-range {
  color: rgba(255, 255, 255, 0.8);
  font-size: 1.1rem;
  font-weight: 500;
}

.days-grid {
  display: grid;
  grid-template-columns: repeat(7, 1fr);
  gap: 1rem;
  margin-bottom: 2rem;
}

.day-card {
  background: rgba(255, 255, 255, 0.1);
  border-radius: 12px;
  padding: 1rem;
  text-align: center;
  cursor: pointer;
  transition: all 0.3s ease;
  border: 2px solid rgba(255, 255, 255, 0.2);
  backdrop-filter: blur(10px);
}

.day-card:hover {
  background: rgba(255, 255, 255, 0.2);
  transform: translateY(-2px);
}

.day-card.active {
  background: rgba(255, 255, 255, 0.25);
  border-color: rgba(255, 255, 255, 0.5);
  transform: translateY(-3px);
  box-shadow: 0 10px 25px rgba(0, 0, 0, 0.2);
}

.day-card.has-meals {
  background: rgba(102, 126, 234, 0.2);
  border-color: rgba(102, 126, 234, 0.4);
}

.day-card.has-meals:hover {
  background: rgba(102, 126, 234, 0.3);
}

.day-card.has-meals.active {
  background: rgba(102, 126, 234, 0.4);
  border-color: rgba(102, 126, 234, 0.6);
}

.day-header {
  margin-bottom: 0.5rem;
}

.day-name {
  color: white;
  font-weight: 600;
  font-size: 0.9rem;
  text-transform: uppercase;
  letter-spacing: 0.5px;
}

.day-date {
  color: rgba(255, 255, 255, 0.8);
  font-size: 1.2rem;
  font-weight: 500;
}

.calorie-count {
  color: white;
  font-size: 1.5rem;
  font-weight: bold;
  display: block;
}

.calorie-label {
  color: rgba(255, 255, 255, 0.7);
  font-size: 0.8rem;
  text-transform: uppercase;
}

.meal-count {
  color: rgba(255, 255, 255, 0.6);
  font-size: 0.75rem;
  margin-top: 0.25rem;
}

.day-details {
  background: rgba(255, 255, 255, 0.95);
  border-radius: 15px;
  padding: 2rem;
  box-shadow: 0 20px 40px rgba(0, 0, 0, 0.1);
  backdrop-filter: blur(10px);
  border: 1px solid rgba(255, 255, 255, 0.3);
}

.details-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 1.5rem;
  padding-bottom: 1rem;
  border-bottom: 2px solid #e1e8ff;
}

.details-header h3 {
  color: #333;
  font-size: 1.5rem;
  margin: 0;
}

.close-button {
  background: none;
  border: none;
  font-size: 1.5rem;
  color: #666;
  cursor: pointer;
  padding: 0.5rem;
  border-radius: 4px;
  transition: all 0.3s ease;
}

.close-button:hover {
  background: #f0f0f0;
  color: #333;
}

.no-meals {
  text-align: center;
  padding: 3rem 2rem;
  color: #666;
}

.no-meals-icon {
  font-size: 3rem;
  margin-bottom: 1rem;
}

.nutrition-summary-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(120px, 1fr));
  gap: 1rem;
  margin-bottom: 2rem;
}

.nutrition-card {
  background: white;
  padding: 1rem;
  border-radius: 10px;
  text-align: center;
  box-shadow: 0 2px 10px rgba(0, 0, 0, 0.05);
  border: 1px solid rgba(102, 126, 234, 0.1);
}

.nutrition-card.primary {
  background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
  color: white;
  border: none;
}

.nutrition-card.primary .nutrition-label {
  color: rgba(255, 255, 255, 0.9);
}

.nutrition-label {
  display: block;
  font-size: 0.8rem;
  color: #666;
  margin-bottom: 0.25rem;
  font-weight: 500;
  text-transform: uppercase;
  letter-spacing: 0.5px;
}

.nutrition-value {
  display: block;
  font-size: 1.5rem;
  font-weight: bold;
  color: #333;
}

.nutrition-card.primary .nutrition-value {
  color: white;
}

.nutrition-unit {
  display: block;
  font-size: 0.7rem;
  color: #888;
  margin-top: 0.25rem;
  text-transform: uppercase;
}

.nutrition-card.primary .nutrition-unit {
  color: rgba(255, 255, 255, 0.8);
}

.day-meals {
  margin-top: 2rem;
}

.day-meals h4 {
  color: #333;
  font-size: 1.2rem;
  margin-bottom: 1rem;
  padding-bottom: 0.5rem;
  border-bottom: 1px solid #e1e8ff;
}

.meals-list {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}

.meal-item {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 1rem;
  background: #f8f9ff;
  border-radius: 8px;
  border-left: 4px solid #667eea;
}

.meal-info {
  flex: 1;
}

.meal-description {
  color: #333;
  font-weight: 500;
  margin-bottom: 0.25rem;
}

.meal-time {
  color: #666;
  font-size: 0.85rem;
}

.meal-calories {
  color: #667eea;
  font-weight: 600;
  font-size: 0.9rem;
}

@media (max-width: 768px) {
  .dashboard-header {
    flex-direction: column;
    text-align: center;
  }
  
  .dashboard-title {
    font-size: 1.5rem;
  }
  
  .days-grid {
    grid-template-columns: repeat(7, 1fr);
    gap: 0.5rem;
  }
  
  .day-card {
    padding: 0.75rem 0.25rem;
  }
  
  .day-name {
    font-size: 0.7rem;
  }
  
  .day-date {
    font-size: 1rem;
  }
  
  .calorie-count {
    font-size: 1.2rem;
  }
  
  .calorie-label {
    font-size: 0.7rem;
  }
  
  .day-details {
    padding: 1.5rem;
  }
  
  .nutrition-summary-grid {
    grid-template-columns: repeat(2, 1fr);
    gap: 0.75rem;
  }
  
  .meal-item {
    flex-direction: column;
    align-items: flex-start;
    gap: 0.5rem;
  }
  
  .meal-calories {
    align-self: flex-end;
  }
}

@media (max-width: 480px) {
  .days-grid {
    grid-template-columns: repeat(7, 1fr);
    gap: 0.25rem;
  }
  
  .day-card {
    padding: 0.5rem 0.1rem;
  }
  
  .day-name {
    font-size: 0.6rem;
  }
  
  .calorie-count {
    font-size: 1rem;
  }
  
  .meal-count {
    font-size: 0.65rem;
  }
}
</style>