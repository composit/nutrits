package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestGenerateAndValidateJWT(t *testing.T) {
	t.Parallel()

	// Set up JWT secret for testing
	originalSecret := os.Getenv("JWT_SECRET")
	os.Setenv("JWT_SECRET", "test-secret-key-for-testing")
	t.Cleanup(func() {
		if originalSecret != "" {
			os.Setenv("JWT_SECRET", originalSecret)
		} else {
			os.Unsetenv("JWT_SECRET")
		}
	})

	tests := []struct {
		name      string
		userID    int
		wantError bool
	}{
		{
			name:      "valid user ID",
			userID:    123,
			wantError: false,
		},
		{
			name:      "zero user ID",
			userID:    0,
			wantError: false,
		},
		{
			name:      "large user ID",
			userID:    999999,
			wantError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			token, err := GenerateJWT(tt.userID)
			if err != nil {
				t.Fatalf("GenerateJWT(%d) error = %v", tt.userID, err)
			}

			if token == "" {
				t.Error("GenerateJWT returned empty token")
			}

			// Validate the token
			gotUserID, err := ValidateJWT(token)
			if (err != nil) != tt.wantError {
				t.Errorf("ValidateJWT() error = %v, wantError %v", err, tt.wantError)
			}
			if gotUserID != tt.userID {
				t.Errorf("ValidateJWT() = %d, want %d", gotUserID, tt.userID)
			}
		})
	}
}

func TestGenerateJWT_NoSecret(t *testing.T) {
	originalSecret := os.Getenv("JWT_SECRET")
	os.Unsetenv("JWT_SECRET")
	t.Cleanup(func() {
		if originalSecret != "" {
			os.Setenv("JWT_SECRET", originalSecret)
		}
	})

	_, err := GenerateJWT(123)
	if err == nil {
		t.Error("GenerateJWT() expected error when JWT_SECRET not set")
	}
}

func TestValidateJWT_InvalidToken(t *testing.T) {
	t.Parallel()

	originalSecret := os.Getenv("JWT_SECRET")
	os.Setenv("JWT_SECRET", "test-secret-key-for-testing")
	t.Cleanup(func() {
		if originalSecret != "" {
			os.Setenv("JWT_SECRET", originalSecret)
		} else {
			os.Unsetenv("JWT_SECRET")
		}
	})

	tests := []struct {
		name  string
		token string
	}{
		{
			name:  "empty token",
			token: "",
		},
		{
			name:  "malformed token",
			token: "not.a.valid.token",
		},
		{
			name:  "random string",
			token: "randomgarbage",
		},
		{
			name:  "token with wrong signature",
			token: "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VyX2lkIjoxMjN9.invalidsignature",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := ValidateJWT(tt.token)
			if err == nil {
				t.Errorf("ValidateJWT(%q) expected error", tt.token)
			}
		})
	}
}

func TestHashPassword(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		password string
	}{
		{
			name:     "simple password",
			password: "password123",
		},
		{
			name:     "complex password",
			password: "P@ssw0rd!#$%^&*()",
		},
		{
			name:     "empty password",
			password: "",
		},
		{
			name:     "long password",
			password: "ThisIsAVeryLongPasswordThatShouldStillWorkCorrectly123456789",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			hash, err := HashPassword(tt.password)
			if err != nil {
				t.Fatalf("HashPassword(%q) error = %v", tt.password, err)
			}

			if hash == "" {
				t.Error("HashPassword returned empty hash")
			}

			if hash == tt.password {
				t.Error("HashPassword returned unhashed password")
			}

			// Verify the hash
			if !CheckPasswordHash(tt.password, hash) {
				t.Error("CheckPasswordHash failed for correct password")
			}

			// Verify wrong password fails
			if CheckPasswordHash("wrongpassword", hash) {
				t.Error("CheckPasswordHash succeeded for wrong password")
			}
		})
	}
}

func TestContextHelpers(t *testing.T) {
	t.Parallel()

	t.Run("UserID", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()

		// No user ID set
		if got := GetUserID(ctx); got != 0 {
			t.Errorf("GetUserID() = %d, want 0 for empty context", got)
		}

		// Set user ID
		ctx = WithUserID(ctx, 42)
		if got := GetUserID(ctx); got != 42 {
			t.Errorf("GetUserID() = %d, want 42", got)
		}
	})

	t.Run("Logger", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()

		// Default logger when not set
		logger := GetLogger(ctx)
		if logger == nil {
			t.Error("GetLogger() returned nil")
		}

		// Set custom logger
		customLogger := slog.Default().With("test", "value")
		ctx = WithLogger(ctx, customLogger)
		got := GetLogger(ctx)
		if got != customLogger {
			t.Error("GetLogger() did not return custom logger")
		}
	})

	t.Run("CorrelationID", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()

		// Default correlation ID
		if got := GetCorrelationID(ctx); got != "unknown" {
			t.Errorf("GetCorrelationID() = %q, want 'unknown' for empty context", got)
		}

		// Set correlation ID
		ctx = WithCorrelationID(ctx, "test-correlation-123")
		if got := GetCorrelationID(ctx); got != "test-correlation-123" {
			t.Errorf("GetCorrelationID() = %q, want 'test-correlation-123'", got)
		}
	})
}

func TestAuthMiddleware(t *testing.T) {
	// Set up JWT secret for testing
	originalSecret := os.Getenv("JWT_SECRET")
	os.Setenv("JWT_SECRET", "test-secret-key-for-testing")
	t.Cleanup(func() {
		if originalSecret != "" {
			os.Setenv("JWT_SECRET", originalSecret)
		} else {
			os.Unsetenv("JWT_SECRET")
		}
	})

	// Create a test handler that checks for user ID
	testHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID := GetUserID(r.Context())
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("user_id:" + string(rune(userID+'0'))))
	})

	// Generate a valid token
	validToken, err := GenerateJWT(5)
	if err != nil {
		t.Fatalf("Failed to generate test token: %v", err)
	}

	tests := []struct {
		name           string
		authHeader     string
		expectedStatus int
	}{
		{
			name:           "valid bearer token",
			authHeader:     "Bearer " + validToken,
			expectedStatus: http.StatusOK,
		},
		{
			name:           "missing auth header",
			authHeader:     "",
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "missing bearer prefix",
			authHeader:     validToken,
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "invalid token",
			authHeader:     "Bearer invalid-token",
			expectedStatus: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Add logger to context for the middleware
			ctx := WithLogger(context.Background(), slog.Default())
			req := httptest.NewRequest(http.MethodGet, "/test", nil).WithContext(ctx)

			if tt.authHeader != "" {
				req.Header.Set("Authorization", tt.authHeader)
			}

			rr := httptest.NewRecorder()
			Auth(testHandler).ServeHTTP(rr, req)

			if rr.Code != tt.expectedStatus {
				t.Errorf("Auth() status = %d, want %d", rr.Code, tt.expectedStatus)
			}
		})
	}
}

func TestRequestLoggerMiddleware(t *testing.T) {
	t.Parallel()

	testHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		correlationID := GetCorrelationID(r.Context())
		logger := GetLogger(r.Context())

		if logger == nil {
			t.Error("Logger not set in context")
		}

		w.Write([]byte(correlationID))
	})

	tests := []struct {
		name           string
		correlationID  string
		headerKey      string
		expectedInBody string
	}{
		{
			name:           "with correlation ID",
			correlationID:  "test-123",
			headerKey:      "X-Correlation-ID",
			expectedInBody: "test-123",
		},
		{
			name:           "with lowercase header",
			correlationID:  "test-456",
			headerKey:      "x-correlation-id",
			expectedInBody: "test-456",
		},
		{
			name:           "without correlation ID",
			correlationID:  "",
			headerKey:      "",
			expectedInBody: "unknown",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(http.MethodGet, "/test", nil)
			if tt.headerKey != "" {
				req.Header.Set(tt.headerKey, tt.correlationID)
			}

			rr := httptest.NewRecorder()
			middleware := RequestLogger(slog.Default())
			middleware(testHandler).ServeHTTP(rr, req)

			if rr.Body.String() != tt.expectedInBody {
				t.Errorf("RequestLogger() correlation ID = %q, want %q", rr.Body.String(), tt.expectedInBody)
			}
		})
	}
}

// Benchmark tests
func BenchmarkHashPassword(b *testing.B) {
	for i := 0; i < b.N; i++ {
		HashPassword("password123")
	}
}

func BenchmarkCheckPasswordHash(b *testing.B) {
	hash, _ := HashPassword("password123")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		CheckPasswordHash("password123", hash)
	}
}

func BenchmarkGenerateJWT(b *testing.B) {
	os.Setenv("JWT_SECRET", "benchmark-secret")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		GenerateJWT(123)
	}
}

func BenchmarkValidateJWT(b *testing.B) {
	os.Setenv("JWT_SECRET", "benchmark-secret")
	token, _ := GenerateJWT(123)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ValidateJWT(token)
	}
}
