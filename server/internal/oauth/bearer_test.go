package oauth

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mr_mattr/nutrits/server/internal/middleware"
)

type resolveOnlyGrants struct {
	userID int
	err    error
}

func (r resolveOnlyGrants) Create(context.Context, GrantInput) error { return nil }
func (r resolveOnlyGrants) ResolveAccess(context.Context, string) (int, error) {
	return r.userID, r.err
}
func (r resolveOnlyGrants) TakeRefresh(context.Context, string) (Grant, error) {
	return Grant{}, ErrGrantNotFound
}

func bearerServer(g grantRepository) *Server {
	return &Server{grantRepo: g, cfg: Config{Issuer: "https://x/prod"},
		logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

func TestBearerAuthValid(t *testing.T) {
	s := bearerServer(resolveOnlyGrants{userID: 42})
	var gotUser int
	next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		gotUser = middleware.GetUserID(r.Context())
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.Header.Set("Authorization", "Bearer nutrits_at_good")
	s.BearerAuth(next).ServeHTTP(rec, req)
	if gotUser != 42 {
		t.Fatalf("user id in context = %d", gotUser)
	}
}

func TestBearerAuthMissingChallenges(t *testing.T) {
	s := bearerServer(resolveOnlyGrants{err: ErrGrantNotFound})
	rec := httptest.NewRecorder()
	s.BearerAuth(http.NotFoundHandler()).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/mcp", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("WWW-Authenticate"); !strings.Contains(got, "oauth-protected-resource") {
		t.Fatalf("challenge header = %q", got)
	}
}
