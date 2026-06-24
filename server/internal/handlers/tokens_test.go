package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mr_mattr/nutrits/server/internal/db"
	"github.com/mr_mattr/nutrits/server/internal/middleware"
)

type fakeTokenManager struct {
	created   string
	createErr error
	list      []db.TokenInfo
	revoked   bool
	gotUserID int
	gotID     int
}

func (f *fakeTokenManager) CreateToken(ctx context.Context, userID int, name string) (string, error) {
	f.gotUserID = userID
	return f.created, f.createErr
}
func (f *fakeTokenManager) ListTokens(ctx context.Context, userID int) ([]db.TokenInfo, error) {
	f.gotUserID = userID
	return f.list, nil
}
func (f *fakeTokenManager) RevokeToken(ctx context.Context, userID, id int) (bool, error) {
	f.gotUserID = userID
	f.gotID = id
	return f.revoked, nil
}

func TestTokensHandler_Create(t *testing.T) {
	fake := &fakeTokenManager{created: "nutrits_pat_xyz"}
	h := NewTokensHandler(fake)
	req := httptest.NewRequest("POST", "/user/api-tokens", strings.NewReader(`{"name":"laptop"}`))
	req = req.WithContext(middleware.WithUserID(req.Context(), 5))
	rr := httptest.NewRecorder()
	h.Create(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("want 201, got %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "nutrits_pat_xyz") {
		t.Fatalf("token not in response body: %s", rr.Body.String())
	}
	if fake.gotUserID != 5 {
		t.Fatalf("want userID 5, got %d", fake.gotUserID)
	}
}

func TestTokensHandler_DeleteNotFound(t *testing.T) {
	fake := &fakeTokenManager{revoked: false}
	h := NewTokensHandler(fake)
	req := httptest.NewRequest("DELETE", "/user/api-tokens/3", nil)
	req.SetPathValue("id", "3")
	req = req.WithContext(middleware.WithUserID(req.Context(), 5))
	rr := httptest.NewRecorder()
	h.Delete(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("want 404, got %d", rr.Code)
	}
	if fake.gotID != 3 {
		t.Fatalf("want id 3 forwarded, got %d", fake.gotID)
	}
}

func TestTokensHandler_DeleteBadID(t *testing.T) {
	h := NewTokensHandler(&fakeTokenManager{})
	req := httptest.NewRequest("DELETE", "/user/api-tokens/abc", nil)
	req.SetPathValue("id", "abc")
	req = req.WithContext(middleware.WithUserID(req.Context(), 5))
	rr := httptest.NewRecorder()
	h.Delete(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", rr.Code)
	}
}
