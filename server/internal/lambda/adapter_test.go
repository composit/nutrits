package lambda

import (
	"context"
	"net/http"
	"testing"

	"github.com/aws/aws-lambda-go/events"
)

func TestNewAdapter(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	adapter := NewAdapter(handler)
	if adapter == nil {
		t.Fatal("NewAdapter() returned nil")
	}
	if adapter.handler == nil {
		t.Error("NewAdapter().handler is nil")
	}
}

func TestAdapterHandle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		handler        http.HandlerFunc
		event          events.APIGatewayProxyRequest
		expectedStatus int
		expectedBody   string
	}{
		{
			name: "simple GET request",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
				w.Write([]byte(`{"message":"hello"}`))
			},
			event: events.APIGatewayProxyRequest{
				HTTPMethod: "GET",
				Path:       "/test",
			},
			expectedStatus: http.StatusOK,
			expectedBody:   `{"message":"hello"}`,
		},
		{
			name: "POST with body",
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("Expected POST, got %s", r.Method)
				}
				w.WriteHeader(http.StatusCreated)
				w.Write([]byte(`{"id":123}`))
			},
			event: events.APIGatewayProxyRequest{
				HTTPMethod: "POST",
				Path:       "/items",
				Body:       `{"name":"test"}`,
			},
			expectedStatus: http.StatusCreated,
			expectedBody:   `{"id":123}`,
		},
		{
			name: "request with query parameters",
			handler: func(w http.ResponseWriter, r *http.Request) {
				id := r.URL.Query().Get("id")
				if id != "42" {
					t.Errorf("Expected query param id=42, got %q", id)
				}
				w.WriteHeader(http.StatusOK)
			},
			event: events.APIGatewayProxyRequest{
				HTTPMethod:            "GET",
				Path:                  "/items",
				QueryStringParameters: map[string]string{"id": "42"},
			},
			expectedStatus: http.StatusOK,
		},
		{
			name: "request with multi-value query parameters",
			handler: func(w http.ResponseWriter, r *http.Request) {
				ids := r.URL.Query()["id"]
				if len(ids) != 2 || ids[0] != "1" || ids[1] != "2" {
					t.Errorf("Expected ids=[1,2], got %v", ids)
				}
				w.WriteHeader(http.StatusOK)
			},
			event: events.APIGatewayProxyRequest{
				HTTPMethod:                     "GET",
				Path:                           "/items",
				MultiValueQueryStringParameters: map[string][]string{"id": {"1", "2"}},
			},
			expectedStatus: http.StatusOK,
		},
		{
			name: "request with headers",
			handler: func(w http.ResponseWriter, r *http.Request) {
				auth := r.Header.Get("Authorization")
				if auth != "Bearer token123" {
					t.Errorf("Expected Authorization header, got %q", auth)
				}
				w.WriteHeader(http.StatusOK)
			},
			event: events.APIGatewayProxyRequest{
				HTTPMethod: "GET",
				Path:       "/secure",
				Headers:    map[string]string{"Authorization": "Bearer token123"},
			},
			expectedStatus: http.StatusOK,
		},
		{
			name: "request with multi-value headers",
			handler: func(w http.ResponseWriter, r *http.Request) {
				accept := r.Header.Values("Accept")
				if len(accept) != 2 {
					t.Errorf("Expected 2 Accept headers, got %d", len(accept))
				}
				w.WriteHeader(http.StatusOK)
			},
			event: events.APIGatewayProxyRequest{
				HTTPMethod:        "GET",
				Path:              "/test",
				MultiValueHeaders: map[string][]string{"Accept": {"application/json", "text/plain"}},
			},
			expectedStatus: http.StatusOK,
		},
		{
			name: "handler returns error status",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusNotFound)
				w.Write([]byte(`{"error":"not found"}`))
			},
			event: events.APIGatewayProxyRequest{
				HTTPMethod: "GET",
				Path:       "/missing",
			},
			expectedStatus: http.StatusNotFound,
			expectedBody:   `{"error":"not found"}`,
		},
		{
			name: "handler sets response headers",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("X-Custom-Header", "custom-value")
				w.WriteHeader(http.StatusOK)
			},
			event: events.APIGatewayProxyRequest{
				HTTPMethod: "GET",
				Path:       "/test",
			},
			expectedStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			adapter := NewAdapter(tt.handler)
			response, err := adapter.Handle(context.Background(), tt.event)

			if err != nil {
				t.Fatalf("Handle() error = %v", err)
			}

			if response.StatusCode != tt.expectedStatus {
				t.Errorf("Handle() status = %d, want %d", response.StatusCode, tt.expectedStatus)
			}

			if tt.expectedBody != "" && response.Body != tt.expectedBody {
				t.Errorf("Handle() body = %q, want %q", response.Body, tt.expectedBody)
			}
		})
	}
}

func TestNewRequest(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		event         events.APIGatewayProxyRequest
		expectedPath  string
		expectedQuery string
	}{
		{
			name: "simple request",
			event: events.APIGatewayProxyRequest{
				HTTPMethod: "GET",
				Path:       "/api/test",
			},
			expectedPath: "/api/test",
		},
		{
			name: "request with query string",
			event: events.APIGatewayProxyRequest{
				HTTPMethod:            "GET",
				Path:                  "/api/items",
				QueryStringParameters: map[string]string{"limit": "10", "offset": "20"},
			},
			expectedPath: "/api/items",
		},
		{
			name: "request with body",
			event: events.APIGatewayProxyRequest{
				HTTPMethod: "POST",
				Path:       "/api/items",
				Body:       `{"name":"test item"}`,
			},
			expectedPath: "/api/items",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req, err := NewRequest(context.Background(), tt.event)
			if err != nil {
				t.Fatalf("NewRequest() error = %v", err)
			}

			if req.URL.Path != tt.expectedPath {
				t.Errorf("NewRequest().URL.Path = %q, want %q", req.URL.Path, tt.expectedPath)
			}

			if req.Method != tt.event.HTTPMethod {
				t.Errorf("NewRequest().Method = %q, want %q", req.Method, tt.event.HTTPMethod)
			}
		})
	}
}

func TestBuildQueryString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		single map[string]string
		multi  map[string][]string
	}{
		{
			name:   "single value params",
			single: map[string]string{"key1": "value1", "key2": "value2"},
			multi:  nil,
		},
		{
			name:   "multi value params",
			single: nil,
			multi:  map[string][]string{"key": {"value1", "value2"}},
		},
		{
			name:   "prefer multi over single",
			single: map[string]string{"key": "single"},
			multi:  map[string][]string{"key": {"multi1", "multi2"}},
		},
		{
			name:   "empty params",
			single: nil,
			multi:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result := buildQueryString(tt.single, tt.multi)

			// The result is a valid query string (URL-encoded)
			// We just check it doesn't panic and returns a string
			if result == "" && (len(tt.single) > 0 || len(tt.multi) > 0) {
				t.Error("buildQueryString() returned empty string for non-empty params")
			}
		})
	}
}

func TestResponseRecorder(t *testing.T) {
	t.Parallel()

	t.Run("default state", func(t *testing.T) {
		t.Parallel()

		rr := NewResponseRecorder()
		if rr.StatusCode != http.StatusOK {
			t.Errorf("default StatusCode = %d, want %d", rr.StatusCode, http.StatusOK)
		}
		if rr.Headers == nil {
			t.Error("Headers is nil")
		}
		if rr.Body == nil {
			t.Error("Body is nil")
		}
	})

	t.Run("write body", func(t *testing.T) {
		t.Parallel()

		rr := NewResponseRecorder()
		n, err := rr.Write([]byte("hello world"))

		if err != nil {
			t.Fatalf("Write() error = %v", err)
		}
		if n != 11 {
			t.Errorf("Write() = %d, want 11", n)
		}
		if rr.Body.String() != "hello world" {
			t.Errorf("Body = %q, want 'hello world'", rr.Body.String())
		}
	})

	t.Run("write header", func(t *testing.T) {
		t.Parallel()

		rr := NewResponseRecorder()
		rr.WriteHeader(http.StatusNotFound)

		if rr.StatusCode != http.StatusNotFound {
			t.Errorf("StatusCode = %d, want %d", rr.StatusCode, http.StatusNotFound)
		}
	})

	t.Run("set headers", func(t *testing.T) {
		t.Parallel()

		rr := NewResponseRecorder()
		rr.Header().Set("Content-Type", "application/json")
		rr.Header().Set("X-Custom", "value")

		if rr.Header().Get("Content-Type") != "application/json" {
			t.Error("Content-Type header not set correctly")
		}
		if rr.Header().Get("X-Custom") != "value" {
			t.Error("X-Custom header not set correctly")
		}
	})
}

func TestToAPIGatewayResponse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		setup          func(*ResponseRecorder)
		expectedStatus int
		expectedBody   string
	}{
		{
			name: "simple response",
			setup: func(rr *ResponseRecorder) {
				rr.WriteHeader(http.StatusOK)
				rr.Write([]byte("hello"))
			},
			expectedStatus: http.StatusOK,
			expectedBody:   "hello",
		},
		{
			name: "with headers",
			setup: func(rr *ResponseRecorder) {
				rr.Header().Set("Content-Type", "application/json")
				rr.WriteHeader(http.StatusCreated)
				rr.Write([]byte(`{"id":1}`))
			},
			expectedStatus: http.StatusCreated,
			expectedBody:   `{"id":1}`,
		},
		{
			name: "error response",
			setup: func(rr *ResponseRecorder) {
				rr.WriteHeader(http.StatusBadRequest)
				rr.Write([]byte(`{"error":"bad request"}`))
			},
			expectedStatus: http.StatusBadRequest,
			expectedBody:   `{"error":"bad request"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rr := NewResponseRecorder()
			tt.setup(rr)

			response := rr.ToAPIGatewayResponse()

			if response.StatusCode != tt.expectedStatus {
				t.Errorf("StatusCode = %d, want %d", response.StatusCode, tt.expectedStatus)
			}
			if response.Body != tt.expectedBody {
				t.Errorf("Body = %q, want %q", response.Body, tt.expectedBody)
			}
		})
	}
}

func TestResponseRecorderWithMultiValueHeaders(t *testing.T) {
	t.Parallel()

	rr := NewResponseRecorder()
	rr.Header().Add("Set-Cookie", "cookie1=value1")
	rr.Header().Add("Set-Cookie", "cookie2=value2")
	rr.WriteHeader(http.StatusOK)

	response := rr.ToAPIGatewayResponse()

	// API Gateway v1 format uses single-value headers, so only first value is kept
	cookie := response.Headers["Set-Cookie"]
	if cookie != "cookie1=value1" {
		t.Errorf("Set-Cookie header = %q, want 'cookie1=value1' (first value)", cookie)
	}
}

// Benchmark tests
func BenchmarkAdapterHandle(b *testing.B) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok"}`))
	})
	adapter := NewAdapter(handler)

	event := events.APIGatewayProxyRequest{
		HTTPMethod: "GET",
		Path:       "/test",
		Headers:    map[string]string{"Authorization": "Bearer token"},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		adapter.Handle(context.Background(), event)
	}
}

func BenchmarkNewRequest(b *testing.B) {
	event := events.APIGatewayProxyRequest{
		HTTPMethod:            "POST",
		Path:                  "/api/items",
		Body:                  `{"name":"test"}`,
		QueryStringParameters: map[string]string{"limit": "10"},
		Headers:               map[string]string{"Content-Type": "application/json"},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		NewRequest(context.Background(), event)
	}
}
