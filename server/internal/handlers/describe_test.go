package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mr_mattr/nutrits/server/internal/ai"
	"github.com/mr_mattr/nutrits/server/internal/handlers"
	"github.com/mr_mattr/nutrits/server/internal/middleware"
)

type stubObjectStore struct {
	bytes       []byte
	contentType string
	err         error
}

func (s *stubObjectStore) GetObject(_ context.Context, _ string) ([]byte, string, error) {
	return s.bytes, s.contentType, s.err
}

func TestDescribeMealImage_HappyPath(t *testing.T) {
	vision := ai.NewVisionAgent(nil)
	vision.MockTransport = func(string) (string, error) { return "Chicken, broccoli, rice", nil }
	objs := &stubObjectStore{bytes: []byte("fake-jpeg"), contentType: "image/jpeg"}
	h := handlers.NewDescribeHandler(objs, vision)

	body, _ := json.Marshal(map[string]string{"s3_key": "meal-images/7/xyz.jpg", "user_text": "with extra rice"})
	req := httptest.NewRequest(http.MethodPost, "/describe-meal-image", bytes.NewReader(body)).
		WithContext(middleware.WithUserID(context.Background(), 7))
	w := httptest.NewRecorder()
	h.Describe(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Description string `json:"description"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp.Description != "Chicken, broccoli, rice" {
		t.Errorf("got %q", resp.Description)
	}
}

func TestDescribeMealImage_RejectsOtherUsersKey(t *testing.T) {
	h := handlers.NewDescribeHandler(&stubObjectStore{}, ai.NewVisionAgent(nil))
	body, _ := json.Marshal(map[string]string{"s3_key": "meal-images/99/xyz.jpg"})
	req := httptest.NewRequest(http.MethodPost, "/describe-meal-image", bytes.NewReader(body)).
		WithContext(middleware.WithUserID(context.Background(), 7))
	w := httptest.NewRecorder()
	h.Describe(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
}
