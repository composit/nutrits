<template>
  <div id="app">
    <header class="header">
      <div class="container">
        <h1 class="logo">🥗 NutriTS</h1>
        <p class="subtitle">AI-Powered Nutrition Analysis</p>
      </div>
    </header>

    <main class="main">
      <div class="container">
        <MealForm />
        <MealHistory v-if="meals.length > 0" :meals="meals" />
      </div>
    </main>

    <footer class="footer">
      <div class="container">
        <p>&copy; 2024 NutriTS. Powered by AWS Bedrock & Claude AI.</p>
      </div>
    </footer>
  </div>
</template>

<script>
import MealForm from './components/MealForm.vue'
import MealHistory from './components/MealHistory.vue'
import { ref, onMounted } from 'vue'
import { fetchMealHistory } from './services/api'

export default {
  name: 'App',
  components: {
    MealForm,
    MealHistory
  },
  setup() {
    const meals = ref([])

    const loadMealHistory = async () => {
      try {
        const response = await fetchMealHistory()
        meals.value = response.data || []
      } catch (error) {
        console.error('Failed to load meal history:', error)
      }
    }

    const handleMealAnalyzed = (newMeal) => {
      meals.value.unshift(newMeal)
    }

    onMounted(() => {
      loadMealHistory()
    })

    return {
      meals,
      handleMealAnalyzed
    }
  }
}
</script>

<style scoped>
.container {
  max-width: 1200px;
  margin: 0 auto;
  padding: 0 20px;
}

.header {
  background: rgba(255, 255, 255, 0.1);
  backdrop-filter: blur(10px);
  border-bottom: 1px solid rgba(255, 255, 255, 0.2);
  padding: 2rem 0;
  text-align: center;
}

.logo {
  font-size: 3rem;
  font-weight: bold;
  color: white;
  margin-bottom: 0.5rem;
  text-shadow: 2px 2px 4px rgba(0, 0, 0, 0.3);
}

.subtitle {
  font-size: 1.2rem;
  color: rgba(255, 255, 255, 0.9);
  font-weight: 300;
}

.main {
  flex: 1;
  padding: 3rem 0;
}

.footer {
  background: rgba(0, 0, 0, 0.2);
  color: rgba(255, 255, 255, 0.8);
  text-align: center;
  padding: 1rem 0;
  margin-top: auto;
}

#app {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
}
</style>