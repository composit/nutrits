package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"time"
)

var (
	port         = getEnvOrDefault("PORT", "8081")
	usdaMockURL  = os.Getenv("USDA_MOCK_URL")
)

// Request/Response structures
type InvokeAgentRequest struct {
	Prompt string `json:"prompt"`
}

type InvokeAgentResponse struct {
	Response   string      `json:"response"`
	StopReason string      `json:"stopReason"`
	Trace      TraceInfo   `json:"trace"`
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
	Analysis     string          `json:"analysis"`
	Nutrition    NutritionData   `json:"nutrition"`
	RawUSDAData  []interface{}   `json:"raw_usda_data"`
}

type USDASearchResponse struct {
	Foods []USDAFood `json:"foods"`
}

type USDAFood struct {
	FdcID       int    `json:"fdcId"`
	Description string `json:"description"`
}

type USDAFoodDetails struct {
	FdcID         int              `json:"fdcId"`
	Description   string           `json:"description"`
	DataType      string           `json:"dataType"`
	FoodNutrients []USDANutrient   `json:"foodNutrients"`
}

type USDANutrient struct {
	Nutrient     *NutrientInfo `json:"nutrient,omitempty"`
	NutrientName string        `json:"nutrientName,omitempty"`
	Amount       float64       `json:"amount,omitempty"`
	Value        float64       `json:"value,omitempty"`
}

type NutrientInfo struct {
	Name string `json:"name"`
}

func extractMealDescription(prompt string) string {
	re := regexp.MustCompile(`following meal: "([^"]+)"`)
	matches := re.FindStringSubmatch(prompt)
	if len(matches) > 1 {
		return matches[1]
	}
	return "unknown meal"
}

func searchUSDAFood(query string) (*USDAFood, error) {
	if usdaMockURL == "" {
		return nil, nil
	}

	client := &http.Client{Timeout: 5 * time.Second}
	url := fmt.Sprintf("%s/fdc/v1/foods/search?query=%s&pageSize=1", usdaMockURL, query)

	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("USDA search failed with status %d", resp.StatusCode)
	}

	var searchResp USDASearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&searchResp); err != nil {
		return nil, err
	}

	if len(searchResp.Foods) > 0 {
		return &searchResp.Foods[0], nil
	}

	return nil, nil
}

func getUSDAFoodDetails(fdcID int) (*USDAFoodDetails, error) {
	if usdaMockURL == "" {
		return nil, nil
	}

	client := &http.Client{Timeout: 5 * time.Second}
	url := fmt.Sprintf("%s/fdc/v1/food/%d", usdaMockURL, fdcID)

	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("USDA details failed with status %d", resp.StatusCode)
	}

	var details USDAFoodDetails
	if err := json.NewDecoder(resp.Body).Decode(&details); err != nil {
		return nil, err
	}

	return &details, nil
}

func extractNutritionFromUSDA(foodData *USDAFoodDetails) NutritionData {
	nutrition := NutritionData{}

	nutrientMap := map[string]*float64{
		"Energy":                          &nutrition.Calories,
		"Protein":                         &nutrition.ProteinG,
		"Carbohydrate, by difference":     &nutrition.CarbohydratesG,
		"Total lipid (fat)":               &nutrition.FatG,
		"Fiber, total dietary":            &nutrition.FiberG,
		"Sugars, total":                   &nutrition.SugarG,
		"Fatty acids, total saturated":    &nutrition.SaturatedFatG,
		"Sodium, Na":                      &nutrition.SodiumMg,
		"Cholesterol":                     &nutrition.CholesterolMg,
		"Vitamin A, RAE":                  &nutrition.VitaminAMcg,
		"Vitamin C, total ascorbic acid":  &nutrition.VitaminCMg,
		"Vitamin D (D2 + D3)":             &nutrition.VitaminDMcg,
		"Calcium, Ca":                     &nutrition.CalciumMg,
		"Iron, Fe":                        &nutrition.IronMg,
		"Potassium, K":                    &nutrition.PotassiumMg,
	}

	for _, nutrient := range foodData.FoodNutrients {
		var nutrientName string
		var amount float64

		if nutrient.Nutrient != nil {
			nutrientName = nutrient.Nutrient.Name
		} else {
			nutrientName = nutrient.NutrientName
		}

		if nutrient.Amount > 0 {
			amount = nutrient.Amount
		} else {
			amount = nutrient.Value
		}

		if target, exists := nutrientMap[nutrientName]; exists {
			*target = math.Round(amount*100) / 100
		}
	}

	return nutrition
}

func generateNutritionWithUSDA(mealDescription string) NutritionResponse {
	food, err := searchUSDAFood(mealDescription)
	if err != nil {
		log.Printf("Error searching USDA: %v", err)
	}

	if food != nil {
		details, err := getUSDAFoodDetails(food.FdcID)
		if err != nil {
			log.Printf("Error getting USDA details: %v", err)
		}

		if details != nil {
			nutrition := extractNutritionFromUSDA(details)
			return NutritionResponse{
				Analysis: fmt.Sprintf("Analyzed '%s' using USDA Food Data Central. "+
					"Found: %s. "+
					"Note: This is a simplified analysis for development. In production, "+
					"the AI agent would analyze all components and provide portion-adjusted values.",
					mealDescription, details.Description),
				Nutrition:   nutrition,
				RawUSDAData: []interface{}{details},
			}
		}
	}

	return generateMockNutrition(mealDescription)
}

func generateMockNutrition(mealDescription string) NutritionResponse {
	baseCalories := float64(300 + len(mealDescription)*2)

	return NutritionResponse{
		Analysis: fmt.Sprintf("Mock analysis: %s appears to be a typical meal with estimated nutritional content. "+
			"This is a development mock response. In production, this would be analyzed by AWS Bedrock with USDA data.",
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
				"description": fmt.Sprintf("Mock USDA data for: %s", mealDescription),
				"dataType":    "Survey (FNDDS)",
				"foodNutrients": []map[string]interface{}{
					{
						"nutrientId":   1008,
						"nutrientName": "Energy",
						"value":        baseCalories,
						"unitName":     "kcal",
					},
					{
						"nutrientId":   1003,
						"nutrientName": "Protein",
						"value":        math.Round(baseCalories*0.15/4*10) / 10,
						"unitName":     "g",
					},
				},
			},
		},
	}
}

func generateChatResponse(question string, mealCount int) string {
	return fmt.Sprintf("Mock chat response: Based on your %d meals, here's what I can tell you about '%s'. "+
		"This is a development mock response. In production, Claude Sonnet would provide detailed insights "+
		"based on your actual meal history data.", mealCount, question)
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

		var responseData NutritionResponse
		if usdaMockURL != "" {
			responseData = generateNutritionWithUSDA(mealDescription)
		} else {
			responseData = generateMockNutrition(mealDescription)
		}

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

	// Generate response similar to invoke-agent
	mealDescription := extractMealDescription(lastMessage)

	var responseData NutritionResponse
	if usdaMockURL != "" {
		responseData = generateNutritionWithUSDA(mealDescription)
	} else {
		responseData = generateMockNutrition(mealDescription)
	}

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
	if usdaMockURL != "" {
		log.Printf("Using USDA service at: %s", usdaMockURL)
		log.Println("Will fetch real nutrition data from USDA Food Data Central")
	} else {
		log.Println("USDA service not configured - using mock nutrition data")
	}

	http.HandleFunc("/health", healthHandler)
	http.HandleFunc("/invoke-agent", invokeAgentHandler)
	http.HandleFunc("/converse", converseHandler)

	log.Fatal(http.ListenAndServe(":"+port, nil))
}
