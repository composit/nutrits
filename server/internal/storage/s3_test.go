package storage_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/storage"
)

func TestPresignPut_BuildsScopedURL(t *testing.T) {
	fake := &storage.FakePresigner{}
	s := storage.NewWithPresigner("test-bucket", fake)

	url, headers, err := s.PresignPut(t.Context(), "meal-images/42/abc.jpg", "image/jpeg", 5_242_880, 5*time.Minute)
	if err != nil {
		t.Fatalf("PresignPut: %v", err)
	}
	if !strings.Contains(url, "meal-images/42/abc.jpg") {
		t.Errorf("url does not contain key: %s", url)
	}
	if headers["Content-Type"] != "image/jpeg" {
		t.Errorf("missing Content-Type header")
	}
	if fake.LastContentLength != 5_242_880 {
		t.Errorf("content length not passed through: %d", fake.LastContentLength)
	}
}
