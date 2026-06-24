package mcp

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/mr_mattr/nutrits/server/internal/middleware"
)

// tokenResolver resolves a plaintext API token to a user ID.
type tokenResolver interface {
	ResolveToken(ctx context.Context, plaintext string) (int, error)
}

// TokenAuth returns middleware that authenticates a request via a Bearer API token and
// injects the resolved user ID into the request context. On a missing or invalid token it
// responds 401 and does not call the next handler.
func TokenAuth(tokens tokenResolver, logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			token := strings.TrimPrefix(authHeader, "Bearer ")
			if authHeader == "" || token == authHeader || token == "" {
				writeJSONError(w, http.StatusUnauthorized, "Bearer API token required")
				return
			}
			userID, err := tokens.ResolveToken(r.Context(), token)
			if err != nil {
				logger.Warn("MCP token auth failed", "error", err)
				writeJSONError(w, http.StatusUnauthorized, "Invalid API token")
				return
			}
			ctx := middleware.WithUserID(r.Context(), userID)
			ctx = middleware.WithLogger(ctx, middleware.GetLogger(ctx).With("user_id", userID))
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
