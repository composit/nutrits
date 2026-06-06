package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mr_mattr/nutrits/server/internal/handlers"
	"github.com/mr_mattr/nutrits/server/internal/middleware"
	"github.com/mr_mattr/nutrits/server/internal/storage"
)

func TestRequestUpload_HappyPath(t *testing.T) {
	fake := &storage.FakePresigner{}
	s3 := storage.NewWithPresigner("test-bucket", fake)
	h := handlers.NewUploadsHandler(s3)

	body, _ := json.Marshal(map[string]any{
		"content_type":   "image/jpeg",
		"content_length": 1024,
	})
	req := httptest.NewRequest(http.MethodPost, "/uploads/meal-image", bytes.NewReader(body))
	ctx := middleware.WithUserID(context.Background(), 42)
	req = req.WithContext(ctx)
	w := httptest.NewRecorder()

	h.RequestUpload(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		S3Key           string            `json:"s3_key"`
		UploadURL       string            `json:"upload_url"`
		RequiredHeaders map[string]string `json:"required_headers"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !strings.HasPrefix(resp.S3Key, "meal-images/42/") {
		t.Errorf("s3_key not scoped to user: %s", resp.S3Key)
	}
	if !strings.HasSuffix(resp.S3Key, ".jpg") {
		t.Errorf("s3_key should end with .jpg: %s", resp.S3Key)
	}
	if resp.RequiredHeaders["Content-Type"] != "image/jpeg" {
		t.Errorf("missing Content-Type in required_headers")
	}
}

func TestRequestUpload_RejectsBadContentType(t *testing.T) {
	h := handlers.NewUploadsHandler(storage.NewWithPresigner("test-bucket", &storage.FakePresigner{}))
	body, _ := json.Marshal(map[string]any{"content_type": "image/heic", "content_length": 1024})
	req := httptest.NewRequest(http.MethodPost, "/uploads/meal-image", bytes.NewReader(body)).
		WithContext(middleware.WithUserID(context.Background(), 1))
	w := httptest.NewRecorder()
	h.RequestUpload(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
}

func TestRequestUpload_RejectsOversize(t *testing.T) {
	h := handlers.NewUploadsHandler(storage.NewWithPresigner("test-bucket", &storage.FakePresigner{}))
	body, _ := json.Marshal(map[string]any{"content_type": "image/jpeg", "content_length": 10_000_000})
	req := httptest.NewRequest(http.MethodPost, "/uploads/meal-image", bytes.NewReader(body)).
		WithContext(middleware.WithUserID(context.Background(), 1))
	w := httptest.NewRecorder()
	h.RequestUpload(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
}
