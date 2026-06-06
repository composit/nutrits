package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/mr_mattr/nutrits/server/internal/middleware"
	"github.com/mr_mattr/nutrits/server/internal/storage"
)

const (
	maxImageBytes = 5 * 1024 * 1024 // 5 MiB
	presignPutTTL = 5 * time.Minute
)

// UploadsHandler issues presigned S3 URLs for meal image uploads.
type UploadsHandler struct {
	s3 *storage.S3
}

// NewUploadsHandler constructs an UploadsHandler.
func NewUploadsHandler(s3 *storage.S3) *UploadsHandler {
	return &UploadsHandler{s3: s3}
}

type uploadRequest struct {
	ContentType   string `json:"content_type"`
	ContentLength int64  `json:"content_length"`
}

type uploadResponse struct {
	S3Key           string            `json:"s3_key"`
	UploadURL       string            `json:"upload_url"`
	RequiredHeaders map[string]string `json:"required_headers"`
}

// RequestUpload handles POST /uploads/meal-image.
func (h *UploadsHandler) RequestUpload(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)

	var req uploadRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		logger.Warn("invalid upload request body", "error", err)
		Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	ext, ok := allowedContentType(req.ContentType)
	if !ok {
		logger.Warn("upload rejected: bad content type", "content_type", req.ContentType)
		Error(w, http.StatusBadRequest, "Unsupported image type — use JPEG, PNG, or WebP")
		return
	}
	if req.ContentLength <= 0 || req.ContentLength > maxImageBytes {
		logger.Warn("upload rejected: bad content length", "content_length", req.ContentLength)
		Error(w, http.StatusBadRequest, fmt.Sprintf("Image must be 1 byte to %d bytes", maxImageBytes))
		return
	}

	userID := middleware.GetUserID(ctx)
	key := fmt.Sprintf("meal-images/%d/%s.%s", userID, uuid.New().String(), ext)

	url, headers, err := h.s3.PresignPut(ctx, key, req.ContentType, req.ContentLength, presignPutTTL)
	if err != nil {
		logger.Error("presign failed", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to create upload URL")
		return
	}

	JSON(w, http.StatusOK, uploadResponse{
		S3Key:           key,
		UploadURL:       url,
		RequiredHeaders: headers,
	})
}

// allowedContentType maps a MIME type to a file extension for allowed image types.
// Returns the extension and true if the content type is permitted, otherwise empty string and false.
func allowedContentType(ct string) (ext string, ok bool) {
	switch ct {
	case "image/jpeg", "image/jpg":
		return "jpg", true
	case "image/png":
		return "png", true
	case "image/webp":
		return "webp", true
	default:
		return "", false
	}
}
