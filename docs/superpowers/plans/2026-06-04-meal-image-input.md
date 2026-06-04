# Meal Image Input Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add optional photo input to the meal-submission flow so users can submit a meal as an image (with or without text), see a vision-generated description they can edit, and get the existing nutrition analysis.

**Architecture:** Two-stage flow. (1) Browser uploads image direct to S3 via presigned PUT. (2) Server calls Bedrock Converse with the image to produce a structured meal description. (3) User reviews/edits the description and submits to the existing async inline-agent + USDA MCP pipeline, with the `image_s3_key` persisted on the meal row.

**Tech Stack:** Go 1.26 (server), Vue 3 + Vite (ui), Postgres (Aurora), AWS S3 (new bucket), AWS Bedrock (existing inline agent + new Converse call for vision).

**Spec:** `docs/superpowers/specs/2026-06-04-meal-image-input-design.md`

**Out-of-scope reminder:** Multiple images per meal, HEIC conversion, in-browser cropping, image-based history search. Re-analyze keeps using the stored description.

**Convention notes:**
- All new Go functions take `ctx context.Context` as first param and use `middleware.GetLogger(ctx)` for logging.
- Every returned error is checked.
- New SQL queries use named arguments (named-prefix `:name`) per parent CLAUDE.md preference. The existing meals.go uses positional args — keep edits to existing queries positional to match the surrounding code; only NEW queries (e.g., in the new image-url path) should use named args.
- Commit after each task once tests pass.

---

## File map

**Server (new):**
- `server/migrations/0004_add_meal_image.sql`
- `server/internal/storage/s3.go` — S3 client + presigner helpers
- `server/internal/storage/s3_test.go`
- `server/internal/ai/vision.go` — Bedrock Converse client for vision pass
- `server/internal/ai/vision_test.go`
- `server/internal/handlers/uploads.go` — `POST /uploads/meal-image`
- `server/internal/handlers/uploads_test.go`
- `server/internal/handlers/describe.go` — `POST /describe-meal-image`
- `server/internal/handlers/describe_test.go`
- `server/internal/handlers/meal_image.go` — `GET /meals/{id}/image-url`
- `server/internal/handlers/meal_image_test.go`

**Server (modified):**
- `server/models/models.go` — add `MealRequest.ImageS3Key`, new request/response types, add `ImageS3Key` to `MealAnalysis`
- `server/internal/db/meals.go` — round-trip `image_s3_key` in `InsertPending`, `GetByID`, `GetUserMeals`
- `server/internal/handlers/meals.go` — `AnalyzeMeal` accepts + persists `image_s3_key`
- `server/internal/handlers/router.go` — register four new routes (one for uploads, one for describe, one for image-url, the analyze-meal route is unchanged)
- `server/handler.go` — `validateConfig` requires `MEAL_IMAGES_BUCKET` (always) and `BEDROCK_VISION_MODEL_ID` (prod only); wire new clients + handlers
- `server/handler.go` — instantiate `storage.S3` and `ai.VisionAgent`, pass to new handlers

**Frontend (new):**
- `ui/src/composables/useMealImage.js`

**Frontend (modified):**
- `ui/src/services/api.js` — four new functions (`requestMealImageUpload`, `uploadMealImage`, `describeMealImage`, `getMealImageUrl`); `submitMealForAnalysis` accepts `image_s3_key`
- `ui/src/components/MealForm.vue` — add file picker, thumbnail preview, progress states, splice description into textarea
- `ui/src/components/MealHistory.vue` — render thumbnails for meals with `image_s3_key`

**Docs (new):**
- `docs/superpowers/plans/2026-06-04-meal-image-input.md` (this file)
- `docs/superpowers/notes/2026-06-04-infra-changes-meal-image.md` — checklist for the sibling infra repo (terraform module changes, bucket creation, env vars, local docker-compose minio service)

---

## Task 1: DB migration + store round-trips `image_s3_key`

**Files:**
- Create: `server/migrations/0004_add_meal_image.sql`
- Modify: `server/internal/db/meals.go` (InsertPending, GetByID, GetUserMeals)
- Test: `server/internal/db/meals_test.go` (integration test, `-tags integrationTest`)

- [ ] **Step 1: Write the failing integration test**

Create or extend `server/internal/db/meals_test.go`:

```go
//go:build integrationTest

package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/db"
	// existing test helpers
)

func TestMealsStore_ImageS3KeyRoundTrip(t *testing.T) {
	ctx := context.Background()
	store := newTestMealsStore(t) // existing helper that opens a test DB

	userID := createTestUser(t, store)
	mealID, err := store.InsertPendingWithImage(ctx, userID, "corr-1", "test meal", "meal-images/1/abc.jpg", time.Now())
	if err != nil {
		t.Fatalf("InsertPendingWithImage: %v", err)
	}

	meal, err := store.GetByID(mealID, userID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if meal == nil {
		t.Fatal("meal not found")
	}
	if meal.ImageS3Key.String != "meal-images/1/abc.jpg" {
		t.Errorf("image_s3_key = %q, want %q", meal.ImageS3Key.String, "meal-images/1/abc.jpg")
	}
}
```

If no `meals_test.go` exists yet, add the file and the helpers it references inline (look at existing `users_test.go` for the pattern, or create a thin local helper that opens `os.Getenv("TEST_DATABASE_URL")`).

- [ ] **Step 2: Run the test, expect compile failure**

Run:
```bash
cd server && go test -tags integrationTest ./internal/db/...
```
Expected: `InsertPendingWithImage undefined` or similar compile failure.

- [ ] **Step 3: Write the migration**

Create `server/migrations/0004_add_meal_image.sql`:
```sql
-- Migration: 0004_add_meal_image
-- Description: Add image_s3_key column to meals for storing reference to user-uploaded photos

ALTER TABLE meals ADD COLUMN image_s3_key TEXT;
```

No constraint, no index — looked up only via meal id, which is already indexed (primary key).

- [ ] **Step 4: Add `ImageS3Key` to the model**

In `server/models/models.go`, in the `MealAnalysis` struct, add (next to `ErrorMessage`):
```go
ImageS3Key sql.NullString `json:"-"` // Use custom marshaling
```

Update `MarshalJSON` to include it:
```go
func (m MealAnalysis) MarshalJSON() ([]byte, error) {
	type Alias MealAnalysis
	return json.Marshal(struct {
		Alias
		Analysis     string `json:"analysis"`
		ErrorMessage string `json:"error_message,omitempty"`
		ImageS3Key   string `json:"image_s3_key,omitempty"`
	}{
		Alias:        Alias(m),
		Analysis:     m.Analysis.String,
		ErrorMessage: m.ErrorMessage.String,
		ImageS3Key:   m.ImageS3Key.String,
	})
}
```

Also add to `MealRequest`:
```go
type MealRequest struct {
	Description string    `json:"description"`
	EatenAt     time.Time `json:"eaten_at"`
	ImageS3Key  string    `json:"image_s3_key,omitempty"`
}
```

- [ ] **Step 5: Extend the store**

In `server/internal/db/meals.go`:

Add a new method (keeping the legacy `InsertPending` for compatibility):
```go
// InsertPendingWithImage is InsertPending plus an optional S3 key for an associated image.
// Pass an empty string to skip the image.
func (s *MealsStore) InsertPendingWithImage(ctx context.Context, userID int, correlationID, description, imageS3Key string, eatenAt time.Time) (int, error) {
	var imageVal any
	if imageS3Key != "" {
		imageVal = imageS3Key
	}
	var mealID int
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO meals (user_id, correlation_id, description, status, eaten_at, image_s3_key)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id`,
		userID, correlationID, description, MealStatusPending, eatenAt, imageVal,
	).Scan(&mealID)
	if err != nil {
		return 0, fmt.Errorf("failed to insert pending meal with image: %w", err)
	}
	return mealID, nil
}
```

Note: the existing `InsertPending` is fine to keep for callers that don't pass an image. Don't change its signature — the handler will call the new method instead.

Update `GetByID` and `GetUserMeals` to select `image_s3_key`:

In `GetByID`, change the SELECT to add `, COALESCE(image_s3_key, '') AS image_s3_key_str` would lose the NULL signal. Instead, scan into a `sql.NullString`:
- Add `, image_s3_key` to the SELECT (no COALESCE)
- Add `&m.ImageS3Key` to the Scan call (it's `sql.NullString`)

In `GetUserMeals`, do the same: add `, image_s3_key` to the SELECT, add `&m.ImageS3Key` to the Scan.

Be careful with column ordering — keep `image_s3_key` as the LAST scanned column in both functions so the existing column positions don't shift.

- [ ] **Step 6: Run the migration locally**

If you have the local docker-compose dev stack running (see infra repo `nutrits/dev/`):
```bash
cd server && go run ./cmd/migrate
```
Expected: applies migration `0004_add_meal_image`. If not running the dev stack, skip — the integration test in the next step will reveal whether the migration logic is correct.

- [ ] **Step 7: Run the integration test, expect pass**

```bash
cd server && go test -tags integrationTest ./internal/db/...
```
Expected: PASS.

- [ ] **Step 8: Run unit tests to confirm no regressions**

```bash
cd server && go test ./...
```
Expected: all PASS.

- [ ] **Step 9: Commit**

```bash
git add server/migrations/0004_add_meal_image.sql server/internal/db/meals.go server/internal/db/meals_test.go server/models/models.go
git commit -m "feat(meals): add image_s3_key column and store round-trip"
```

---

## Task 2: Storage package — S3 client + presigner

**Files:**
- Create: `server/internal/storage/s3.go`
- Create: `server/internal/storage/s3_test.go`

This package wraps the AWS S3 SDK so handlers stay testable. It exposes `PresignPut`, `PresignGet`, and `GetObject` (used by the vision handler).

- [ ] **Step 1: Write the failing test**

```go
// server/internal/storage/s3_test.go
package storage_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/storage"
)

func TestPresignPut_BuildsScopedURL(t *testing.T) {
	// Use a fake presigner that returns the inputs as a stringified URL for verification.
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
```

- [ ] **Step 2: Run, expect compile failure**

```bash
cd server && go test ./internal/storage/...
```
Expected: package does not exist.

- [ ] **Step 3: Implement `storage/s3.go`**

```go
// Package storage wraps the AWS S3 client for meal image uploads and downloads.
package storage

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// Presigner is the minimal subset of s3.PresignClient we depend on. Defined as an
// interface so tests can inject a fake.
type Presigner interface {
	PresignPutObject(ctx context.Context, in *s3.PutObjectInput, opts ...func(*s3.PresignOptions)) (*PresignedRequest, error)
	PresignGetObject(ctx context.Context, in *s3.GetObjectInput, opts ...func(*s3.PresignOptions)) (*PresignedRequest, error)
}

// PresignedRequest is a small DTO of the underlying SDK type so callers don't import the SDK.
type PresignedRequest struct {
	URL    string
	Method string
}

// ObjectGetter is the minimal subset of s3.Client we use for reading objects.
type ObjectGetter interface {
	GetObject(ctx context.Context, in *s3.GetObjectInput, opts ...func(*s3.Options)) (*s3.GetObjectOutput, error)
}

// S3 wraps a presigner and object getter for one bucket.
type S3 struct {
	bucket    string
	presigner Presigner
	objects   ObjectGetter
}

// New constructs an S3 from the default AWS config plus the bucket name from env (MEAL_IMAGES_BUCKET).
// If S3_ENDPOINT_URL is set (local dev), it's used as the endpoint with path-style addressing.
func New(ctx context.Context, logger *slog.Logger) (*S3, error) {
	bucket := os.Getenv("MEAL_IMAGES_BUCKET")
	if bucket == "" {
		return nil, fmt.Errorf("MEAL_IMAGES_BUCKET not set")
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("load AWS config: %w", err)
	}
	var optFns []func(*s3.Options)
	if endpoint := os.Getenv("S3_ENDPOINT_URL"); endpoint != "" {
		logger.Info("Using custom S3 endpoint for local dev", "endpoint", endpoint)
		optFns = append(optFns, func(o *s3.Options) {
			o.BaseEndpoint = aws.String(endpoint)
			o.UsePathStyle = true
		})
	}
	client := s3.NewFromConfig(cfg, optFns...)
	presigner := sdkPresigner{p: s3.NewPresignClient(client)}
	return &S3{bucket: bucket, presigner: presigner, objects: client}, nil
}

// NewWithPresigner constructs an S3 using injected dependencies — for tests.
func NewWithPresigner(bucket string, presigner Presigner) *S3 {
	return &S3{bucket: bucket, presigner: presigner}
}

// Bucket returns the bucket name.
func (s *S3) Bucket() string { return s.bucket }

// PresignPut returns a presigned PUT URL plus the headers the client must send.
func (s *S3) PresignPut(ctx context.Context, key, contentType string, contentLength int64, ttl time.Duration) (string, map[string]string, error) {
	in := &s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(key),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(contentLength),
	}
	req, err := s.presigner.PresignPutObject(ctx, in, func(opts *s3.PresignOptions) {
		opts.Expires = ttl
	})
	if err != nil {
		return "", nil, fmt.Errorf("presign put: %w", err)
	}
	headers := map[string]string{
		"Content-Type":   contentType,
		"Content-Length": fmt.Sprintf("%d", contentLength),
	}
	return req.URL, headers, nil
}

// PresignGet returns a presigned GET URL for downloading the object.
func (s *S3) PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error) {
	in := &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)}
	req, err := s.presigner.PresignGetObject(ctx, in, func(opts *s3.PresignOptions) {
		opts.Expires = ttl
	})
	if err != nil {
		return "", fmt.Errorf("presign get: %w", err)
	}
	return req.URL, nil
}

// GetObject reads and returns the full body bytes for the given key.
func (s *S3) GetObject(ctx context.Context, key string) ([]byte, string, error) {
	if s.objects == nil {
		return nil, "", fmt.Errorf("S3 client not initialized for object reads (test mode)")
	}
	out, err := s.objects.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, "", fmt.Errorf("get object: %w", err)
	}
	defer out.Body.Close()
	body, err := io.ReadAll(out.Body)
	if err != nil {
		return nil, "", fmt.Errorf("read object body: %w", err)
	}
	contentType := http.DetectContentType(body)
	if out.ContentType != nil && *out.ContentType != "" {
		contentType = *out.ContentType
	}
	return body, contentType, nil
}

// sdkPresigner adapts the real SDK presign client to our Presigner interface.
type sdkPresigner struct {
	p *s3.PresignClient
}

func (s sdkPresigner) PresignPutObject(ctx context.Context, in *s3.PutObjectInput, opts ...func(*s3.PresignOptions)) (*PresignedRequest, error) {
	req, err := s.p.PresignPutObject(ctx, in, opts...)
	if err != nil {
		return nil, err
	}
	return &PresignedRequest{URL: req.URL, Method: req.Method}, nil
}

func (s sdkPresigner) PresignGetObject(ctx context.Context, in *s3.GetObjectInput, opts ...func(*s3.PresignOptions)) (*PresignedRequest, error) {
	req, err := s.p.PresignGetObject(ctx, in, opts...)
	if err != nil {
		return nil, err
	}
	return &PresignedRequest{URL: req.URL, Method: req.Method}, nil
}

// FakePresigner is an in-test implementation of Presigner.
type FakePresigner struct {
	LastKey           string
	LastContentType   string
	LastContentLength int64
}

func (f *FakePresigner) PresignPutObject(_ context.Context, in *s3.PutObjectInput, _ ...func(*s3.PresignOptions)) (*PresignedRequest, error) {
	f.LastKey = aws.ToString(in.Key)
	f.LastContentType = aws.ToString(in.ContentType)
	if in.ContentLength != nil {
		f.LastContentLength = *in.ContentLength
	}
	return &PresignedRequest{URL: "https://fake/" + aws.ToString(in.Key) + "?put", Method: "PUT"}, nil
}

func (f *FakePresigner) PresignGetObject(_ context.Context, in *s3.GetObjectInput, _ ...func(*s3.PresignOptions)) (*PresignedRequest, error) {
	return &PresignedRequest{URL: "https://fake/" + aws.ToString(in.Key) + "?get", Method: "GET"}, nil
}
```

- [ ] **Step 4: Get the new SDK dependency**

```bash
cd server && go get github.com/aws/aws-sdk-go-v2/service/s3
```
Expected: `go.mod` updated.

- [ ] **Step 5: Run tests, expect pass**

```bash
cd server && go test ./internal/storage/...
```
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add server/internal/storage/ server/go.mod server/go.sum
git commit -m "feat(storage): add S3 wrapper with presign and object reads"
```

---

## Task 3: Vision agent — Bedrock Converse call

**Files:**
- Create: `server/internal/ai/vision.go`
- Create: `server/internal/ai/vision_test.go`

The vision agent calls Bedrock `Converse` with an image content block and a system prompt optimized for downstream USDA lookups. In local mode (`BEDROCK_MOCK_URL` set), it POSTs to the mock URL the same way `NutritionAgent.invokeAgentHTTP` does, expecting the mock to return `{"description": "..."}`.

- [ ] **Step 1: Write the failing test**

```go
// server/internal/ai/vision_test.go
package ai_test

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/mr_mattr/nutrits/server/internal/ai"
)

func TestVisionAgent_DescribeMeal_UsesMock(t *testing.T) {
	t.Setenv("BEDROCK_MOCK_URL", "stub-handled-inline")
	v := ai.NewVisionAgent(nil) // nil client OK when mock is used
	v.MockTransport = func(prompt string) (string, error) {
		if !strings.Contains(prompt, "ground truth") {
			t.Errorf("expected user_text to be passed through to mock; got %q", prompt)
		}
		return "Grilled chicken (~6 oz), broccoli (~1 cup)", nil
	}
	got, err := v.DescribeMeal(context.Background(), slog.Default(), []byte("fake-jpeg-bytes"), "image/jpeg", "with brown rice on the side")
	if err != nil {
		t.Fatalf("DescribeMeal: %v", err)
	}
	if got != "Grilled chicken (~6 oz), broccoli (~1 cup)" {
		t.Errorf("unexpected description: %q", got)
	}
}
```

- [ ] **Step 2: Run, expect compile failure**

```bash
cd server && go test ./internal/ai/...
```
Expected: `ai.NewVisionAgent undefined`.

- [ ] **Step 3: Implement `ai/vision.go`**

```go
// Package ai — vision describe-meal call.
package ai

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
	bedrocktypes "github.com/aws/aws-sdk-go-v2/service/bedrockruntime/types"
)

const visionSystemPrompt = `You are a vision assistant that describes meals from photos for nutritional lookup.
List each visible food on its own line, in the format:
- <food name>, <preparation method>, ~<portion estimate with unit>
Prefer common food names that match the USDA Food Data Central database.
If the user provides text alongside the image, treat that text as ground truth for portions and ingredients.
Do not include nutritional values, opinions, or commentary. Output only the food list.`

// VisionAgent calls a vision-capable Bedrock model to describe a meal image.
type VisionAgent struct {
	client *bedrockruntime.Client

	// MockTransport, if non-nil, is used instead of the real Bedrock call. The string passed
	// is the combined text prompt (system + user text). For tests and local dev.
	MockTransport func(prompt string) (string, error)
}

// NewVisionAgent constructs a VisionAgent. Pass nil for the client in mock/test mode.
func NewVisionAgent(client *bedrockruntime.Client) *VisionAgent {
	return &VisionAgent{client: client}
}

// DescribeMeal sends imageBytes + optional userText to the vision model and returns a description.
func (v *VisionAgent) DescribeMeal(ctx context.Context, logger *slog.Logger, imageBytes []byte, contentType, userText string) (string, error) {
	if v.MockTransport != nil {
		logger.Info("VisionAgent: using mock transport")
		return v.MockTransport("system: " + visionSystemPrompt + "\nuser: " + userText + "\n(ground truth)")
	}
	if mockURL := os.Getenv("BEDROCK_MOCK_URL"); mockURL != "" {
		return v.invokeMockHTTP(ctx, logger, mockURL, userText)
	}

	modelID := os.Getenv("BEDROCK_VISION_MODEL_ID")
	if modelID == "" {
		return "", fmt.Errorf("BEDROCK_VISION_MODEL_ID not set")
	}
	format, err := bedrockImageFormat(contentType)
	if err != nil {
		return "", err
	}

	userBlocks := []bedrocktypes.ContentBlock{
		&bedrocktypes.ContentBlockMemberImage{Value: bedrocktypes.ImageBlock{
			Format: format,
			Source: &bedrocktypes.ImageSourceMemberBytes{Value: imageBytes},
		}},
	}
	if userText != "" {
		userBlocks = append(userBlocks, &bedrocktypes.ContentBlockMemberText{Value: "Ground truth from user: " + userText})
	}

	out, err := v.client.Converse(ctx, &bedrockruntime.ConverseInput{
		ModelId: aws.String(modelID),
		System: []bedrocktypes.SystemContentBlock{
			&bedrocktypes.SystemContentBlockMemberText{Value: visionSystemPrompt},
		},
		Messages: []bedrocktypes.Message{
			{
				Role:    bedrocktypes.ConversationRoleUser,
				Content: userBlocks,
			},
		},
	})
	if err != nil {
		logger.Error("Converse call failed", "error", err, "model_id", modelID)
		return "", fmt.Errorf("bedrock converse: %w", err)
	}

	msg, ok := out.Output.(*bedrocktypes.ConverseOutputMemberMessage)
	if !ok || len(msg.Value.Content) == 0 {
		return "", fmt.Errorf("converse returned no message content")
	}
	textBlock, ok := msg.Value.Content[0].(*bedrocktypes.ContentBlockMemberText)
	if !ok {
		return "", fmt.Errorf("converse first content block is not text")
	}
	return textBlock.Value, nil
}

func bedrockImageFormat(contentType string) (bedrocktypes.ImageFormat, error) {
	switch contentType {
	case "image/jpeg", "image/jpg":
		return bedrocktypes.ImageFormatJpeg, nil
	case "image/png":
		return bedrocktypes.ImageFormatPng, nil
	case "image/webp":
		return bedrocktypes.ImageFormatWebp, nil
	default:
		return "", fmt.Errorf("unsupported image content type: %s", contentType)
	}
}

// invokeMockHTTP mirrors NutritionAgent.invokeAgentHTTP — POSTs {prompt} expects {response}.
// Image bytes are not sent to the mock; the mock returns a canned description.
func (v *VisionAgent) invokeMockHTTP(ctx context.Context, logger *slog.Logger, mockURL, userText string) (string, error) {
	// implementation parallels existing invokeAgentHTTP in bedrock.go — use the same HTTP shape
	// so the dev-stack mock can handle both endpoints with one code path.
	prompt := "DESCRIBE_MEAL_IMAGE: " + userText
	return invokeMockHTTP(ctx, logger, mockURL, prompt)
}
```

Add a small shared helper at the bottom of `bedrock.go` (or move the existing HTTP body of `invokeAgentHTTP` into a package-level `invokeMockHTTP(ctx, logger, url, prompt) (string, error)` function and have both agents call it). Keep this refactor minimal — just hoist the existing function and call it from both places.

- [ ] **Step 4: Get the new SDK dependency**

```bash
cd server && go get github.com/aws/aws-sdk-go-v2/service/bedrockruntime
```

- [ ] **Step 5: Run tests, expect pass**

```bash
cd server && go test ./internal/ai/...
```
Expected: PASS for the new test and existing ai tests.

- [ ] **Step 6: Commit**

```bash
git add server/internal/ai/ server/go.mod server/go.sum
git commit -m "feat(ai): add VisionAgent for Bedrock Converse meal description"
```

---

## Task 4: Upload presign handler

**Files:**
- Create: `server/internal/handlers/uploads.go`
- Create: `server/internal/handlers/uploads_test.go`

The handler validates content type and length, generates a UUID-keyed S3 path scoped to the authenticated user, calls `storage.S3.PresignPut`, and returns the URL + required headers.

- [ ] **Step 1: Write the failing test**

```go
// server/internal/handlers/uploads_test.go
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
		S3Key          string            `json:"s3_key"`
		UploadURL      string            `json:"upload_url"`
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
```

Note: the test uses `middleware.WithUserID(ctx, userID)`. If no such helper exists, look at how existing handler tests set the user — they likely call into the middleware directly or use a small helper. If needed, add a test helper `func WithUserID(ctx context.Context, uid int) context.Context` to `middleware` that wraps the existing context-key set so tests can inject without going through auth. Reuse whatever existing tests use.

- [ ] **Step 2: Run, expect compile failure**

```bash
cd server && go test ./internal/handlers/...
```
Expected: `handlers.NewUploadsHandler undefined`.

- [ ] **Step 3: Implement `handlers/uploads.go`**

```go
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
	maxImageBytes     = 5 * 1024 * 1024 // 5 MiB
	presignPutTTL     = 5 * time.Minute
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
```

If `github.com/google/uuid` isn't already a dep, run `go get github.com/google/uuid` from `server/`.

- [ ] **Step 4: Run tests, expect pass**

```bash
cd server && go test ./internal/handlers/...
```
Expected: PASS for the three new tests and existing handler tests.

- [ ] **Step 5: Commit**

```bash
git add server/internal/handlers/uploads.go server/internal/handlers/uploads_test.go server/go.mod server/go.sum
git commit -m "feat(handlers): add POST /uploads/meal-image presign handler"
```

---

## Task 5: Describe-meal-image handler

**Files:**
- Create: `server/internal/handlers/describe.go`
- Create: `server/internal/handlers/describe_test.go`

Reads the image from S3 (after verifying the key prefix matches the caller), calls `VisionAgent.DescribeMeal`, returns the description.

- [ ] **Step 1: Write the failing test**

```go
// server/internal/handlers/describe_test.go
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
	var resp struct{ Description string `json:"description"` }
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
		t.Fatalf("status = %d", w.Code)
	}
}
```

- [ ] **Step 2: Run, expect compile failure**

```bash
cd server && go test ./internal/handlers/...
```
Expected: undefined `handlers.NewDescribeHandler`.

- [ ] **Step 3: Implement `handlers/describe.go`**

```go
package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/mr_mattr/nutrits/server/internal/middleware"
)

// ObjectStore is the subset of storage.S3 the describe handler uses. Defined as an
// interface for testability.
type ObjectStore interface {
	GetObject(ctx context.Context, key string) (body []byte, contentType string, err error)
}

// VisionDescriber is the subset of ai.VisionAgent the handler depends on.
type VisionDescriber interface {
	DescribeMeal(ctx context.Context, logger *slog.Logger, imageBytes []byte, contentType, userText string) (string, error)
}

// DescribeHandler handles POST /describe-meal-image.
type DescribeHandler struct {
	objects ObjectStore
	vision  VisionDescriber
}

func NewDescribeHandler(objects ObjectStore, vision VisionDescriber) *DescribeHandler {
	return &DescribeHandler{objects: objects, vision: vision}
}

type describeRequest struct {
	S3Key    string `json:"s3_key"`
	UserText string `json:"user_text,omitempty"`
}

func (h *DescribeHandler) Describe(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)

	var req describeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	userID := middleware.GetUserID(ctx)
	if !ownsKey(req.S3Key, userID) {
		logger.Warn("describe rejected: s3_key not owned by caller", "s3_key", req.S3Key, "user_id", userID)
		Error(w, http.StatusBadRequest, "Invalid s3_key")
		return
	}

	imageBytes, contentType, err := h.objects.GetObject(ctx, req.S3Key)
	if err != nil {
		logger.Error("failed to read image from S3", "error", err, "s3_key", req.S3Key)
		Error(w, http.StatusBadRequest, "Image not found")
		return
	}

	desc, err := h.vision.DescribeMeal(ctx, logger, imageBytes, contentType, req.UserText)
	if err != nil {
		logger.Error("vision call failed", "error", err)
		Error(w, http.StatusBadGateway, "Failed to analyze image")
		return
	}

	JSON(w, http.StatusOK, map[string]string{"description": desc})
}

// ownsKey returns true iff key has the form "meal-images/<userID>/...".
func ownsKey(key string, userID int) bool {
	prefix := fmt.Sprintf("meal-images/%d/", userID)
	return strings.HasPrefix(key, prefix)
}
```

- [ ] **Step 4: Run tests, expect pass**

```bash
cd server && go test ./internal/handlers/...
```
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/handlers/describe.go server/internal/handlers/describe_test.go
git commit -m "feat(handlers): add POST /describe-meal-image vision endpoint"
```

---

## Task 6: Extend AnalyzeMeal to accept and persist `image_s3_key`

**Files:**
- Modify: `server/internal/handlers/meals.go` (`AnalyzeMeal`)
- Modify: `server/internal/handlers/meals_test.go` (new test cases)

The handler now reads the optional `image_s3_key` from the request body, validates ownership (same prefix check), and persists it via the new `InsertPendingWithImage`. The async flow itself is unchanged (the agent still consumes `description` only).

- [ ] **Step 1: Write the failing test**

Locate existing `AnalyzeMeal` test scaffolding in `server/internal/handlers/meals_test.go`. Add:

```go
func TestAnalyzeMeal_PersistsImageS3Key(t *testing.T) {
	// Use whatever test scaffolding the existing TestAnalyzeMealEndpoint uses for stores +
	// lambda invoker. The new assertion: after AnalyzeMeal succeeds, the inserted row carries
	// the image_s3_key.
	scaffold := newAnalyzeMealScaffold(t)        // existing helper or extract one
	scaffold.userID = 42

	body := `{"description":"chicken bowl","eaten_at":"2026-06-04T12:00:00Z","image_s3_key":"meal-images/42/abc.jpg"}`
	resp := scaffold.do(t, body)
	if resp.Code != http.StatusAccepted {
		t.Fatalf("status = %d body=%s", resp.Code, resp.Body.String())
	}

	stored := scaffold.lastInsertedMeal(t)
	if stored.ImageS3Key.String != "meal-images/42/abc.jpg" {
		t.Errorf("image_s3_key not persisted: %q", stored.ImageS3Key.String)
	}
}

func TestAnalyzeMeal_RejectsOtherUsersImageKey(t *testing.T) {
	scaffold := newAnalyzeMealScaffold(t)
	scaffold.userID = 42
	body := `{"description":"chicken bowl","eaten_at":"2026-06-04T12:00:00Z","image_s3_key":"meal-images/99/abc.jpg"}`
	resp := scaffold.do(t, body)
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.Code)
	}
}
```

If `meals_test.go` doesn't have a scaffold, build a small one inline (a stub `MealsStore` interface or a real store against a test DB — match what existing tests do).

- [ ] **Step 2: Run, expect failure**

```bash
cd server && go test ./internal/handlers/ -run TestAnalyzeMeal
```
Expected: the new tests fail (image_s3_key not in stored row or not rejected).

- [ ] **Step 3: Modify `AnalyzeMeal`**

In `server/internal/handlers/meals.go`, in `AnalyzeMeal`:

After the existing `mealReq.Description` length check, add:
```go
if mealReq.ImageS3Key != "" {
	if !ownsKey(mealReq.ImageS3Key, userID) {
		// note: userID is established earlier; if not, move the GetUserID line above this check
		logger.Warn("analyze-meal rejected: image_s3_key not owned by caller", "s3_key", mealReq.ImageS3Key, "user_id", userID)
		Error(w, http.StatusBadRequest, "Invalid image_s3_key")
		return
	}
}
```

Then replace the existing `InsertPending` call:
```go
mealID, err := h.mealsStore.InsertPending(userID, correlationID, mealReq.Description, mealReq.EatenAt)
```
with:
```go
mealID, err := h.mealsStore.InsertPendingWithImage(ctx, userID, correlationID, mealReq.Description, mealReq.ImageS3Key, mealReq.EatenAt)
```

Move the `userID := middleware.GetUserID(ctx)` line up if needed so it's defined before the ownership check.

The handler doesn't need to pass `image_s3_key` into the async event — the agent prompt doesn't change. The key is already persisted on the row.

- [ ] **Step 4: Run tests, expect pass**

```bash
cd server && go test ./internal/handlers/ -run TestAnalyzeMeal
```
Expected: PASS.

- [ ] **Step 5: Run full handler tests**

```bash
cd server && go test ./internal/handlers/...
```
Expected: all PASS.

- [ ] **Step 6: Commit**

```bash
git add server/internal/handlers/meals.go server/internal/handlers/meals_test.go
git commit -m "feat(meals): accept and persist image_s3_key on analyze-meal"
```

---

## Task 7: Image-URL handler

**Files:**
- Create: `server/internal/handlers/meal_image.go`
- Create: `server/internal/handlers/meal_image_test.go`

`GET /meals/{id}/image-url` looks up the meal, verifies ownership, presigns a GET URL.

- [ ] **Step 1: Write the failing test**

```go
// server/internal/handlers/meal_image_test.go
package handlers_test

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mr_mattr/nutrits/server/internal/handlers"
	"github.com/mr_mattr/nutrits/server/internal/middleware"
	"github.com/mr_mattr/nutrits/server/models"
)

type stubMealLookup struct {
	meal *models.MealAnalysis
}

func (s *stubMealLookup) GetByID(mealID, userID int) (*models.MealAnalysis, error) {
	return s.meal, nil
}

type stubGetPresigner struct{ url string }

func (s *stubGetPresigner) PresignGet(_ context.Context, _ string, _ /* ttl */ any) (string, error) {
	return s.url, nil
}

func TestMealImageURL_HappyPath(t *testing.T) {
	lookup := &stubMealLookup{meal: &models.MealAnalysis{
		ID:         5, UserID: 7,
		ImageS3Key: sql.NullString{String: "meal-images/7/abc.jpg", Valid: true},
	}}
	h := handlers.NewMealImageHandler(lookup, &stubGetPresigner{url: "https://signed/abc.jpg"})

	req := httptest.NewRequest(http.MethodGet, "/meals/5/image-url", nil).
		WithContext(middleware.WithUserID(context.Background(), 7))
	req.SetPathValue("id", "5")
	w := httptest.NewRecorder()
	h.GetImageURL(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d", w.Code)
	}
}

func TestMealImageURL_NotFoundForMealWithoutImage(t *testing.T) {
	lookup := &stubMealLookup{meal: &models.MealAnalysis{ID: 5, UserID: 7}}
	h := handlers.NewMealImageHandler(lookup, &stubGetPresigner{url: "x"})
	req := httptest.NewRequest(http.MethodGet, "/meals/5/image-url", nil).
		WithContext(middleware.WithUserID(context.Background(), 7))
	req.SetPathValue("id", "5")
	w := httptest.NewRecorder()
	h.GetImageURL(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("status=%d, want 404", w.Code)
	}
}
```

Note: keep the `PresignGet` interface in the handler small enough that the stub above compiles — the real `storage.S3.PresignGet(ctx, key, ttl time.Duration)` should match. Adjust the stub above to use `time.Duration` explicitly (kept loose in the test sketch for readability).

- [ ] **Step 2: Run, expect compile failure**

```bash
cd server && go test ./internal/handlers/ -run TestMealImageURL
```

- [ ] **Step 3: Implement `handlers/meal_image.go`**

```go
package handlers

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/mr_mattr/nutrits/server/internal/middleware"
	"github.com/mr_mattr/nutrits/server/models"
)

const presignGetTTL = 10 * time.Minute

// MealLookup is the subset of MealsStore used here.
type MealLookup interface {
	GetByID(mealID, userID int) (*models.MealAnalysis, error)
}

// GetPresigner is the subset of storage.S3 used here.
type GetPresigner interface {
	PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
}

// MealImageHandler issues presigned GET URLs for an existing meal's image.
type MealImageHandler struct {
	meals    MealLookup
	presign  GetPresigner
}

func NewMealImageHandler(meals MealLookup, presign GetPresigner) *MealImageHandler {
	return &MealImageHandler{meals: meals, presign: presign}
}

// GetImageURL handles GET /meals/{id}/image-url.
func (h *MealImageHandler) GetImageURL(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	userID := middleware.GetUserID(ctx)

	mealID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || mealID <= 0 {
		Error(w, http.StatusBadRequest, "Invalid meal id")
		return
	}

	meal, err := h.meals.GetByID(mealID, userID)
	if err != nil {
		logger.Error("lookup meal failed", "error", err, "meal_id", mealID)
		Error(w, http.StatusInternalServerError, "Failed to load meal")
		return
	}
	if meal == nil || !meal.ImageS3Key.Valid || meal.ImageS3Key.String == "" {
		Error(w, http.StatusNotFound, "Meal has no image")
		return
	}

	url, err := h.presign.PresignGet(ctx, meal.ImageS3Key.String, presignGetTTL)
	if err != nil {
		logger.Error("presign get failed", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to create image URL")
		return
	}

	expiresAt := time.Now().Add(presignGetTTL).UTC().Format(time.RFC3339)
	JSON(w, http.StatusOK, map[string]string{"url": url, "expires_at": expiresAt})
}
```

- [ ] **Step 4: Run tests, expect pass**

```bash
cd server && go test ./internal/handlers/ -run TestMealImageURL
```

- [ ] **Step 5: Commit**

```bash
git add server/internal/handlers/meal_image.go server/internal/handlers/meal_image_test.go
git commit -m "feat(handlers): add GET /meals/{id}/image-url"
```

---

## Task 8: Wire new handlers + routes + config

**Files:**
- Modify: `server/internal/handlers/router.go` (register routes)
- Modify: `server/handler.go` (`validateConfig`, `NewApp` wiring)

- [ ] **Step 1: Extend `validateConfig` in `server/handler.go`**

Inside `validateConfig`, in the `isLocalMode` branch add:
```go
requiredVars["MEAL_IMAGES_BUCKET"] = os.Getenv("MEAL_IMAGES_BUCKET")
```
In the prod branch add:
```go
requiredVars["MEAL_IMAGES_BUCKET"] = os.Getenv("MEAL_IMAGES_BUCKET")
requiredVars["BEDROCK_VISION_MODEL_ID"] = os.Getenv("BEDROCK_VISION_MODEL_ID")
```

- [ ] **Step 2: Wire new clients + handlers in `NewApp`**

Add imports to `server/handler.go`:
```go
"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
"github.com/mr_mattr/nutrits/server/internal/storage"
```

In `NewApp`, after the existing `bedrockAgentClient := bedrockagentruntime.NewFromConfig(cfg)` line:
```go
bedrockRuntimeClient := bedrockruntime.NewFromConfig(cfg)
visionAgent := ai.NewVisionAgent(bedrockRuntimeClient)

s3Store, err := storage.New(ctx, logger)
if err != nil {
	return nil, fmt.Errorf("failed to initialize S3 storage: %w", err)
}
```

Add the new handlers (next to the existing `mealsHandler := ...`):
```go
uploadsHandler := handlers.NewUploadsHandler(s3Store)
describeHandler := handlers.NewDescribeHandler(s3Store, visionAgent)
mealImageHandler := handlers.NewMealImageHandler(mealsStore, s3Store)
```

Update the `NewRouter` call to pass them in (next step adds the signature change).

- [ ] **Step 3: Update `NewRouter` signature + register routes**

In `server/internal/handlers/router.go`, change `NewRouter`'s signature to accept the three new handlers:
```go
func NewRouter(
	logger *slog.Logger,
	mealsHandler *MealsHandler,
	chatHandler *ChatHandler,
	authHandler *AuthHandler,
	jobsHandler *JobsHandler,
	goalsHandler *GoalsHandler,
	uploadsHandler *UploadsHandler,
	describeHandler *DescribeHandler,
	mealImageHandler *MealImageHandler,
) *Router {
```

Inside, register the routes alongside the existing ones:
```go
mux.Handle("POST /uploads/meal-image", middleware.Auth(http.HandlerFunc(uploadsHandler.RequestUpload)))
mux.Handle("POST /describe-meal-image", middleware.Auth(http.HandlerFunc(describeHandler.Describe)))
mux.Handle("GET /meals/{id}/image-url", middleware.Auth(http.HandlerFunc(mealImageHandler.GetImageURL)))
```

Update the call site in `server/handler.go` to pass the three new args.

- [ ] **Step 4: Run all server tests**

```bash
cd server && go test ./...
```
Expected: PASS. If any existing test calls `NewRouter` directly, update it to pass nils or stubs for the new handler args.

- [ ] **Step 5: Build to confirm it compiles for Lambda target**

```bash
cd server && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o /tmp/bootstrap .
```
Expected: build succeeds.

- [ ] **Step 6: Commit**

```bash
git add server/handler.go server/internal/handlers/router.go
git commit -m "feat: wire image upload, describe, and image-url routes"
```

---

## Task 9: Frontend — `services/api.js` additions

**Files:**
- Modify: `ui/src/services/api.js`

- [ ] **Step 1: Locate `submitMealForAnalysis` and add `image_s3_key` passthrough**

Find the function (currently around line 154). Change the body to spread the optional `image_s3_key`:
```js
export const submitMealForAnalysis = async (mealData) => {
  // mealData: { description, eaten_at, image_s3_key? }
  return api.post('/analyze-meal', mealData)
}
```
If the current implementation manually constructs the request body, just include `image_s3_key` only when present (drop empty strings/nulls to avoid sending an empty field).

- [ ] **Step 2: Add the four new functions at the end of `api.js`**

```js
/**
 * Request a presigned S3 PUT URL for a meal image.
 * @param {{ contentType: string, contentLength: number }} req
 * @returns {Promise<{ s3_key: string, upload_url: string, required_headers: Object<string,string> }>}
 */
export const requestMealImageUpload = async ({ contentType, contentLength }) => {
  const { data } = await api.post('/uploads/meal-image', {
    content_type: contentType,
    content_length: contentLength,
  })
  return data
}

/**
 * Upload the image file directly to S3 via the presigned URL.
 * Uses fetch (not the api axios instance) to avoid sending auth/correlation headers to S3.
 */
export const uploadMealImage = async (uploadUrl, requiredHeaders, file) => {
  const resp = await fetch(uploadUrl, {
    method: 'PUT',
    headers: requiredHeaders,
    body: file,
  })
  if (!resp.ok) {
    throw new Error(`S3 upload failed: ${resp.status} ${resp.statusText}`)
  }
}

/**
 * Ask the server to describe the uploaded image using the vision model.
 * @param {{ s3Key: string, userText?: string }} req
 * @returns {Promise<string>} description
 */
export const describeMealImage = async ({ s3Key, userText = '' }) => {
  const { data } = await api.post('/describe-meal-image', {
    s3_key: s3Key,
    user_text: userText,
  })
  return data.description
}

/**
 * Get a presigned GET URL for an existing meal's image.
 * @returns {Promise<string>} url
 */
export const getMealImageUrl = async (mealId) => {
  const { data } = await api.get(`/meals/${mealId}/image-url`)
  return data.url
}
```

- [ ] **Step 3: Lint**

```bash
cd ui && npm run lint
```
Expected: PASS (or only stylistic warnings).

- [ ] **Step 4: Commit**

```bash
git add ui/src/services/api.js
git commit -m "feat(ui): add meal image upload/describe/url API functions"
```

---

## Task 10: Frontend — `useMealImage` composable

**Files:**
- Create: `ui/src/composables/useMealImage.js`

Encapsulates the upload + describe pipeline so `MealForm.vue` stays thin.

- [ ] **Step 1: Create the composable**

```js
// ui/src/composables/useMealImage.js
import { ref } from 'vue'
import { requestMealImageUpload, uploadMealImage, describeMealImage } from '../services/api'

const ALLOWED_TYPES = ['image/jpeg', 'image/png', 'image/webp']
const MAX_BYTES = 5 * 1024 * 1024 // 5 MiB

export function useMealImage() {
  const file = ref(null)
  const previewUrl = ref('')
  const s3Key = ref('')
  const stage = ref('idle') // idle | uploading | describing | ready | error
  const error = ref('')

  const reset = () => {
    if (previewUrl.value) URL.revokeObjectURL(previewUrl.value)
    file.value = null
    previewUrl.value = ''
    s3Key.value = ''
    stage.value = 'idle'
    error.value = ''
  }

  /**
   * Select a file: validate, upload to S3, request a description.
   * Returns the description string (may be '' if describe failed but upload succeeded).
   */
  const selectFile = async (newFile, userText = '') => {
    reset()
    if (!ALLOWED_TYPES.includes(newFile.type)) {
      stage.value = 'error'
      error.value = 'Please choose a JPEG, PNG, or WebP image.'
      return ''
    }
    if (newFile.size > MAX_BYTES) {
      stage.value = 'error'
      error.value = 'Image must be under 5 MB.'
      return ''
    }

    file.value = newFile
    previewUrl.value = URL.createObjectURL(newFile)

    try {
      stage.value = 'uploading'
      const { s3_key, upload_url, required_headers } = await requestMealImageUpload({
        contentType: newFile.type,
        contentLength: newFile.size,
      })
      s3Key.value = s3_key
      await uploadMealImage(upload_url, required_headers, newFile)
    } catch (err) {
      stage.value = 'error'
      error.value = err.message || 'Upload failed. Try again.'
      return ''
    }

    try {
      stage.value = 'describing'
      const description = await describeMealImage({ s3Key: s3Key.value, userText })
      stage.value = 'ready'
      return description
    } catch (err) {
      // Image was uploaded successfully; describe failure is non-fatal.
      stage.value = 'ready'
      error.value = "Couldn't auto-describe the photo — please describe it yourself."
      return ''
    }
  }

  return { file, previewUrl, s3Key, stage, error, selectFile, reset }
}
```

- [ ] **Step 2: Lint**

```bash
cd ui && npm run lint
```

- [ ] **Step 3: Commit**

```bash
git add ui/src/composables/useMealImage.js
git commit -m "feat(ui): add useMealImage composable for upload+describe"
```

---

## Task 11: Frontend — `MealForm.vue` integration

**Files:**
- Modify: `ui/src/components/MealForm.vue`

- [ ] **Step 1: Add the file picker and thumbnail above the textarea**

In the template, between the form header and the existing `<div class="form-row">`, add a photo section:

```html
<div class="photo-section">
  <button v-if="!image.previewUrl" type="button" class="photo-button" @click="triggerFilePicker" :disabled="isLoading">
    📷 Add photo
  </button>
  <div v-else class="photo-preview">
    <img :src="image.previewUrl" alt="meal photo" />
    <button type="button" class="photo-remove" @click="image.reset()" :disabled="isLoading">✕</button>
    <div class="photo-stage" v-if="image.stage === 'uploading'">Uploading…</div>
    <div class="photo-stage" v-else-if="image.stage === 'describing'">Looking at your photo…</div>
    <div class="photo-error" v-if="image.error">{{ image.error }}</div>
  </div>
  <input ref="fileInput" type="file" accept="image/jpeg,image/png,image/webp" hidden @change="onFileSelected" />
</div>
```

- [ ] **Step 2: Update the script setup to use the composable**

Inside `setup()`, add:
```js
import { useMealImage } from '../composables/useMealImage'
// ...
const image = useMealImage()
const fileInput = ref(null)
const triggerFilePicker = () => fileInput.value?.click()

const onFileSelected = async (e) => {
  const f = e.target.files?.[0]
  if (!f) return
  const description = await image.selectFile(f, mealDescription.value)
  if (description) {
    mealDescription.value = mealDescription.value
      ? `${mealDescription.value}\n\n${description}`
      : description
  }
  // reset the input so re-selecting the same file fires change
  e.target.value = ''
}
```

Return the new bindings:
```js
return {
  // ...existing
  image,
  fileInput,
  triggerFilePicker,
  onFileSelected,
}
```

- [ ] **Step 3: Pass `image_s3_key` to the submit call**

In `analyzeMeal()`, change the body passed to `submitMealForAnalysis`:
```js
const response = await submitMealForAnalysis({
  description: description,
  eaten_at: eatenAt,
  ...(image.s3Key.value ? { image_s3_key: image.s3Key.value } : {}),
})
```

After successful submit, reset the image composable along with the existing form clears:
```js
image.reset()
```

Also disable submit while `image.stage` is `'uploading'` or `'describing'`:
```js
:disabled="isLoading || !mealDescription.trim() || image.stage === 'uploading' || image.stage === 'describing'"
```

- [ ] **Step 4: Add styles for the new section**

In `<style scoped>`, add:
```css
.photo-section { margin-bottom: 1rem; }
.photo-button {
  background: #f0f4ff; border: 2px dashed #b4c5ff; color: #4458a8;
  padding: 0.75rem 1.25rem; border-radius: 10px; cursor: pointer;
  font-size: 1rem; font-weight: 500;
}
.photo-button:hover:not(:disabled) { background: #e4ebff; }
.photo-preview {
  position: relative; display: inline-block;
  border: 1px solid #e1e5e9; border-radius: 10px; overflow: hidden;
}
.photo-preview img { display: block; max-width: 240px; max-height: 240px; }
.photo-remove {
  position: absolute; top: 6px; right: 6px;
  background: rgba(0,0,0,0.6); color: white; border: none;
  border-radius: 50%; width: 28px; height: 28px; cursor: pointer; font-size: 1rem;
}
.photo-stage { padding: 0.5rem 0.75rem; font-size: 0.875rem; color: #555; background: #f8f9ff; }
.photo-error { padding: 0.5rem 0.75rem; font-size: 0.875rem; color: #c33; background: #fee; }
```

- [ ] **Step 5: Lint**

```bash
cd ui && npm run lint
```

- [ ] **Step 6: Manual sanity check**

If the local docker-compose dev stack is running:
```bash
cd ui && npm run dev
```
Open `http://localhost:5173`, log in, click "📷 Add photo", select a JPEG, watch progress states transition, confirm the textarea fills with a description, edit it, submit, and confirm the meal appears in history. Then submit a text-only meal to confirm regression-free.

If the dev stack isn't running, skip this step — Task 14 covers manual smoke.

- [ ] **Step 7: Commit**

```bash
git add ui/src/components/MealForm.vue
git commit -m "feat(ui): add photo input to MealForm with auto-description"
```

---

## Task 12: Frontend — `MealHistory.vue` thumbnail

**Files:**
- Modify: `ui/src/components/MealHistory.vue`

- [ ] **Step 1: Locate the per-meal render block**

Open `ui/src/components/MealHistory.vue`. Find the template loop that renders each meal (likely `v-for="meal in meals"`).

- [ ] **Step 2: Add the thumbnail**

Inside each meal item, before or alongside the description, add:
```html
<img
  v-if="meal.image_s3_key"
  :src="imageUrls[meal.id] || ''"
  alt="meal photo"
  class="meal-thumb"
  loading="lazy"
  @click="openLightbox(meal.id)"
/>
```

- [ ] **Step 3: Wire up URL fetching**

In `setup()`, add:
```js
import { ref, watch } from 'vue'
import { getMealImageUrl } from '../services/api'

const imageUrls = ref({})  // meal.id -> presigned URL
const lightboxUrl = ref('')

watch(() => props.meals, async (newMeals) => {
  for (const m of newMeals) {
    if (m.image_s3_key && !imageUrls.value[m.id]) {
      try {
        imageUrls.value[m.id] = await getMealImageUrl(m.id)
      } catch (e) {
        // best-effort; broken thumbnail acceptable
      }
    }
  }
}, { immediate: true, deep: false })

const openLightbox = (mealId) => {
  lightboxUrl.value = imageUrls.value[mealId] || ''
}
const closeLightbox = () => { lightboxUrl.value = '' }

return { /* existing */, imageUrls, lightboxUrl, openLightbox, closeLightbox }
```

Add a lightbox overlay at the end of the template:
```html
<div v-if="lightboxUrl" class="meal-lightbox" @click="closeLightbox">
  <img :src="lightboxUrl" alt="meal photo full size" />
</div>
```

And the styles:
```css
.meal-thumb {
  width: 64px; height: 64px; object-fit: cover;
  border-radius: 8px; cursor: pointer; margin-right: 0.75rem;
}
.meal-lightbox {
  position: fixed; inset: 0; background: rgba(0,0,0,0.85);
  display: flex; align-items: center; justify-content: center; z-index: 9999;
}
.meal-lightbox img { max-width: 90vw; max-height: 90vh; border-radius: 8px; }
```

- [ ] **Step 4: Lint**

```bash
cd ui && npm run lint
```

- [ ] **Step 5: Commit**

```bash
git add ui/src/components/MealHistory.vue
git commit -m "feat(ui): show meal photo thumbnails in history"
```

---

## Task 13: Infra-repo change checklist (separate work, not in this repo)

**Files:**
- Create: `docs/superpowers/notes/2026-06-04-infra-changes-meal-image.md`

Document exactly what needs to change in the sibling `infra` repo so the deploy isn't ambiguous. This task produces no infra code in *this* repo — the actual TF changes are a separate plan in the infra repo.

- [ ] **Step 1: Write the checklist**

```markdown
# Infra changes for meal image input (sibling repo: ../infra)

## tf/modules/nutrits/main.tf

1. Add `aws_s3_bucket "meal_images"` named `${var.project}-${var.environment}-meal-images`.
2. Enforce server-side encryption (`aws_s3_bucket_server_side_encryption_configuration` with AES256).
3. Block all public access (`aws_s3_bucket_public_access_block`).
4. CORS configuration allowing `PUT` and `GET` from the SPA origin (mirror whatever the existing API CORS uses — variable likely already exists).
5. Lifecycle rule to abort incomplete multipart uploads after 1 day.
6. Extend the bedrock-processor Lambda IAM role to allow `s3:GetObject` on `arn:aws:s3:::${bucket}/*`. PutObject is NOT granted to the Lambda (uploads come direct from the browser via presigned URL).
7. Add Lambda env vars: `MEAL_IMAGES_BUCKET = aws_s3_bucket.meal_images.id` and `BEDROCK_VISION_MODEL_ID = var.bedrock_vision_model_id`.
8. Extend Lambda IAM policy to allow `bedrock:InvokeModel` on the vision model ARN (in addition to the existing inline-agent permission).
9. Add API Gateway resources + methods for:
   - `POST /uploads/meal-image`
   - `POST /describe-meal-image`
   - `GET /meals/{id}/image-url`
   Mirror the existing `POST /analyze-meal` configuration (auth, integration, CORS OPTIONS sibling).

## tf/nutrits/{prod,staging}/

Add `bedrock_vision_model_id` variable + value. Recommend `anthropic.claude-haiku-4-5-...` (confirm exact model id in Bedrock console).

## nutrits/dev/docker-compose.yml

Add `minio` service:
```yaml
minio:
  image: minio/minio:latest
  ports: ["9000:9000", "9001:9001"]
  environment:
    MINIO_ROOT_USER: minio
    MINIO_ROOT_PASSWORD: minio123
  command: server /data --console-address :9001
```

Add an init container or one-time `mc mb` step to create the `nutrits-dev-meal-images` bucket.

Update the local-server env to include:
- `MEAL_IMAGES_BUCKET=nutrits-dev-meal-images`
- `S3_ENDPOINT_URL=http://minio:9000`
- `AWS_ACCESS_KEY_ID=minio`
- `AWS_SECRET_ACCESS_KEY=minio123`
- `AWS_REGION=us-east-1`

## nutrits/dev/mock-ai-server.go

Add a handler for the describe path. The local VisionAgent in `BEDROCK_MOCK_URL` mode POSTs `{prompt: "DESCRIBE_MEAL_IMAGE: <user text>"}`; respond with `{response: "Grilled chicken (~6 oz), broccoli (~1 cup), brown rice (~1/2 cup)"}` or similar canned text.
```

- [ ] **Step 2: Commit**

```bash
mkdir -p docs/superpowers/notes
git add docs/superpowers/notes/2026-06-04-infra-changes-meal-image.md
git commit -m "docs: checklist for infra repo changes for meal image input"
```

---

## Task 14: End-to-end smoke (requires infra checklist done in sibling repo)

This task is a verification gate. Do not mark complete until the dev stack works end-to-end.

- [ ] **Step 1: Bring up the local dev stack**

In the infra repo: `cd ../infra/nutrits/dev && docker compose up`. Wait for Postgres, MinIO, mock-AI, and the local-server to be healthy.

- [ ] **Step 2: Run migrations against the dev DB**

```bash
cd server && go run ./cmd/migrate
```
Expected: `0004_add_meal_image` applies.

- [ ] **Step 3: Start the UI dev server**

```bash
cd ui && npm run dev
```

- [ ] **Step 4: Manual smoke checklist**

Open `http://localhost:5173`, log in, then:
- [ ] Submit a text-only meal — analysis flows through unchanged.
- [ ] Click "📷 Add photo", choose a JPEG ≤ 5 MB — thumbnail appears, "Uploading…" then "Looking at your photo…" then description fills the textarea.
- [ ] Edit the description and submit. Meal appears in history with a thumbnail.
- [ ] Click the thumbnail — lightbox opens with full image.
- [ ] Try to upload an HEIC or oversize file — rejected client-side before any network call.
- [ ] Stop the local-server mid-upload, attempt an upload — error message shown, text input still works.
- [ ] Submit a meal with photo + text together — both end up in the textarea before submission.

- [ ] **Step 5: Lint everything**

```bash
cd server && go vet ./... && go test ./...
cd ui && npm run lint
```

- [ ] **Step 6: Final commit (if any cleanup needed)**

If any fixes came out of smoke testing, commit them here. Otherwise nothing to do.

---

## Notes for the executor

- The async `MealProcessEvent` does not need an `image_s3_key` field. The vision pass runs synchronously *before* `POST /analyze-meal` is called, so by the time the async event fires, the description (vision-generated + user-edited) is already in the payload.
- The `Insert` legacy method (line ~191 of `meals.go`) is unused by the current async flow. Don't extend it for `image_s3_key` unless you find a live call site.
- If `middleware.WithUserID` doesn't exist as a test helper, add it as a thin wrapper that puts the user_id in the same context key the real `middleware.Auth` uses. Look at `middleware/auth.go` for the key name.
- The bedrockruntime SDK constants for `ImageFormat` are `ImageFormatJpeg`, `ImageFormatPng`, `ImageFormatGif`, `ImageFormatWebp` — confirm by reading the package once you've run `go get`.
- The mock-AI endpoint in dev mode receives the full HTTP body, not the image. The describe handler's mock branch only sends the prompt text, so MinIO doesn't need real images for the dev flow to work end-to-end (though uploads will still PUT real bytes to MinIO so the lightbox works in dev).
