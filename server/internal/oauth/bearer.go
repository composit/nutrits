package oauth

import (
	"net/http"
	"strings"

	"github.com/mr_mattr/nutrits/server/internal/middleware"
)

// BearerAuth authenticates an /mcp request via an OAuth access token and injects
// the resolved user id into the request context. On failure it returns 401 with a
// WWW-Authenticate challenge pointing at the protected-resource metadata (RFC 9728).
func (s *Server) BearerAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		token := strings.TrimPrefix(authHeader, "Bearer ")
		if authHeader == "" || token == authHeader || token == "" {
			s.challenge(w)
			return
		}
		userID, err := s.grantRepo.ResolveAccess(r.Context(), hashSecret(token))
		if err != nil {
			s.logger.Warn("MCP OAuth token auth failed", "error", err)
			s.challenge(w)
			return
		}
		ctx := middleware.WithUserID(r.Context(), userID)
		ctx = middleware.WithLogger(ctx, middleware.GetLogger(ctx).With("user_id", userID))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) challenge(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate",
		`Bearer resource_metadata="`+s.cfg.base()+`/.well-known/oauth-protected-resource"`)
	writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_token"})
}
