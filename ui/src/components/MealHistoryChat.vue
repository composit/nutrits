<template>
  <div class="meal-history-chat">
    <div class="chat-header">
      <h2 class="chat-title">🤖 Ask Claude About Your Meals</h2>
      <p class="chat-subtitle">Get insights and analysis about your eating patterns</p>
    </div>
    
    <div class="chat-form">
      <div class="input-section">
        <textarea
          v-model="question"
          placeholder="Ask me anything about your meal history... (e.g., 'What are my most common foods?', 'How has my protein intake been?', 'Am I eating enough vegetables?')"
          rows="3"
          class="question-input"
          :disabled="isLoading"
        ></textarea>
        
        <button 
          @click="submitQuestion"
          :disabled="isLoading || !question.trim()"
          class="submit-button"
          :class="{ 'loading': isLoading }"
        >
          <span v-if="isLoading" class="loading-spinner"></span>
          {{ isLoading ? 'Analyzing...' : '🔍 Ask Claude' }}
        </button>
      </div>
      
      <div v-if="error" class="error-message">
        ⚠️ {{ error }}
      </div>
      
      <div v-if="response" class="response-section">
        <div class="response-header">
          <h3>Claude's Analysis</h3>
          <button @click="clearResponse" class="clear-button">✕</button>
        </div>
        <div class="response-content">
          <div class="user-question">
            <strong>Your question:</strong> {{ lastQuestion }}
          </div>
          <div class="claude-response">
            {{ response }}
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script>
import { ref } from 'vue'
import { chatMealHistory } from '../services/api'

export default {
  name: 'MealHistoryChat',
  props: {
    meals: {
      type: Array,
      required: true
    }
  },
  setup(props) {
    const question = ref('')
    const response = ref('')
    const lastQuestion = ref('')
    const isLoading = ref(false)
    const error = ref('')

    const submitQuestion = async () => {
      if (!question.value.trim()) return
      
      isLoading.value = true
      error.value = ''
      response.value = ''
      
      try {
        lastQuestion.value = question.value.trim()
        
        // Use the dedicated chat endpoint
        const result = await chatMealHistory({
          question: question.value.trim()
        })
        
        // Extract the response text (Claude's analysis)
        if (result.data.response) {
          response.value = result.data.response
        } else {
          response.value = "I've analyzed your meal history. Let me know if you'd like me to look at any specific aspects of your eating patterns."
        }
        
        question.value = ''
        
      } catch (err) {
        console.error('Failed to get meal analysis:', err)
        error.value = err.response?.data?.error || 'Failed to analyze meal history. Please try again.'
      } finally {
        isLoading.value = false
      }
    }
    
    const clearResponse = () => {
      response.value = ''
      lastQuestion.value = ''
      error.value = ''
    }

    return {
      question,
      response,
      lastQuestion,
      isLoading,
      error,
      submitQuestion,
      clearResponse
    }
  }
}
</script>

<style scoped>
.meal-history-chat {
  margin: 3rem 0;
  background: rgba(255, 255, 255, 0.1);
  border-radius: 15px;
  padding: 2rem;
  backdrop-filter: blur(10px);
  border: 1px solid rgba(255, 255, 255, 0.2);
}

.chat-header {
  text-align: center;
  margin-bottom: 2rem;
}

.chat-title {
  font-size: 2rem;
  font-weight: bold;
  color: white;
  text-shadow: 2px 2px 4px rgba(0, 0, 0, 0.3);
  margin: 0 0 0.5rem 0;
}

.chat-subtitle {
  color: rgba(255, 255, 255, 0.8);
  font-size: 1.1rem;
  margin: 0;
}

.input-section {
  display: flex;
  gap: 1rem;
  align-items: flex-end;
  margin-bottom: 1rem;
}

.question-input {
  flex: 1;
  padding: 1rem;
  border: 2px solid rgba(255, 255, 255, 0.3);
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.9);
  font-size: 1rem;
  font-family: inherit;
  resize: vertical;
  min-height: 80px;
  transition: all 0.3s ease;
}

.question-input:focus {
  outline: none;
  border-color: rgba(102, 126, 234, 0.6);
  box-shadow: 0 0 0 3px rgba(102, 126, 234, 0.1);
}

.question-input:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.submit-button {
  background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
  color: white;
  border: none;
  padding: 1rem 2rem;
  border-radius: 12px;
  font-size: 1rem;
  font-weight: 600;
  cursor: pointer;
  transition: all 0.3s ease;
  display: flex;
  align-items: center;
  gap: 0.5rem;
  white-space: nowrap;
  min-height: 56px;
}

.submit-button:hover:not(:disabled) {
  transform: translateY(-2px);
  box-shadow: 0 10px 25px rgba(102, 126, 234, 0.3);
}

.submit-button:disabled {
  opacity: 0.6;
  cursor: not-allowed;
  transform: none;
}

.submit-button.loading {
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

.error-message {
  padding: 1rem;
  background: rgba(255, 0, 0, 0.1);
  border: 1px solid rgba(255, 0, 0, 0.3);
  border-radius: 8px;
  color: #ff6b6b;
  text-align: center;
  margin-bottom: 1rem;
}

.response-section {
  background: rgba(255, 255, 255, 0.95);
  border-radius: 12px;
  padding: 1.5rem;
  margin-top: 1rem;
  box-shadow: 0 5px 15px rgba(0, 0, 0, 0.1);
}

.response-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 1rem;
  padding-bottom: 0.5rem;
  border-bottom: 2px solid #e1e8ff;
}

.response-header h3 {
  color: #333;
  font-size: 1.3rem;
  margin: 0;
}

.clear-button {
  background: none;
  border: none;
  font-size: 1.2rem;
  color: #666;
  cursor: pointer;
  padding: 0.25rem;
  border-radius: 4px;
  transition: all 0.3s ease;
}

.clear-button:hover {
  background: #f0f0f0;
  color: #333;
}

.user-question {
  background: #f8f9ff;
  padding: 1rem;
  border-radius: 8px;
  margin-bottom: 1rem;
  border-left: 4px solid #667eea;
  color: #333;
}

.claude-response {
  color: #444;
  line-height: 1.6;
  white-space: pre-wrap;
}

@media (max-width: 768px) {
  .meal-history-chat {
    margin: 2rem 0;
    padding: 1.5rem;
  }
  
  .chat-title {
    font-size: 1.5rem;
  }
  
  .input-section {
    flex-direction: column;
    align-items: stretch;
  }
  
  .submit-button {
    justify-content: center;
    padding: 1rem;
  }
  
  .response-section {
    padding: 1rem;
  }
}
</style>