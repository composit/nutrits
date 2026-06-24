package mcp

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mr_mattr/nutrits/server/internal/middleware"
)

type fakeResolver struct {
	userID int
	err    error
	gotTok string
}

func (f *fakeResolver) ResolveToken(ctx context.Context, plaintext string) (int, error) {
	f.gotTok = plaintext
	return f.userID, f.err
}

func TestTokenAuth_MissingHeader(t *testing.T) {
	h := TokenAuth(&fakeResolver{}, slog.Default())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("next handler must not be called")
	}))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("POST", "/mcp", nil))
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("want 401, got %d", rr.Code)
	}
}

func TestTokenAuth_InvalidToken(t *testing.T) {
	h := TokenAuth(&fakeResolver{err: errors.New("nope")}, slog.Default())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("next handler must not be called")
	}))
	req := httptest.NewRequest("POST", "/mcp", nil)
	req.Header.Set("Authorization", "Bearer bad")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("want 401, got %d", rr.Code)
	}
}

func TestTokenAuth_EmptyToken(t *testing.T) {
	h := TokenAuth(&fakeResolver{}, slog.Default())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("next handler must not be called")
	}))
	req := httptest.NewRequest("POST", "/mcp", nil)
	req.Header.Set("Authorization", "Bearer ")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("want 401, got %d", rr.Code)
	}
}

func TestTokenAuth_InjectsUserID(t *testing.T) {
	resolver := &fakeResolver{userID: 99}
	var gotID int
	h := TokenAuth(resolver, slog.Default())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotID = middleware.GetUserID(r.Context())
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest("POST", "/mcp", nil)
	req.Header.Set("Authorization", "Bearer nutrits_pat_abc")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rr.Code)
	}
	if gotID != 99 {
		t.Fatalf("want user 99 injected, got %d", gotID)
	}
	if resolver.gotTok != "nutrits_pat_abc" {
		t.Fatalf("want token forwarded, got %q", resolver.gotTok)
	}
}
