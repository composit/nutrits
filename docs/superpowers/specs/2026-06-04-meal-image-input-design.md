# Meal image input — design

**Date:** 2026-06-04
**Status:** Draft, awaiting user review

## Goal

Let users submit a meal as a photo, optionally with text, and get the same
nutritional analysis they get today from a text description. The image
augments the existing text flow; either or both inputs are accepted.

## User flow

1. User opens `MealForm`. The text description and datetime inputs are
   unchanged. A new "📷 Add photo" button reveals a file picker / drag-drop
   area.
2. User selects an image. Client validates JPEG / PNG / WebP, ≤ 5 MB, one
   file. A thumbnail preview appears with an ✕ to remove.
3. The form silently:
   1. Calls `POST /uploads/meal-image` to get a presigned S3 PUT URL.
   2. PUTs the file directly to S3.
   3. Calls `POST /describe-meal-image` with the resulting `s3_key`.
4. The returned description is appended to the textarea (preserving any
   user-typed text, separated by a blank line). The user reviews and edits.
5. User clicks "Analyze Nutrition". `POST /analyze-meal` is called with the
   edited description, `eaten_at`, and the `image_s3_key`. The existing
   async inline-agent + USDA MCP flow runs unchanged.
6. After the job completes, the meal row shows in `MealHistory` with a
   thumbnail. Clicking the thumbnail opens a lightbox.

If the user types text without attaching a photo, the flow is identical to
today's — none of the new endpoints are hit.

## API contract

All endpoints require existing JWT auth.

### `POST /uploads/meal-image` (new, sync)
```
req:  { content_type: "image/jpeg" | "image/png" | "image/webp",
        content_length: <int, ≤ 5_242_880> }
resp: { s3_key: "meal-images/{user_id}/{uuid}.{ext}",
        upload_url: <presigned PUT, 5 min TTL>,
        required_headers: { "Content-Type": "...", ... } }
err:  400 if content_type unsupported or content_length > 5 MB
```
Presigned URL is scoped to the exact key, content-type, and length.

### `POST /describe-meal-image` (new, sync)
```
req:  { s3_key: string, user_text?: string }
resp: { description: string }
err:  400 if s3_key prefix doesn't match `meal-images/{caller_user_id}/`
      502 if Bedrock fails
```
Calls `bedrockruntime.Converse` with `BEDROCK_VISION_MODEL_ID` and an
image content block fetched from S3. System prompt asks for one line per
food with prep method and estimated portion, optimized for downstream USDA
lookups. If `user_text` is provided, the model is told to treat it as
ground truth for portions or ingredients. Must complete within API
Gateway's 29 s timeout; vision-only calls are well under this.

### `POST /analyze-meal` (existing, extended)
```
req: + image_s3_key?: string         # optional, validated for ownership
```
Handler verifies the key prefix matches the caller, persists it on the
meal row, then runs the existing async pipeline. The async processor's
prompt is unchanged — it consumes `description` only. The image is
persisted purely so it can be displayed in history.

### `GET /meals/{id}/image-url` (new, sync)
```
resp: { url: string, expires_at: ISO8601 }   # presigned GET, 10 min TTL
err:  404 if meal not owned by caller or has no image
```

### `GET /meals` (existing, extended)
Response rows include `image_s3_key` (nullable). Frontend uses presence to
decide whether to call the image-url endpoint.

## Vision pass

Single Bedrock Converse call:
- Model: `$BEDROCK_VISION_MODEL_ID` (intended: Claude Haiku 4.5 — fast,
  vision-capable, cheap)
- Content: system prompt + user message with an image block (S3-sourced)
  + optional `user_text` block
- No tool use at this stage. Output goes straight into the form.

Rationale for the two-stage split (vision → existing agent rather than
fusing into one inline-agent call with `InlineSessionState.Files`):
- The expensive USDA tool-calling flow is left untouched.
- The user sees and edits the description before agent invocation, which
  catches misidentified foods and bad portion estimates before they
  propagate.
- The two model choices can be tuned independently (cheap vision, more
  capable agent).
- Two Bedrock invocations per image-submitted meal is acceptable given
  Haiku's per-call cost.

## Storage and infra

### S3 bucket (infra repo, `tf/modules/nutrits/main.tf`)
- Name: `${project}-${env}-meal-images`
- Private, SSE-S3, all public access blocked
- CORS: `PUT, GET` from the SPA origin (matches `CORS_ALLOWED_ORIGIN`)
- Lifecycle: abort incomplete multipart uploads after 1 day
- No expiry on completed objects — images are retained alongside the meal
  row indefinitely
- Key layout: `meal-images/{user_id}/{uuid}.{ext}`
  - The `user_id` prefix is the ownership check for presign endpoints

### IAM
The main `bedrock-processor` Lambda role gets `s3:GetObject` on
`arn:.../meal-images/*`. PutObject is not granted because uploads come
direct from the browser via the presigned URL. Presigning GETs uses the
Lambda's own credentials.

### Lambda env vars (infra repo)
- `MEAL_IMAGES_BUCKET` — bucket name
- `BEDROCK_VISION_MODEL_ID` — vision-capable Bedrock model ID

`validateConfig` in `server/handler.go` is extended to require both in
prod mode (and in local mode for the bucket — local mode points at MinIO).

### DB migration (`server/migrations/NNNN_add_meal_image.sql`)
```sql
ALTER TABLE meals ADD COLUMN image_s3_key TEXT;
```
Nullable; existing rows stay NULL; no index (looked up via meal id).

`MealsStore.Insert`, `UpdateWithAnalysis`, and `GET /meals` SELECT are
extended to round-trip the column. New queries use named arguments per the
parent CLAUDE.md preference.

### Local dev (`../infra/nutrits/dev/`)
- docker-compose adds a `minio` service for S3-compatible local storage
- `MEAL_IMAGES_BUCKET` points at the MinIO bucket
- New optional env var `S3_ENDPOINT_URL` (unset in prod, set in dev to
  the MinIO endpoint); when set, the S3 SDK client is configured with
  this endpoint and path-style addressing. Presigned URLs need their
  host rewritten to `localhost` so the browser can reach them — the
  upload handler returns the browser-visible URL, not the container DNS
  name.
- `bedrock-mock-adapter.go` / `mock-ai-server.go` gain a stub for the
  describe call that returns a canned description without reading the
  image, so the full flow works offline
- `init_db.sql` gets the new column

## Frontend

### `services/api.js`
- `requestMealImageUpload({ contentType, contentLength })`
- `uploadMealImage(uploadUrl, headers, file)` — raw PUT to S3; no auth
  header, no correlation ID
- `describeMealImage({ s3Key, userText })`
- `getMealImageUrl(mealId)`

### `composables/useMealImage.js` (new)
Encapsulates the upload + describe pipeline.
```
state: { file, previewUrl, s3Key, stage, error }
       // stage: 'idle' | 'uploading' | 'describing' | 'ready' | 'error'
methods: selectFile(file), reset()
```
Validates type/size client-side. Returns the resulting `description` for
the form to splice into the textarea.

### `MealForm.vue` (extended)
- "📷 Add photo" button reveals a file input / drag-drop area above the
  textarea. The text-only visual layout is unchanged for users who don't
  add a photo.
- On file select: thumbnail preview with ✕, auto-run upload + describe,
  inline progress text ("Uploading…", "Looking at your photo…").
- On describe success: append returned description to textarea,
  preserving any user-typed text with a blank-line separator. User edits
  freely.
- `analyzeMeal()` passes `image_s3_key` from the composable.
- After successful submit: composable resets, file input clears.

### `MealHistory.vue` (extended)
- Each meal with `image_s3_key` renders a ~64 px lazy-loaded thumbnail
- Click opens a full-size lightbox
- Image URLs fetched on demand via `getMealImageUrl`, cached in component
  state for the session

## Error handling

| Failure                       | Behavior                                                                                          |
| ----------------------------- | ------------------------------------------------------------------------------------------------- |
| Upload PUT fails              | Thumbnail stays with retry button; text input still works                                         |
| Describe call fails           | Image stays attached; textarea unchanged; hint: "couldn't read photo — describe it yourself"      |
| Analyze fails                 | Existing failure path (`status='failed'`, shown in history); `image_s3_key` still persisted       |
| File > 5 MB or wrong type     | Rejected client-side before any network call                                                      |
| Presign returns 400           | Same UX as upload failure                                                                         |

The image_s3_key is persisted on the meal row regardless of whether the
describe step succeeded, so the photo is always recoverable from history.

## Tests

### Backend (Go)
- `handlers/uploads_test.go`: presign returns URL scoped to caller's
  user_id; rejects oversize or disallowed content type
- `handlers/describe_meal_image_test.go`: rejects s3_key with wrong prefix;
  happy path with mocked Converse client returns description; Bedrock
  error surfaces as 502
- `handlers/meals_test.go`: extend existing `AnalyzeMeal` tests for
  `image_s3_key` round-trip; new test for `GET /meals/{id}/image-url`
- `db/meals_test.go`: insert / select round-trips the new column
  (integration test, `-tags integrationTest`)
- Mock Converse client follows the existing `BEDROCK_MOCK_URL` pattern

### Frontend
- `npm run lint` clean
- Manual smoke in the local docker-compose dev stack:
  - photo only, photo + text, text only (regression)
  - oversize file rejected before network call
  - network failure mid-upload — retry works
  - history thumbnails render and expand

### Infra
- `tf plan` clean in `tf/nutrits/staging` after the module change
- Browser PUT from `localhost:5173` against the staging bucket succeeds
  (CORS verification)

## Out of scope

- Multiple images per meal
- Server-side HEIC → JPEG conversion
- In-browser cropping or editing
- Re-analyze from photo (existing reanalyze runs on the stored
  description, which is sufficient since the description originated from
  the photo)
- Image-based search across history
