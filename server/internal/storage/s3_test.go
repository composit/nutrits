package storage_test

import (
	"io"
	"log/slog"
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

func TestNew_PresignUsesPublicEndpoint(t *testing.T) {
	t.Setenv("MEAL_IMAGES_BUCKET", "nutrits-dev-meal-images")
	t.Setenv("AWS_REGION", "us-east-1")
	t.Setenv("AWS_ACCESS_KEY_ID", "minio")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "minio123")
	t.Setenv("S3_ENDPOINT_URL", "http://minio:9000")
	t.Setenv("S3_PUBLIC_ENDPOINT_URL", "http://localhost:9000")

	s, err := storage.New(t.Context(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	url, _, err := s.PresignPut(t.Context(), "meal-images/42/abc.jpg", "image/jpeg", 1024, 5*time.Minute)
	if err != nil {
		t.Fatalf("PresignPut: %v", err)
	}
	if !strings.Contains(url, "localhost:9000") {
		t.Errorf("presigned URL should use public endpoint host, got: %s", url)
	}
	if strings.Contains(url, "minio:9000") {
		t.Errorf("presigned URL must not use internal endpoint host, got: %s", url)
	}
}
