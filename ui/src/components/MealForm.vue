<template>
  <div class="meal-form-container">
    <div class="form-card">
      <h2 class="form-title">📝 Analyze Your Meal</h2>
      <p class="form-subtitle">
        Describe what you ate and get detailed nutritional information
      </p>
      
      <form @submit.prevent="analyzeMeal" class="meal-form">
        <div class="photo-section">
          <button v-if="!image.previewUrl" type="button" class="photo-button" @click="triggerFilePicker" :disabled="isLoading">
            📷 Add photo
          </button>
          <div v-else class="photo-preview">
            <img :src="image.previewUrl" alt="meal photo" />
            <button type="button" class="photo-remove" @click="image.reset()" :disabled="isLoading">✕</button>
            <div class="photo-stage" v-if="image.stage === 'uploading'">Uploading…</div>
            <div class="photo-stage" v-else-if="image.stage === 'describing'">Looking at your photo…</div>
            <div class="photo-error" v-if="image.error">{{ image.error }}</div>
          </div>
          <input ref="fileInput" type="file" accept="image/jpeg,image/png,image/webp" hidden @change="onFileSelected" />
        </div>

        <div class="form-row">
          <div class="form-group flex-grow">
            <label for="meal-description" class="form-label">
              Meal Description
            </label>
            <textarea
              id="meal-description"
              v-model="mealDescription"
              class="form-textarea"
              placeholder="e.g., Grilled chicken breast with steamed broccoli and quinoa, medium portion"
              rows="4"
              required
              :disabled="isLoading"
            ></textarea>
            <div class="form-hint">
              💡 Be as specific as possible. Include cooking methods, portion sizes, and ingredients for better analysis.
            </div>
          </div>
          
          <div class="form-group datetime-group">
            <label for="meal-datetime" class="form-label">
              When did you eat?
            </label>
            <input
              id="meal-datetime"
              v-model="mealDateTime"
              type="datetime-local"
              class="form-datetime"
              :disabled="isLoading"
              required
            />
            <div class="form-hint">
              🕐 Select the date and time
            </div>
          </div>
        </div>

        <button 
          type="submit" 
          class="analyze-btn"
          :disabled="isLoading || !mealDescription.trim() || image.stage === 'uploading' || image.stage === 'describing'"
          :class="{ 'loading': isLoading }"
        >
          <span v-if="isLoading" class="loading-spinner"></span>
          {{ isLoading ? 'Analyzing...' : '🔍 Analyze Nutrition' }}
        </button>
      </form>

      <!-- Analysis Result -->
      <div v-if="analysisResult" class="analysis-result">
        <div class="result-header">
          <h3 class="result-title">📊 Nutritional Analysis</h3>
          <div class="header-actions">
            <button @click="confirmDelete" class="delete-button" title="Delete this meal">
              🗑️ Delete
            </button>
            <button @click="clearResult" class="close-button">✕</button>
          </div>
        </div>

        <!-- AI Agent's Message (if present) -->
        <div v-if="analysisResult.agent_message" class="agent-message">
          <h4>🤖 AI Message</h4>
          <p>{{ analysisResult.agent_message }}</p>
        </div>
        
        <div class="analysis-text">
          <h4>Analysis</h4>
          <p>{{ analysisResult.analysis }}</p>
        </div>

        <div v-if="analysisResult.nutrition" class="nutrition-grid">
          <div class="nutrition-card">
            <span class="nutrition-label">Calories</span>
            <span class="nutrition-value">{{ Math.round(analysisResult.nutrition.calories) }}</span>
            <span class="nutrition-unit">kcal</span>
          </div>
          
          <div class="nutrition-card">
            <span class="nutrition-label">Protein</span>
            <span class="nutrition-value">{{ Math.round(analysisResult.nutrition.protein_g) }}</span>
            <span class="nutrition-unit">g</span>
          </div>
          
          <div class="nutrition-card">
            <span class="nutrition-label">Carbs</span>
            <span class="nutrition-value">{{ Math.round(analysisResult.nutrition.carbohydrates_g) }}</span>
            <span class="nutrition-unit">g</span>
          </div>
          
          <div class="nutrition-card">
            <span class="nutrition-label">Fat</span>
            <span class="nutrition-value">{{ Math.round(analysisResult.nutrition.fat_g) }}</span>
            <span class="nutrition-unit">g</span>
          </div>
          
          <div class="nutrition-card">
            <span class="nutrition-label">Fiber</span>
            <span class="nutrition-value">{{ Math.round(analysisResult.nutrition.fiber_g) }}</span>
            <span class="nutrition-unit">g</span>
          </div>
          
          <div class="nutrition-card">
            <span class="nutrition-label">Sodium</span>
            <span class="nutrition-value">{{ Math.round(analysisResult.nutrition.sodium_mg) }}</span>
            <span class="nutrition-unit">mg</span>
          </div>
        </div>
      </div>

      <!-- Error Message -->
      <div v-if="error" class="error-message">
        ⚠️ {{ error }}
      </div>
    </div>
  </div>
</template>

<script>
import { ref, onMounted, reactive } from 'vue'
import { submitMealForAnalysis, waitForMealAnalysis, deleteMeal } from '../services/api'
import { useMealImage } from '../composables/useMealImage'

export default {
  name: 'MealForm',
  emits: ['meal-analyzed', 'meal-deleted', 'meal-submitted'],
  setup(props, { emit }) {
    const mealDescription = ref('')
    const mealDateTime = ref('')
    const isLoading = ref(false)
    const analysisResult = ref(null)
    const error = ref('')
    const image = reactive(useMealImage())
    const fileInput = ref(null)
    const triggerFilePicker = () => fileInput.value?.click()

    const onFileSelected = async (e) => {
      const f = e.target.files?.[0]
      if (!f) return
      const description = await image.selectFile(f, mealDescription.value)
      if (description) {
        mealDescription.value = mealDescription.value
          ? `${mealDescription.value}\n\n${description}`
          : description
      }
      // reset the input so re-selecting the same file fires change
      e.target.value = ''
    }
    
    // Get current datetime in local timezone for default and max values
    const getCurrentDateTime = () => {
      const now = new Date()
      now.setMinutes(now.getMinutes() - now.getTimezoneOffset())
      return now.toISOString().slice(0, 16)
    }

    // Initialize datetime to current time
    onMounted(() => {
      mealDateTime.value = getCurrentDateTime()
    })

    const analyzeMeal = async () => {
      if (!mealDescription.value.trim()) return

      isLoading.value = true
      error.value = ''
      analysisResult.value = null

      try {
        // Convert datetime-local value to ISO string
        const eatenAt = new Date(mealDateTime.value).toISOString()
        const description = mealDescription.value

        // Capture image key before resetting form fields
        const imageS3Key = image.s3Key

        // Clear form fields immediately for better UX
        mealDescription.value = ''
        mealDateTime.value = getCurrentDateTime()
        image.reset()

        // Submit meal for analysis - returns immediately with job_id
        const response = await submitMealForAnalysis({
          description: description,
          eaten_at: eatenAt,
          ...(imageS3Key ? { image_s3_key: imageS3Key } : {}),
        })

        const submitResult = response.data

        // If we have a job_id, poll for completion
        if (submitResult.job_id) {
          // Emit the pending meal to update history immediately
          emit('meal-submitted', {
            id: submitResult.meal_id,
            meal_description: description,
            eaten_at: eatenAt,
            status: 'pending',
            nutrition: null,
            analysis: null
          })

          // Poll for analysis completion
          const analysisResponse = await waitForMealAnalysis(submitResult.job_id)
          const result = analysisResponse.data

          // Show the completed result
          analysisResult.value = result
          emit('meal-analyzed', result)
        } else if (submitResult.nutrition || submitResult.analysis) {
          // Direct response with complete data (legacy flow)
          analysisResult.value = submitResult
          emit('meal-analyzed', submitResult)
        } else if (submitResult.status === 'failed') {
          error.value = submitResult.error_message || 'Meal analysis failed. You can retry from your meal history.'
          emit('meal-submitted', {
            id: submitResult.meal_id,
            meal_description: description,
            eaten_at: eatenAt,
            status: 'failed',
            nutrition: null,
            analysis: null
          })
        }

      } catch (err) {
        // Check if agent returned a message without structured data
        if (err.response?.data?.agent_message) {
          analysisResult.value = {
            agent_message: err.response.data.agent_message,
            analysis: "The AI agent was unable to provide structured nutritional data for this input.",
            nutrition: null
          }
        } else {
          // Check if it's a timeout error
          const isTimeout = err.isTimeout ||
                           err.code === 'ECONNABORTED' ||
                           err.response?.data?.message?.includes('timed out') ||
                           err.response?.data?.message?.includes('timeout')

          if (isTimeout) {
            error.value = 'Request timeout. Your meal has been saved - check your meal history for the result.'
          } else {
            error.value = err.response?.data?.error || err.message || 'Failed to analyze meal. Please try again.'
          }
        }
        console.error('Analysis error:', err)
      } finally {
        isLoading.value = false
      }
    }

    const clearResult = () => {
      analysisResult.value = null
      error.value = ''
    }

    const confirmDelete = () => {
      if (confirm('Are you sure you want to delete this meal? This action cannot be undone.')) {
        handleDelete()
      }
    }

    const handleDelete = async () => {
      if (!analysisResult.value?.id) {
        error.value = 'Cannot delete meal: No meal ID found'
        return
      }

      try {
        await deleteMeal(analysisResult.value.id)
        emit('meal-deleted', analysisResult.value.id)
        analysisResult.value = null
        error.value = ''
      } catch (err) {
        error.value = err.response?.data?.error || 'Failed to delete meal. Please try again.'
        console.error('Delete error:', err)
      }
    }

    return {
      mealDescription,
      mealDateTime,
      isLoading,
      analysisResult,
      error,
      analyzeMeal,
      clearResult,
      confirmDelete,
      // photo input:
      image,
      fileInput,
      triggerFilePicker,
      onFileSelected,
    }
  }
}
</script>

<style scoped>
.meal-form-container {
  display: flex;
  justify-content: center;
  margin-bottom: 2rem;
}

.form-card {
  background: rgba(255, 255, 255, 0.95);
  border-radius: 20px;
  padding: 2.5rem;
  box-shadow: 0 20px 40px rgba(0, 0, 0, 0.1);
  backdrop-filter: blur(10px);
  border: 1px solid rgba(255, 255, 255, 0.3);
  width: 100%;
  max-width: 600px;
}

.form-title {
  font-size: 2rem;
  font-weight: bold;
  color: #333;
  margin-bottom: 0.5rem;
  text-align: center;
}

.form-subtitle {
  color: #666;
  text-align: center;
  margin-bottom: 2rem;
  line-height: 1.6;
}

.form-row {
  display: flex;
  gap: 1.5rem;
  align-items: flex-start;
  margin-bottom: 1.5rem;
}

.form-group {
  margin-bottom: 1.5rem;
}

.flex-grow {
  flex: 1;
}

.datetime-group {
  flex: 0 0 250px;
  margin-bottom: 0;
}

.form-label {
  display: block;
  font-weight: 600;
  color: #333;
  margin-bottom: 0.5rem;
  font-size: 1.1rem;
}

.form-textarea {
  width: 100%;
  padding: 1rem;
  border: 2px solid #e1e5e9;
  border-radius: 12px;
  font-size: 1rem;
  font-family: inherit;
  line-height: 1.5;
  resize: vertical;
  transition: border-color 0.3s ease, box-shadow 0.3s ease;
}

.form-textarea:focus {
  outline: none;
  border-color: #667eea;
  box-shadow: 0 0 0 3px rgba(102, 126, 234, 0.1);
}

.form-textarea:disabled {
  background-color: #f8f9fa;
  cursor: not-allowed;
}

.form-datetime {
  width: 100%;
  padding: 1rem;
  border: 2px solid #e1e5e9;
  border-radius: 12px;
  font-size: 1rem;
  font-family: inherit;
  transition: border-color 0.3s ease, box-shadow 0.3s ease;
}

.form-datetime:focus {
  outline: none;
  border-color: #667eea;
  box-shadow: 0 0 0 3px rgba(102, 126, 234, 0.1);
}

.form-datetime:disabled {
  background-color: #f8f9fa;
  cursor: not-allowed;
}

.form-hint {
  font-size: 0.875rem;
  color: #666;
  margin-top: 0.5rem;
  font-style: italic;
}

.analyze-btn {
  width: 100%;
  padding: 1rem 2rem;
  background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
  color: white;
  border: none;
  border-radius: 12px;
  font-size: 1.1rem;
  font-weight: 600;
  cursor: pointer;
  transition: all 0.3s ease;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 0.5rem;
}

.analyze-btn:hover:not(:disabled) {
  transform: translateY(-2px);
  box-shadow: 0 10px 25px rgba(102, 126, 234, 0.3);
}

.analyze-btn:disabled {
  opacity: 0.6;
  cursor: not-allowed;
  transform: none;
}

.analyze-btn.loading {
  opacity: 0.8;
}

.loading-spinner {
  width: 20px;
  height: 20px;
  border: 2px solid rgba(255, 255, 255, 0.3);
  border-top: 2px solid white;
  border-radius: 50%;
  animation: spin 1s linear infinite;
}

@keyframes spin {
  0% { transform: rotate(0deg); }
  100% { transform: rotate(360deg); }
}

.analysis-result {
  margin-top: 2rem;
  padding: 1.5rem;
  background: linear-gradient(135deg, #f8f9ff 0%, #e8f0ff 100%);
  border-radius: 15px;
  border: 1px solid #e1e8ff;
}

.result-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 1rem;
}

.result-title {
  font-size: 1.5rem;
  font-weight: bold;
  color: #333;
  margin: 0;
}

.header-actions {
  display: flex;
  gap: 0.5rem;
  align-items: center;
}

.delete-button {
  background: rgba(255, 240, 240, 0.9);
  border: 1px solid #ffcccc;
  border-radius: 8px;
  padding: 0.5rem 1rem;
  display: flex;
  align-items: center;
  gap: 0.25rem;
  cursor: pointer;
  font-size: 0.9rem;
  color: #c33;
  transition: all 0.2s ease;
  font-weight: 500;
}

.delete-button:hover {
  background: #fff0f0;
  border-color: #ffaaaa;
  transform: translateY(-1px);
  box-shadow: 0 2px 8px rgba(204, 51, 51, 0.2);
}

.close-button {
  background: rgba(255, 255, 255, 0.9);
  border: 1px solid #e1e8ff;
  border-radius: 8px;
  width: 32px;
  height: 32px;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  font-size: 1.25rem;
  color: #666;
  transition: all 0.2s ease;
  padding: 0;
  flex-shrink: 0;
}

.close-button:hover {
  background: #fff;
  color: #c33;
  border-color: #fcc;
  transform: scale(1.1);
}

.agent-message {
  margin-bottom: 1.5rem;
  padding: 1rem;
  background: linear-gradient(135deg, #fff5e6 0%, #ffe6cc 100%);
  border-radius: 10px;
  border: 1px solid #ffd199;
}

.agent-message h4 {
  font-size: 1.1rem;
  color: #b8860b;
  margin-bottom: 0.5rem;
}

.agent-message p {
  color: #996633;
  line-height: 1.6;
  margin: 0;
}

.analysis-text {
  margin-bottom: 1.5rem;
}

.analysis-text h4 {
  font-size: 1.1rem;
  color: #333;
  margin-bottom: 0.5rem;
}

.analysis-text p {
  color: #555;
  line-height: 1.6;
}

.nutrition-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 1rem;
}

.nutrition-card {
  background: white;
  padding: 1rem;
  border-radius: 10px;
  text-align: center;
  box-shadow: 0 2px 10px rgba(0, 0, 0, 0.05);
  border: 1px solid rgba(102, 126, 234, 0.1);
}

.nutrition-label {
  display: block;
  font-size: 0.875rem;
  color: #666;
  margin-bottom: 0.25rem;
  font-weight: 500;
}

.nutrition-value {
  display: block;
  font-size: 1.5rem;
  font-weight: bold;
  color: #333;
}

.nutrition-unit {
  display: block;
  font-size: 0.75rem;
  color: #888;
  margin-top: 0.25rem;
}

.error-message {
  margin-top: 1rem;
  padding: 1rem;
  background: #fee;
  border: 1px solid #fcc;
  border-radius: 8px;
  color: #c33;
  text-align: center;
}

@media (max-width: 768px) {
  .form-card {
    margin: 0 1rem;
    padding: 1.5rem;
  }

  .form-title {
    font-size: 1.5rem;
  }

  .form-row {
    flex-direction: column;
  }

  .datetime-group {
    flex: 1 1 auto;
    width: 100%;
  }

  .nutrition-grid {
    grid-template-columns: repeat(2, 1fr);
  }
}

.photo-section { margin-bottom: 1rem; }
.photo-button {
  background: #f0f4ff; border: 2px dashed #b4c5ff; color: #4458a8;
  padding: 0.75rem 1.25rem; border-radius: 10px; cursor: pointer;
  font-size: 1rem; font-weight: 500;
}
.photo-button:hover:not(:disabled) { background: #e4ebff; }
.photo-preview {
  position: relative; display: inline-block;
  border: 1px solid #e1e5e9; border-radius: 10px; overflow: hidden;
}
.photo-preview img { display: block; max-width: 240px; max-height: 240px; }
.photo-remove {
  position: absolute; top: 6px; right: 6px;
  background: rgba(0,0,0,0.6); color: white; border: none;
  border-radius: 50%; width: 28px; height: 28px; cursor: pointer; font-size: 1rem;
}
.photo-stage { padding: 0.5rem 0.75rem; font-size: 0.875rem; color: #555; background: #f8f9ff; }
.photo-error { padding: 0.5rem 0.75rem; font-size: 0.875rem; color: #c33; background: #fee; }
</style>
