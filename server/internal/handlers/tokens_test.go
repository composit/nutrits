package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mr_mattr/nutrits/server/internal/db"
	"github.com/mr_mattr/nutrits/server/internal/middleware"
)

type fakeTokenManager struct {
	created   string
	createdID int
	createErr error
	list      []db.TokenInfo
	listErr   error
	revoked   bool
	revokeErr error
	gotUserID int
	gotID     int
}

func (f *fakeTokenManager) CreateToken(ctx context.Context, userID int, name string) (string, int, error) {
	f.gotUserID = userID
	return f.created, f.createdID, f.createErr
}
func (f *fakeTokenManager) ListTokens(ctx context.Context, userID int) ([]db.TokenInfo, error) {
	f.gotUserID = userID
	return f.list, f.listErr
}
func (f *fakeTokenManager) RevokeToken(ctx context.Context, userID, id int) (bool, error) {
	f.gotUserID = userID
	f.gotID = id
	return f.revoked, f.revokeErr
}

func TestTokensHandler_Create(t *testing.T) {
	fake := &fakeTokenManager{created: "nutrits_pat_xyz", createdID: 99}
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
	if !strings.Contains(rr.Body.String(), `"id":99`) {
		t.Fatalf("token id not in response body: %s", rr.Body.String())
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

func TestTokensHandler_List(t *testing.T) {
	fake := &fakeTokenManager{list: []db.TokenInfo{{ID: 1, Name: "laptop"}}}
	h := NewTokensHandler(fake)
	req := httptest.NewRequest("GET", "/user/api-tokens", nil)
	req = req.WithContext(middleware.WithUserID(req.Context(), 5))
	rr := httptest.NewRecorder()
	h.List(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "laptop") {
		t.Fatalf("token metadata not in body: %s", rr.Body.String())
	}
	if fake.gotUserID != 5 {
		t.Fatalf("want userID 5, got %d", fake.gotUserID)
	}
}

func TestTokensHandler_ListError(t *testing.T) {
	fake := &fakeTokenManager{listErr: errors.New("db down")}
	h := NewTokensHandler(fake)
	req := httptest.NewRequest("GET", "/user/api-tokens", nil)
	req = req.WithContext(middleware.WithUserID(req.Context(), 5))
	rr := httptest.NewRecorder()
	h.List(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("want 500, got %d", rr.Code)
	}
	if strings.Contains(rr.Body.String(), "db down") {
		t.Fatalf("internal error leaked to caller: %s", rr.Body.String())
	}
}

func TestTokensHandler_DeleteSuccess(t *testing.T) {
	fake := &fakeTokenManager{revoked: true}
	h := NewTokensHandler(fake)
	req := httptest.NewRequest("DELETE", "/user/api-tokens/7", nil)
	req.SetPathValue("id", "7")
	req = req.WithContext(middleware.WithUserID(req.Context(), 5))
	rr := httptest.NewRecorder()
	h.Delete(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "revoked") {
		t.Fatalf("want revoked message, got %s", rr.Body.String())
	}
	if fake.gotID != 7 || fake.gotUserID != 5 {
		t.Fatalf("want id 7/user 5 forwarded, got id %d user %d", fake.gotID, fake.gotUserID)
	}
}

func TestTokensHandler_DeleteError(t *testing.T) {
	fake := &fakeTokenManager{revokeErr: errors.New("db down")}
	h := NewTokensHandler(fake)
	req := httptest.NewRequest("DELETE", "/user/api-tokens/7", nil)
	req.SetPathValue("id", "7")
	req = req.WithContext(middleware.WithUserID(req.Context(), 5))
	rr := httptest.NewRecorder()
	h.Delete(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("want 500, got %d", rr.Code)
	}
}
