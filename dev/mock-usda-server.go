package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

var (
	port             = getEnvOrDefault("PORT", "8082")
	realUSDAAPIKey   = os.Getenv("REAL_USDA_API_KEY")
	realUSDABaseURL  = "https://api.nal.usda.gov/fdc/v1"
)

// Mock food database
type FoodNutrient struct {
	NutrientID   int     `json:"nutrientId"`
	NutrientName string  `json:"nutrientName"`
	Value        float64 `json:"value"`
	UnitName     string  `json:"unitName"`
}

type FoodData struct {
	FdcID         int            `json:"fdcId"`
	Description   string         `json:"description"`
	DataType      string         `json:"dataType"`
	FoodNutrients []FoodNutrient `json:"foodNutrients"`
}

type SearchResponse struct {
	TotalHits   int            `json:"totalHits"`
	CurrentPage int            `json:"currentPage"`
	TotalPages  int            `json:"totalPages"`
	Foods       []SearchResult `json:"foods"`
}

type SearchResult struct {
	FdcID       int     `json:"fdcId"`
	Description string  `json:"description"`
	DataType    string  `json:"dataType"`
	Score       float64 `json:"score"`
}

var mockFoods = map[string]FoodData{
	"chicken": {
		FdcID:       171477,
		Description: "Chicken, broilers or fryers, breast, meat only, cooked, roasted",
		DataType:    "Survey (FNDDS)",
		FoodNutrients: []FoodNutrient{
			{NutrientID: 1008, NutrientName: "Energy", Value: 165, UnitName: "kcal"},
			{NutrientID: 1003, NutrientName: "Protein", Value: 31.0, UnitName: "g"},
			{NutrientID: 1004, NutrientName: "Total lipid (fat)", Value: 3.6, UnitName: "g"},
			{NutrientID: 1005, NutrientName: "Carbohydrate, by difference", Value: 0, UnitName: "g"},
			{NutrientID: 1079, NutrientName: "Fiber, total dietary", Value: 0, UnitName: "g"},
			{NutrientID: 2000, NutrientName: "Sugars, total", Value: 0, UnitName: "g"},
		},
	},
	"rice": {
		FdcID:       168878,
		Description: "Rice, white, long-grain, regular, enriched, cooked",
		DataType:    "Survey (FNDDS)",
		FoodNutrients: []FoodNutrient{
			{NutrientID: 1008, NutrientName: "Energy", Value: 130, UnitName: "kcal"},
			{NutrientID: 1003, NutrientName: "Protein", Value: 2.7, UnitName: "g"},
			{NutrientID: 1004, NutrientName: "Total lipid (fat)", Value: 0.3, UnitName: "g"},
			{NutrientID: 1005, NutrientName: "Carbohydrate, by difference", Value: 28.2, UnitName: "g"},
			{NutrientID: 1079, NutrientName: "Fiber, total dietary", Value: 0.4, UnitName: "g"},
			{NutrientID: 2000, NutrientName: "Sugars, total", Value: 0.1, UnitName: "g"},
		},
	},
	"broccoli": {
		FdcID:       170379,
		Description: "Broccoli, cooked, boiled, drained, without salt",
		DataType:    "Survey (FNDDS)",
		FoodNutrients: []FoodNutrient{
			{NutrientID: 1008, NutrientName: "Energy", Value: 35, UnitName: "kcal"},
			{NutrientID: 1003, NutrientName: "Protein", Value: 2.4, UnitName: "g"},
			{NutrientID: 1004, NutrientName: "Total lipid (fat)", Value: 0.4, UnitName: "g"},
			{NutrientID: 1005, NutrientName: "Carbohydrate, by difference", Value: 7.2, UnitName: "g"},
			{NutrientID: 1079, NutrientName: "Fiber, total dietary", Value: 3.3, UnitName: "g"},
			{NutrientID: 2000, NutrientName: "Sugars, total", Value: 1.4, UnitName: "g"},
			{NutrientID: 1106, NutrientName: "Vitamin A, IU", Value: 1548, UnitName: "IU"},
			{NutrientID: 1162, NutrientName: "Vitamin C, total ascorbic acid", Value: 64.9, UnitName: "mg"},
		},
	},
	"apple": {
		FdcID:       171688,
		Description: "Apples, raw, with skin",
		DataType:    "Survey (FNDDS)",
		FoodNutrients: []FoodNutrient{
			{NutrientID: 1008, NutrientName: "Energy", Value: 52, UnitName: "kcal"},
			{NutrientID: 1003, NutrientName: "Protein", Value: 0.3, UnitName: "g"},
			{NutrientID: 1004, NutrientName: "Total lipid (fat)", Value: 0.2, UnitName: "g"},
			{NutrientID: 1005, NutrientName: "Carbohydrate, by difference", Value: 13.8, UnitName: "g"},
			{NutrientID: 1079, NutrientName: "Fiber, total dietary", Value: 2.4, UnitName: "g"},
			{NutrientID: 2000, NutrientName: "Sugars, total", Value: 10.4, UnitName: "g"},
		},
	},
	"salmon": {
		FdcID:       175167,
		Description: "Fish, salmon, Atlantic, farmed, cooked, dry heat",
		DataType:    "Survey (FNDDS)",
		FoodNutrients: []FoodNutrient{
			{NutrientID: 1008, NutrientName: "Energy", Value: 206, UnitName: "kcal"},
			{NutrientID: 1003, NutrientName: "Protein", Value: 22.1, UnitName: "g"},
			{NutrientID: 1004, NutrientName: "Total lipid (fat)", Value: 12.4, UnitName: "g"},
			{NutrientID: 1005, NutrientName: "Carbohydrate, by difference", Value: 0, UnitName: "g"},
			{NutrientID: 1258, NutrientName: "Fatty acids, total saturated", Value: 2.5, UnitName: "g"},
		},
	},
}

func findMockFood(query string) FoodData {
	queryLower := strings.ToLower(query)
	for key, food := range mockFoods {
		if strings.Contains(queryLower, key) {
			return food
		}
	}
	// Default fallback
	return FoodData{
		FdcID:       999999,
		Description: fmt.Sprintf("Mock food result for: %s", query),
		DataType:    "Survey (FNDDS)",
		FoodNutrients: []FoodNutrient{
			{NutrientID: 1008, NutrientName: "Energy", Value: 150, UnitName: "kcal"},
			{NutrientID: 1003, NutrientName: "Protein", Value: 10.0, UnitName: "g"},
		},
	}
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	mode := "mock"
	if realUSDAAPIKey != "" {
		mode = "proxy"
	}
	response := map[string]string{
		"status":  "healthy",
		"service": "mock-usda",
		"mode":    mode,
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func searchFoodsHandler(w http.ResponseWriter, r *http.Request) {
	var query string
	var pageSize int = 10

	if r.Method == "GET" {
		query = r.URL.Query().Get("query")
		if ps := r.URL.Query().Get("pageSize"); ps != "" {
			if val, err := strconv.Atoi(ps); err == nil {
				pageSize = val
			}
		}
	} else if r.Method == "POST" {
		var reqData map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&reqData); err == nil {
			if q, ok := reqData["query"].(string); ok {
				query = q
			}
			if ps, ok := reqData["pageSize"].(float64); ok {
				pageSize = int(ps)
			}
		}
	}

	// If real API key is provided, proxy to real USDA API
	if realUSDAAPIKey != "" {
		proxyToRealUSDA(w, "search", query, pageSize, 0)
		return
	}

	// Otherwise return mock data
	mockFood := findMockFood(query)

	response := SearchResponse{
		TotalHits:   1,
		CurrentPage: 1,
		TotalPages:  1,
		Foods: []SearchResult{
			{
				FdcID:       mockFood.FdcID,
				Description: mockFood.Description,
				DataType:    mockFood.DataType,
				Score:       100.0,
			},
		},
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func getFoodDetailsHandler(w http.ResponseWriter, r *http.Request) {
	// Extract fdc_id from path
	path := strings.TrimPrefix(r.URL.Path, "/fdc/v1/food/")
	fdcID, err := strconv.Atoi(path)
	if err != nil {
		http.Error(w, "Invalid FDC ID", http.StatusBadRequest)
		return
	}

	// If real API key is provided, proxy to real USDA API
	if realUSDAAPIKey != "" {
		proxyToRealUSDA(w, "details", "", 0, fdcID)
		return
	}

	// Otherwise return mock data
	// Try to find matching food by FDC ID
	for _, food := range mockFoods {
		if food.FdcID == fdcID {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(food)
			return
		}
	}

	// Default fallback
	response := FoodData{
		FdcID:       fdcID,
		Description: fmt.Sprintf("Mock food with ID %d", fdcID),
		DataType:    "Survey (FNDDS)",
		FoodNutrients: []FoodNutrient{
			{NutrientID: 1008, NutrientName: "Energy", Value: 150, UnitName: "kcal"},
			{NutrientID: 1003, NutrientName: "Protein", Value: 10.0, UnitName: "g"},
		},
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func proxyToRealUSDA(w http.ResponseWriter, endpoint, query string, pageSize, fdcID int) {
	client := &http.Client{Timeout: 10 * time.Second}
	var url string

	if endpoint == "search" {
		url = fmt.Sprintf("%s/foods/search?query=%s&pageSize=%d&api_key=%s",
			realUSDABaseURL, query, pageSize, realUSDAAPIKey)
	} else {
		url = fmt.Sprintf("%s/food/%d?api_key=%s",
			realUSDABaseURL, fdcID, realUSDAAPIKey)
	}

	resp, err := client.Get(url)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to proxy to real USDA API: %v", err), http.StatusInternalServerError)
		return
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to read response: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	w.Write(body)
}

func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func main() {
	log.Printf("Starting mock USDA service on port %s", port)
	if realUSDAAPIKey != "" {
		log.Println("Running in PROXY mode - will forward requests to real USDA API")
	} else {
		log.Println("Running in MOCK mode - will return canned responses")
		log.Println("Set REAL_USDA_API_KEY environment variable to proxy to real API")
	}

	http.HandleFunc("/health", healthHandler)
	http.HandleFunc("/fdc/v1/foods/search", searchFoodsHandler)
	http.HandleFunc("/fdc/v1/food/", getFoodDetailsHandler)

	log.Fatal(http.ListenAndServe(":"+port, nil))
}
