package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/db"
	"github.com/mr_mattr/nutrits/server/internal/middleware"
)

type fakeCreds struct {
	deleted   bool
	deleteErr error
	renamed   bool
	renameErr error
	list      []db.WebAuthnCredential
	listErr   error
	gotUserID int
	gotID     int
	gotName   string
}

func (f *fakeCreds) EnsureUserHandle(ctx context.Context, userID int) ([]byte, error) {
	return []byte("handle"), nil
}
func (f *fakeCreds) UserByHandle(ctx context.Context, h []byte) (int, string, error) {
	return 5, "a@b.c", nil
}
func (f *fakeCreds) CreateCredential(ctx context.Context, c db.WebAuthnCredential) (int, error) {
	return 1, nil
}
func (f *fakeCreds) ListByUser(ctx context.Context, userID int) ([]db.WebAuthnCredential, error) {
	f.gotUserID = userID
	return f.list, f.listErr
}
func (f *fakeCreds) ListByHandle(ctx context.Context, h []byte) ([]db.WebAuthnCredential, error) {
	return f.list, nil
}
func (f *fakeCreds) UpdateSignCount(ctx context.Context, id []byte, n uint32) error { return nil }
func (f *fakeCreds) Delete(ctx context.Context, userID, id int) (bool, error) {
	f.gotUserID, f.gotID = userID, id
	return f.deleted, f.deleteErr
}
func (f *fakeCreds) Rename(ctx context.Context, userID, id int, name string) (bool, error) {
	f.gotUserID, f.gotID, f.gotName = userID, id, name
	return f.renamed, f.renameErr
}

// TestWebAuthnList_Empty verifies that listing passkeys with no credentials returns 200 with an empty JSON array.
func TestWebAuthnList_Empty(t *testing.T) {
	fake := &fakeCreds{list: nil}
	h := &WebAuthnHandler{creds: fake}

	req := httptest.NewRequest(http.MethodGet, "/user/passkeys", nil)
	req = req.WithContext(middleware.WithUserID(req.Context(), 7))
	rr := httptest.NewRecorder()
	h.List(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rr.Code)
	}
	body := strings.TrimSpace(rr.Body.String())
	if body != "[]" {
		t.Fatalf("want empty JSON array, got %q", body)
	}
	if fake.gotUserID != 7 {
		t.Fatalf("want userID 7, got %d", fake.gotUserID)
	}
}

// TestWebAuthnDelete_NotFound verifies that deleting a non-existent passkey returns 404.
func TestWebAuthnDelete_NotFound(t *testing.T) {
	fake := &fakeCreds{deleted: false}
	h := &WebAuthnHandler{creds: fake}

	req := httptest.NewRequest(http.MethodDelete, "/user/passkeys/42", nil)
	req.SetPathValue("id", "42")
	req = req.WithContext(middleware.WithUserID(req.Context(), 5))
	rr := httptest.NewRecorder()
	h.Delete(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("want 404, got %d", rr.Code)
	}
	if fake.gotID != 42 {
		t.Fatalf("want id 42 forwarded, got %d", fake.gotID)
	}
	if fake.gotUserID != 5 {
		t.Fatalf("want userID 5, got %d", fake.gotUserID)
	}
}

// TestWebAuthnDelete_InvalidID verifies that a non-numeric passkey id returns 400.
func TestWebAuthnDelete_InvalidID(t *testing.T) {
	h := &WebAuthnHandler{creds: &fakeCreds{}}

	req := httptest.NewRequest(http.MethodDelete, "/user/passkeys/abc", nil)
	req.SetPathValue("id", "abc")
	req = req.WithContext(middleware.WithUserID(req.Context(), 5))
	rr := httptest.NewRecorder()
	h.Delete(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", rr.Code)
	}
}

// TestWebAuthnList_StoreError verifies that a DB error on listing returns 500.
func TestWebAuthnList_StoreError(t *testing.T) {
	fake := &fakeCreds{listErr: errors.New("db down")}
	h := &WebAuthnHandler{creds: fake}

	req := httptest.NewRequest(http.MethodGet, "/user/passkeys", nil)
	req = req.WithContext(middleware.WithUserID(req.Context(), 5))
	rr := httptest.NewRecorder()
	h.List(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("want 500, got %d", rr.Code)
	}
	if strings.Contains(rr.Body.String(), "db down") {
		t.Fatalf("internal error detail leaked to caller: %s", rr.Body.String())
	}
}

// TestWebAuthnList_Populated verifies that populated credentials are returned with id/name/created_at fields.
func TestWebAuthnList_Populated(t *testing.T) {
	now := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	fake := &fakeCreds{
		list: []db.WebAuthnCredential{
			{ID: 10, Name: "my-yubikey", CreatedAt: now},
			{ID: 11, Name: "phone", CreatedAt: now},
		},
	}
	h := &WebAuthnHandler{creds: fake}

	req := httptest.NewRequest(http.MethodGet, "/user/passkeys", nil)
	req = req.WithContext(middleware.WithUserID(req.Context(), 5))
	rr := httptest.NewRecorder()
	h.List(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rr.Code)
	}
	body := rr.Body.String()
	if !strings.Contains(body, `"id":10`) {
		t.Fatalf("missing id 10 in response: %s", body)
	}
	if !strings.Contains(body, `"name":"my-yubikey"`) {
		t.Fatalf("missing name my-yubikey in response: %s", body)
	}
	if !strings.Contains(body, `"created_at"`) {
		t.Fatalf("missing created_at in response: %s", body)
	}
	if !strings.Contains(body, `"id":11`) {
		t.Fatalf("missing id 11 in response: %s", body)
	}
}

// TestWebAuthnRename_Success verifies that renaming an existing passkey returns 200
// and forwards the user id, passkey id, and new name to the store.
func TestWebAuthnRename_Success(t *testing.T) {
	fake := &fakeCreds{renamed: true}
	h := &WebAuthnHandler{creds: fake}

	req := httptest.NewRequest(http.MethodPatch, "/webauthn/credentials/42", strings.NewReader(`{"name":"Work laptop"}`))
	req.SetPathValue("id", "42")
	req = req.WithContext(middleware.WithUserID(req.Context(), 5))
	rr := httptest.NewRecorder()
	h.Rename(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "Passkey renamed") {
		t.Fatalf("want renamed message, got %s", rr.Body.String())
	}
	if fake.gotUserID != 5 || fake.gotID != 42 || fake.gotName != "Work laptop" {
		t.Fatalf("args not forwarded: userID=%d id=%d name=%q", fake.gotUserID, fake.gotID, fake.gotName)
	}
}

// TestWebAuthnRename_NotFound verifies that renaming a non-existent passkey returns 404.
func TestWebAuthnRename_NotFound(t *testing.T) {
	fake := &fakeCreds{renamed: false}
	h := &WebAuthnHandler{creds: fake}

	req := httptest.NewRequest(http.MethodPatch, "/webauthn/credentials/42", strings.NewReader(`{"name":"x"}`))
	req.SetPathValue("id", "42")
	req = req.WithContext(middleware.WithUserID(req.Context(), 5))
	rr := httptest.NewRecorder()
	h.Rename(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("want 404, got %d", rr.Code)
	}
	if fake.gotID != 42 {
		t.Fatalf("want id 42 forwarded, got %d", fake.gotID)
	}
}

// TestWebAuthnRename_InvalidID verifies that a non-numeric passkey id returns 400.
func TestWebAuthnRename_InvalidID(t *testing.T) {
	h := &WebAuthnHandler{creds: &fakeCreds{}}

	req := httptest.NewRequest(http.MethodPatch, "/webauthn/credentials/abc", strings.NewReader(`{"name":"x"}`))
	req.SetPathValue("id", "abc")
	req = req.WithContext(middleware.WithUserID(req.Context(), 5))
	rr := httptest.NewRecorder()
	h.Rename(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", rr.Code)
	}
}

// TestWebAuthnRename_NameTooLong verifies that a passkey name over the limit
// returns 400 before any store call.
func TestWebAuthnRename_NameTooLong(t *testing.T) {
	h := &WebAuthnHandler{creds: &fakeCreds{}}

	longName := strings.Repeat("x", maxPasskeyNameLength+1)
	req := httptest.NewRequest(http.MethodPatch, "/webauthn/credentials/42", strings.NewReader(`{"name":"`+longName+`"}`))
	req.SetPathValue("id", "42")
	req = req.WithContext(middleware.WithUserID(req.Context(), 5))
	rr := httptest.NewRecorder()
	h.Rename(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "Passkey name too long") {
		t.Fatalf("want name-too-long error, got %s", rr.Body.String())
	}
}

// TestWebAuthnRegisterFinish_InvalidBody verifies that a malformed JSON body returns
// 400 before any service or store call.
func TestWebAuthnRegisterFinish_InvalidBody(t *testing.T) {
	h := &WebAuthnHandler{creds: &fakeCreds{}}

	req := httptest.NewRequest(http.MethodPost, "/passkeys/register/finish", strings.NewReader("{not json"))
	req = req.WithContext(middleware.WithUserID(req.Context(), 5))
	rr := httptest.NewRecorder()
	h.RegisterFinish(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", rr.Code)
	}
}

// TestWebAuthnRegisterFinish_NameTooLong verifies that a passkey name over the limit
// returns 400 before any service or store call.
func TestWebAuthnRegisterFinish_NameTooLong(t *testing.T) {
	h := &WebAuthnHandler{creds: &fakeCreds{}}

	longName := strings.Repeat("x", maxPasskeyNameLength+1)
	body := `{"session_id":"s","name":"` + longName + `","credential":{}}`
	req := httptest.NewRequest(http.MethodPost, "/passkeys/register/finish", strings.NewReader(body))
	req = req.WithContext(middleware.WithUserID(req.Context(), 5))
	rr := httptest.NewRecorder()
	h.RegisterFinish(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "Passkey name too long") {
		t.Fatalf("want name-too-long error, got %s", rr.Body.String())
	}
}

// TestWebAuthnLoginFinish_InvalidBody verifies that a malformed JSON body returns
// 400 before any service or store call.
func TestWebAuthnLoginFinish_InvalidBody(t *testing.T) {
	h := &WebAuthnHandler{creds: &fakeCreds{}}

	req := httptest.NewRequest(http.MethodPost, "/passkeys/login/finish", strings.NewReader("{not json"))
	rr := httptest.NewRecorder()
	h.LoginFinish(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", rr.Code)
	}
}
