package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		status         int
		data           any
		expectedBody   string
		expectedStatus int
	}{
		{
			name:           "simple object",
			status:         http.StatusOK,
			data:           map[string]string{"message": "hello"},
			expectedBody:   `{"message":"hello"}`,
			expectedStatus: http.StatusOK,
		},
		{
			name:           "nil data",
			status:         http.StatusNoContent,
			data:           nil,
			expectedBody:   "",
			expectedStatus: http.StatusNoContent,
		},
		{
			name:   "complex object",
			status: http.StatusCreated,
			data: map[string]any{
				"id":    123,
				"name":  "test",
				"items": []int{1, 2, 3},
			},
			expectedStatus: http.StatusCreated,
		},
		{
			name:           "error status",
			status:         http.StatusInternalServerError,
			data:           map[string]string{"error": "something went wrong"},
			expectedBody:   `{"error":"something went wrong"}`,
			expectedStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rr := httptest.NewRecorder()
			JSON(rr, tt.status, tt.data)

			// Check status
			if rr.Code != tt.expectedStatus {
				t.Errorf("JSON() status = %d, want %d", rr.Code, tt.expectedStatus)
			}

			// Check content type
			contentType := rr.Header().Get("Content-Type")
			if contentType != "application/json" {
				t.Errorf("JSON() Content-Type = %q, want 'application/json'", contentType)
			}

			// Check CORS headers
			checkCORSHeaders(t, rr)

			// Check body if expected
			if tt.expectedBody != "" {
				var got, expected map[string]any
				if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
					t.Fatalf("Failed to parse response body: %v", err)
				}
				if err := json.Unmarshal([]byte(tt.expectedBody), &expected); err != nil {
					t.Fatalf("Failed to parse expected body: %v", err)
				}
				// Compare key values
				for key, wantVal := range expected {
					if gotVal, ok := got[key]; !ok || gotVal != wantVal {
						t.Errorf("JSON() body[%q] = %v, want %v", key, gotVal, wantVal)
					}
				}
			}
		})
	}
}

func TestError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		status         int
		message        string
		expectedStatus int
	}{
		{
			name:           "bad request",
			status:         http.StatusBadRequest,
			message:        "invalid input",
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "not found",
			status:         http.StatusNotFound,
			message:        "resource not found",
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "internal error",
			status:         http.StatusInternalServerError,
			message:        "something went wrong",
			expectedStatus: http.StatusInternalServerError,
		},
		{
			name:           "unauthorized",
			status:         http.StatusUnauthorized,
			message:        "authentication required",
			expectedStatus: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rr := httptest.NewRecorder()
			Error(rr, tt.status, tt.message)

			// Check status
			if rr.Code != tt.expectedStatus {
				t.Errorf("Error() status = %d, want %d", rr.Code, tt.expectedStatus)
			}

			// Check error in body
			var response map[string]string
			if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
				t.Fatalf("Failed to parse response body: %v", err)
			}

			if response["error"] != tt.message {
				t.Errorf("Error() body = %q, want %q", response["error"], tt.message)
			}
		})
	}
}

func TestHandleCORS(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		method         string
		expectedResult bool
		expectedStatus int
	}{
		{
			name:           "OPTIONS request",
			method:         http.MethodOptions,
			expectedResult: true,
			expectedStatus: http.StatusOK,
		},
		{
			name:           "GET request",
			method:         http.MethodGet,
			expectedResult: false,
			expectedStatus: http.StatusOK, // Default status from recorder
		},
		{
			name:           "POST request",
			method:         http.MethodPost,
			expectedResult: false,
			expectedStatus: http.StatusOK,
		},
		{
			name:           "PUT request",
			method:         http.MethodPut,
			expectedResult: false,
			expectedStatus: http.StatusOK,
		},
		{
			name:           "DELETE request",
			method:         http.MethodDelete,
			expectedResult: false,
			expectedStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rr := httptest.NewRecorder()
			req := httptest.NewRequest(tt.method, "/test", nil)

			result := HandleCORS(rr, req)

			if result != tt.expectedResult {
				t.Errorf("HandleCORS() = %v, want %v", result, tt.expectedResult)
			}

			// For OPTIONS requests, check CORS headers were set
			if tt.method == http.MethodOptions {
				checkCORSHeaders(t, rr)
				if rr.Code != http.StatusOK {
					t.Errorf("HandleCORS() status = %d, want %d", rr.Code, http.StatusOK)
				}
			}
		})
	}
}

func TestSetCORSHeaders_WithEnvVar(t *testing.T) {
	// Test with custom CORS origin
	originalOrigin := os.Getenv("CORS_ALLOWED_ORIGIN")
	os.Setenv("CORS_ALLOWED_ORIGIN", "https://example.com")
	t.Cleanup(func() {
		if originalOrigin != "" {
			os.Setenv("CORS_ALLOWED_ORIGIN", originalOrigin)
		} else {
			os.Unsetenv("CORS_ALLOWED_ORIGIN")
		}
	})

	rr := httptest.NewRecorder()
	JSON(rr, http.StatusOK, map[string]string{"test": "value"})

	origin := rr.Header().Get("Access-Control-Allow-Origin")
	if origin != "https://example.com" {
		t.Errorf("CORS origin = %q, want 'https://example.com'", origin)
	}
}

func TestSetCORSHeaders_DefaultOrigin(t *testing.T) {
	// Test without CORS origin (should default to *)
	originalOrigin := os.Getenv("CORS_ALLOWED_ORIGIN")
	os.Unsetenv("CORS_ALLOWED_ORIGIN")
	t.Cleanup(func() {
		if originalOrigin != "" {
			os.Setenv("CORS_ALLOWED_ORIGIN", originalOrigin)
		}
	})

	rr := httptest.NewRecorder()
	JSON(rr, http.StatusOK, map[string]string{"test": "value"})

	origin := rr.Header().Get("Access-Control-Allow-Origin")
	if origin != "*" {
		t.Errorf("CORS origin = %q, want '*'", origin)
	}
}

// Helper function to check CORS headers
func checkCORSHeaders(t *testing.T, rr *httptest.ResponseRecorder) {
	t.Helper()

	allowOrigin := rr.Header().Get("Access-Control-Allow-Origin")
	if allowOrigin == "" {
		t.Error("Missing Access-Control-Allow-Origin header")
	}

	allowMethods := rr.Header().Get("Access-Control-Allow-Methods")
	if allowMethods == "" {
		t.Error("Missing Access-Control-Allow-Methods header")
	}

	allowHeaders := rr.Header().Get("Access-Control-Allow-Headers")
	if allowHeaders == "" {
		t.Error("Missing Access-Control-Allow-Headers header")
	}
}

// Benchmark tests
func BenchmarkJSON(b *testing.B) {
	data := map[string]any{
		"id":       123,
		"name":     "test",
		"calories": 350,
		"items":    []string{"apple", "banana", "orange"},
	}

	for i := 0; i < b.N; i++ {
		rr := httptest.NewRecorder()
		JSON(rr, http.StatusOK, data)
	}
}

func BenchmarkError(b *testing.B) {
	for i := 0; i < b.N; i++ {
		rr := httptest.NewRecorder()
		Error(rr, http.StatusBadRequest, "invalid input")
	}
}

func BenchmarkHandleCORS(b *testing.B) {
	req := httptest.NewRequest(http.MethodOptions, "/test", nil)

	for i := 0; i < b.N; i++ {
		rr := httptest.NewRecorder()
		HandleCORS(rr, req)
	}
}
