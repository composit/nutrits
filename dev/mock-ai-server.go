package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"regexp"
	"strconv"
)

var port = getEnvOrDefault("PORT", "8081")

// Request/Response structures
type InvokeAgentRequest struct {
	Prompt string `json:"prompt"`
}

type InvokeAgentResponse struct {
	Response   string    `json:"response"`
	StopReason string    `json:"stopReason"`
	Trace      TraceInfo `json:"trace"`
}

type TraceInfo struct {
	Enabled bool          `json:"enabled"`
	Traces  []interface{} `json:"traces"`
}

type ConverseRequest struct {
	Messages []Message `json:"messages"`
}

type Message struct {
	Role    string    `json:"role"`
	Content []Content `json:"content"`
}

type Content struct {
	Text string `json:"text"`
}

type ConverseResponse struct {
	Output     OutputMessage `json:"output"`
	StopReason string        `json:"stopReason"`
	Usage      UsageInfo     `json:"usage"`
}

type OutputMessage struct {
	Message Message `json:"message"`
}

type UsageInfo struct {
	InputTokens  int `json:"inputTokens"`
	OutputTokens int `json:"outputTokens"`
	TotalTokens  int `json:"totalTokens"`
}

// Nutrition structures
type NutritionData struct {
	Calories       float64 `json:"calories"`
	ProteinG       float64 `json:"protein_g"`
	CarbohydratesG float64 `json:"carbohydrates_g"`
	FatG           float64 `json:"fat_g"`
	FiberG         float64 `json:"fiber_g"`
	SugarG         float64 `json:"sugar_g"`
	SaturatedFatG  float64 `json:"saturated_fat_g"`
	SodiumMg       float64 `json:"sodium_mg"`
	CholesterolMg  float64 `json:"cholesterol_mg"`
	VitaminAMcg    float64 `json:"vitamin_a_mcg"`
	VitaminCMg     float64 `json:"vitamin_c_mg"`
	VitaminDMcg    float64 `json:"vitamin_d_mcg"`
	CalciumMg      float64 `json:"calcium_mg"`
	IronMg         float64 `json:"iron_mg"`
	PotassiumMg    float64 `json:"potassium_mg"`
}

type NutritionResponse struct {
	Analysis    string        `json:"analysis"`
	Nutrition   NutritionData `json:"nutrition"`
	RawUSDAData []interface{} `json:"raw_usda_data"`
}

func extractMealDescription(prompt string) string {
	re := regexp.MustCompile(`following meal: "([^"]+)"`)
	matches := re.FindStringSubmatch(prompt)
	if len(matches) > 1 {
		return matches[1]
	}
	return "unknown meal"
}

func generateMockNutrition(mealDescription string) NutritionResponse {
	baseCalories := float64(300 + len(mealDescription)*2)

	return NutritionResponse{
		Analysis: fmt.Sprintf("Mock analysis: %s appears to be a typical meal with estimated nutritional content. "+
			"This is a development mock response.",
			mealDescription),
		Nutrition: NutritionData{
			Calories:       baseCalories,
			ProteinG:       math.Round(baseCalories*0.15/4*10) / 10,
			CarbohydratesG: math.Round(baseCalories*0.50/4*10) / 10,
			FatG:           math.Round(baseCalories*0.35/9*10) / 10,
			FiberG:         8.0,
			SugarG:         12.0,
			SaturatedFatG:  5.0,
			SodiumMg:       650.0,
			CholesterolMg:  45.0,
			VitaminAMcg:    350.0,
			VitaminCMg:     25.0,
			VitaminDMcg:    2.5,
			CalciumMg:      200.0,
			IronMg:         3.5,
			PotassiumMg:    450.0,
		},
		RawUSDAData: []interface{}{
			map[string]interface{}{
				"fdcId":       "123456",
				"description": fmt.Sprintf("Mock data for: %s", mealDescription),
				"dataType":    "Survey (FNDDS)",
			},
		},
	}
}

func generateChatResponse(question string, mealCount int) string {
	return fmt.Sprintf("Mock chat response: Based on your %d meals, here's what I can tell you about '%s'. "+
		"This is a development mock response.", mealCount, question)
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	response := map[string]string{
		"status":  "healthy",
		"service": "mock-ai",
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func invokeAgentHandler(w http.ResponseWriter, r *http.Request) {
	var req InvokeAgentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error": "Invalid request"}`, http.StatusBadRequest)
		return
	}

	if req.Prompt == "" {
		http.Error(w, `{"error": "prompt is required"}`, http.StatusBadRequest)
		return
	}

	var responseText string

	// Determine if this is a meal analysis or chat request
	if regexp.MustCompile(`MEAL HISTORY`).MatchString(req.Prompt) &&
		regexp.MustCompile(`USER QUESTION:`).MatchString(req.Prompt) {
		// This is a chat request
		questionRe := regexp.MustCompile(`USER QUESTION: (.+?)(?:\n|$)`)
		matches := questionRe.FindStringSubmatch(req.Prompt)
		question := "unknown"
		if len(matches) > 1 {
			question = matches[1]
		}

		mealCountRe := regexp.MustCompile(`MEAL HISTORY \((\d+) meals\)`)
		mealMatches := mealCountRe.FindStringSubmatch(req.Prompt)
		mealCount := 0
		if len(mealMatches) > 1 {
			mealCount, _ = strconv.Atoi(mealMatches[1])
		}

		responseText = generateChatResponse(question, mealCount)
	} else {
		// This is a meal analysis request
		mealDescription := extractMealDescription(req.Prompt)
		responseData := generateMockNutrition(mealDescription)
		responseBytes, _ := json.MarshalIndent(responseData, "", "  ")
		responseText = string(responseBytes)
	}

	response := InvokeAgentResponse{
		Response:   responseText,
		StopReason: "end_turn",
		Trace: TraceInfo{
			Enabled: true,
			Traces:  []interface{}{},
		},
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func converseHandler(w http.ResponseWriter, r *http.Request) {
	var req ConverseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error": "Invalid request"}`, http.StatusBadRequest)
		return
	}

	if len(req.Messages) == 0 {
		http.Error(w, `{"error": "messages are required"}`, http.StatusBadRequest)
		return
	}

	// Extract the last user message
	var lastMessage string
	for i := len(req.Messages) - 1; i >= 0; i-- {
		if req.Messages[i].Role == "user" && len(req.Messages[i].Content) > 0 {
			lastMessage = req.Messages[i].Content[0].Text
			break
		}
	}

	if lastMessage == "" {
		http.Error(w, `{"error": "No user message found"}`, http.StatusBadRequest)
		return
	}

	mealDescription := extractMealDescription(lastMessage)
	responseData := generateMockNutrition(mealDescription)
	responseBytes, _ := json.MarshalIndent(responseData, "", "  ")

	response := ConverseResponse{
		Output: OutputMessage{
			Message: Message{
				Role: "assistant",
				Content: []Content{
					{Text: string(responseBytes)},
				},
			},
		},
		StopReason: "end_turn",
		Usage: UsageInfo{
			InputTokens:  100,
			OutputTokens: 200,
			TotalTokens:  300,
		},
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func main() {
	log.Printf("Starting mock AI service on port %s", port)
	log.Println("This service mocks AWS Bedrock for local development")

	http.HandleFunc("/health", healthHandler)
	http.HandleFunc("/invoke-agent", invokeAgentHandler)
	http.HandleFunc("/converse", converseHandler)

	log.Fatal(http.ListenAndServe(":"+port, nil))
}
