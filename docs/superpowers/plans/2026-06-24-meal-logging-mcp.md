# Meal-logging MCP server — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Expose a remote MCP server (a `POST /mcp` route on the existing bedrock-processor Lambda) with a single `log_meal` tool that writes a caller-supplied description + nutrients straight to the `meals` table as `completed`, never invoking Bedrock.

**Architecture:** A new `internal/mcp` package builds an MCP server (official Go SDK, stateless Streamable HTTP) exposing `log_meal`. A Bearer-token auth middleware resolves a long-lived per-user API token to a `user_id`, injects it into the request context, and the tool handler persists the meal via a new `MealsStore.InsertCompleted`. API tokens are minted/managed through JWT-protected `/user/api-tokens` endpoints.

**Tech Stack:** Go 1.26, `database/sql` + `lib/pq` (positional `$N` args), `github.com/modelcontextprotocol/go-sdk` v1.6.1, Aurora Postgres, AWS Lambda + API Gateway.

**Spec:** `docs/superpowers/specs/2026-06-23-meal-logging-mcp-design.md`

**Key facts already verified against the codebase / SDK:**
- `mcp.AddTool[In,Out]` infers the input JSON schema from the `In` struct. Plain fields (no `,omitempty`) are inferred **required** and validated *before* the handler; `*string` with `,omitempty` is optional. (Verified empirically with `jsonschema.For`.)
- Returning a non-nil `error` from a `ToolHandlerFor` produces a tool error result (`IsError`), not a protocol error.
- `mcp.NewStreamableHTTPHandler(getServer, opts)` returns a `*StreamableHTTPHandler` which is an `http.Handler`; in stateless mode it runs each call in the incoming request's context, so middleware-injected context values reach the tool handler.
- `middleware.WithUserID(ctx, id)` / `middleware.GetUserID(ctx)` already exist (`internal/middleware/auth.go`).
- Go 1.22 `http.ServeMux`: a pattern with **no method** (`"/mcp"`) matches all methods for that path.

**Verification commands (run from `server/`):**
- `gofmt -l .` (expect no output), `go vet ./...`, `go build ./...`, `go test ./...`
- DB integration tests are gated by `//go:build integrationTest` and skip unless `TEST_DATABASE_URL` is set: `go test -tags integrationTest ./internal/db/...`

---

## File structure

**Create:**
- `server/migrations/0006_add_api_tokens.sql` — `api_tokens` table
- `server/internal/db/tokens.go` — `TokenStore` (create/resolve/list/revoke)
- `server/internal/db/tokens_test.go` — integration tests for `TokenStore`
- `server/internal/mcp/server.go` — MCP server, `log_meal` tool, input/output types, validation
- `server/internal/mcp/server_test.go` — unit tests for the tool handler + schema contract
- `server/internal/mcp/auth.go` — Bearer-token auth middleware
- `server/internal/mcp/auth_test.go` — unit tests for the middleware
- `server/internal/mcp/http.go` — assembles auth + stateless Streamable-HTTP handler
- `server/internal/mcp/http_test.go` — end-to-end test over real HTTP transport
- `server/internal/handlers/tokens.go` — JWT-protected token-management HTTP handlers
- `server/internal/handlers/tokens_test.go` — unit tests for the handlers

**Modify:**
- `server/go.mod` / `server/go.sum` — add the MCP SDK
- `server/internal/db/meals.go` — add `InsertCompleted`
- `server/internal/db/meals_test.go` — add `InsertCompleted` integration test (+ `models` import)
- `server/internal/handlers/router.go` — `NewRouter` signature + `/mcp` and `/user/api-tokens` routes
- `server/handler.go` — wire `TokenStore`, `TokensHandler`, MCP handler

**Separate repo (`../infra`):**
- `tf/modules/nutrits/main.tf` — API Gateway resources/methods for `/mcp` and `/user/api-tokens`

---

## Task 1: Add the MCP SDK dependency and the migration

**Files:**
- Modify: `server/go.mod`, `server/go.sum`
- Create: `server/migrations/0006_add_api_tokens.sql`

- [ ] **Step 1: Add the SDK**

Run (from `server/`):
```bash
go get github.com/modelcontextprotocol/go-sdk@v1.6.1
```
Expected: `go.mod` gains `github.com/modelcontextprotocol/go-sdk v1.6.1` (and `go.sum` updates). It may also bump indirect deps (e.g. `golang.org/x/sys`, `golang-jwt/jwt/v5`) — that is expected.

- [ ] **Step 2: Verify it compiles**

Run: `go build ./...`
Expected: builds with no errors.

- [ ] **Step 3: Create the migration**

Create `server/migrations/0006_add_api_tokens.sql`:
```sql
-- Migration: 0006_add_api_tokens
-- Description: Per-user long-lived API tokens for the MCP server. Stored as SHA-256 hashes.

CREATE TABLE IF NOT EXISTS api_tokens (
    id           SERIAL PRIMARY KEY,
    user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash   TEXT NOT NULL UNIQUE,
    name         TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ,
    revoked_at   TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_api_tokens_user_id ON api_tokens (user_id);
```

- [ ] **Step 4: Commit**

```bash
git add server/go.mod server/go.sum server/migrations/0006_add_api_tokens.sql
git commit -m "feat: add MCP SDK dependency and api_tokens migration"
```

---

## Task 2: TokenStore

**Files:**
- Create: `server/internal/db/tokens.go`
- Create: `server/internal/db/tokens_test.go`

- [ ] **Step 1: Write the failing test**

Create `server/internal/db/tokens_test.go`:
```go
//go:build integrationTest

package db_test

import (
	"context"
	"testing"

	"github.com/mr_mattr/nutrits/server/internal/db"
)

func TestTokenStore_CreateResolveRevoke(t *testing.T) {
	ctx := context.Background()
	sqlDB := newTestDB(t)
	store := db.NewTokenStore(sqlDB)
	userID := createTestUser(t, sqlDB)

	plaintext, err := store.CreateToken(ctx, userID, "laptop")
	if err != nil {
		t.Fatalf("CreateToken: %v", err)
	}
	if plaintext == "" {
		t.Fatal("expected non-empty token")
	}

	gotID, err := store.ResolveToken(ctx, plaintext)
	if err != nil {
		t.Fatalf("ResolveToken: %v", err)
	}
	if gotID != userID {
		t.Fatalf("ResolveToken user: want %d, got %d", userID, gotID)
	}

	tokens, err := store.ListTokens(ctx, userID)
	if err != nil {
		t.Fatalf("ListTokens: %v", err)
	}
	if len(tokens) != 1 {
		t.Fatalf("want 1 token, got %d", len(tokens))
	}
	if tokens[0].Name != "laptop" {
		t.Fatalf("want name laptop, got %q", tokens[0].Name)
	}

	ok, err := store.RevokeToken(ctx, userID, tokens[0].ID)
	if err != nil {
		t.Fatalf("RevokeToken: %v", err)
	}
	if !ok {
		t.Fatal("expected revoke to affect a row")
	}

	if _, err := store.ResolveToken(ctx, plaintext); err == nil {
		t.Fatal("expected revoked token to fail resolution")
	}
}

func TestTokenStore_ResolveInvalid(t *testing.T) {
	ctx := context.Background()
	sqlDB := newTestDB(t)
	store := db.NewTokenStore(sqlDB)
	if _, err := store.ResolveToken(ctx, "nutrits_pat_does_not_exist"); err == nil {
		t.Fatal("expected error for unknown token")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test -tags integrationTest ./internal/db/ -run TestTokenStore`
Expected: FAIL to compile — `undefined: db.NewTokenStore` (or SKIP if `TEST_DATABASE_URL` unset, in which case rely on Step 4 with a DB available).

- [ ] **Step 3: Write the implementation**

Create `server/internal/db/tokens.go`:
```go
package db

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

// ErrInvalidToken is returned when an API token does not resolve to an active user.
var ErrInvalidToken = errors.New("invalid api token")

const tokenPrefix = "nutrits_pat_"

// TokenStore handles API token persistence.
type TokenStore struct {
	db *sql.DB
}

// NewTokenStore creates a new TokenStore.
func NewTokenStore(db *sql.DB) *TokenStore { return &TokenStore{db: db} }

// TokenInfo is non-secret metadata about an API token.
type TokenInfo struct {
	ID         int        `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
}

// hashToken returns the hex-encoded SHA-256 of a plaintext token. Tokens are high-entropy
// random secrets, so a fast hash with a unique-index lookup is appropriate (and necessary —
// the value is looked up by hash).
func hashToken(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(sum[:])
}

// CreateToken generates a new API token for the user, stores its hash, and returns the
// plaintext exactly once. The plaintext is not recoverable afterward.
func (s *TokenStore) CreateToken(ctx context.Context, userID int, name string) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("failed to generate token: %w", err)
	}
	plaintext := tokenPrefix + base64.RawURLEncoding.EncodeToString(raw)

	var nameVal any
	if name != "" {
		nameVal = name
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO api_tokens (user_id, token_hash, name)
		VALUES ($1, $2, $3)`,
		userID, hashToken(plaintext), nameVal)
	if err != nil {
		return "", fmt.Errorf("failed to insert api token: %w", err)
	}
	return plaintext, nil
}

// ResolveToken returns the user ID for a valid, non-revoked token and bumps last_used_at.
func (s *TokenStore) ResolveToken(ctx context.Context, plaintext string) (int, error) {
	var userID int
	err := s.db.QueryRowContext(ctx, `
		UPDATE api_tokens SET last_used_at = now()
		WHERE token_hash = $1 AND revoked_at IS NULL
		RETURNING user_id`,
		hashToken(plaintext)).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrInvalidToken
	}
	if err != nil {
		return 0, fmt.Errorf("failed to resolve api token: %w", err)
	}
	return userID, nil
}

// ListTokens returns non-secret metadata for the user's tokens, newest first.
func (s *TokenStore) ListTokens(ctx context.Context, userID int) ([]TokenInfo, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, COALESCE(name, ''), created_at, last_used_at, revoked_at
		FROM api_tokens
		WHERE user_id = $1
		ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to list api tokens: %w", err)
	}
	defer rows.Close()

	var out []TokenInfo
	for rows.Next() {
		var t TokenInfo
		if err := rows.Scan(&t.ID, &t.Name, &t.CreatedAt, &t.LastUsedAt, &t.RevokedAt); err != nil {
			return nil, fmt.Errorf("failed to scan api token: %w", err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating api tokens: %w", err)
	}
	return out, nil
}

// RevokeToken marks one of the user's tokens revoked. Returns false if no matching active
// token exists.
func (s *TokenStore) RevokeToken(ctx context.Context, userID, id int) (bool, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE api_tokens SET revoked_at = now()
		WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL`, id, userID)
	if err != nil {
		return false, fmt.Errorf("failed to revoke api token: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test -tags integrationTest ./internal/db/ -run TestTokenStore`
Expected: PASS (with `TEST_DATABASE_URL` set to a Postgres that has migration 0006 applied). If no DB is available, the tests SKIP — at minimum confirm `go build ./...` and `go vet ./...` pass.

- [ ] **Step 5: Commit**

```bash
git add server/internal/db/tokens.go server/internal/db/tokens_test.go
git commit -m "feat: add TokenStore for API token create/resolve/list/revoke"
```

---

## Task 3: MealsStore.InsertCompleted

**Files:**
- Modify: `server/internal/db/meals.go`
- Modify: `server/internal/db/meals_test.go`

- [ ] **Step 1: Write the failing test**

Add to `server/internal/db/meals_test.go` (and ensure the import block includes `"github.com/mr_mattr/nutrits/server/models"`):
```go
func TestMealsStore_InsertCompleted(t *testing.T) {
	ctx := context.Background()
	sqlDB := newTestDB(t)
	store := db.NewMealsStore(sqlDB)
	userID := createTestUser(t, sqlDB)

	n := models.NutritionalData{
		Calories: 250, Protein: 12, Carbohydrates: 30, Fat: 8,
		Fiber: 4, Sugar: 2, SaturatedFat: 1, Sodium: 0, Cholesterol: 0,
		VitaminA: 0, VitaminC: 0, VitaminD: 0, Calcium: 100, Iron: 1, Potassium: 200,
	}
	mealID, err := store.InsertCompleted(ctx, userID, "mcp-test", "grilled chicken", time.Now(), n)
	if err != nil {
		t.Fatalf("InsertCompleted: %v", err)
	}

	meal, err := store.GetByID(mealID, userID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if meal == nil {
		t.Fatal("expected meal to exist")
	}
	if meal.Status != db.MealStatusCompleted {
		t.Fatalf("want status completed, got %s", meal.Status)
	}
	if meal.Analysis.String != "Logged via MCP" {
		t.Fatalf("want analysis marker, got %q", meal.Analysis.String)
	}
	if meal.Nutrition.Calories != 250 || meal.Nutrition.Calcium != 100 {
		t.Fatalf("nutrients not persisted: %+v", meal.Nutrition)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test -tags integrationTest ./internal/db/ -run TestMealsStore_InsertCompleted`
Expected: FAIL to compile — `store.InsertCompleted undefined` (or SKIP without a DB).

- [ ] **Step 3: Write the implementation**

Add to `server/internal/db/meals.go` (it already imports `context`, `encoding/json`, `fmt`, `time`, and `models`):
```go
// InsertCompleted inserts a fully-formed meal in a single statement, bypassing the
// pending/analyzing state machine. Used by the MCP log_meal tool: the nutrients are supplied
// by the caller and the description is stored verbatim — it is never sent to Bedrock.
func (s *MealsStore) InsertCompleted(ctx context.Context, userID int, correlationID, description string, eatenAt time.Time, n models.NutritionalData) (int, error) {
	var mealID int
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO meals (
			user_id, correlation_id, description, status, eaten_at,
			analysis, calories, protein_g, carbohydrates_g, fat_g, fiber_g, sugar_g,
			saturated_fat_g, sodium_mg, cholesterol_mg, vitamin_a_mcg, vitamin_c_mg,
			vitamin_d_mcg, calcium_mg, iron_mg, potassium_mg, raw_usda_data
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9, $10, $11, $12,
			$13, $14, $15, $16, $17,
			$18, $19, $20, $21, '[]'::jsonb
		)
		RETURNING id`,
		userID, correlationID, description, MealStatusCompleted, eatenAt,
		"Logged via MCP", n.Calories, n.Protein, n.Carbohydrates, n.Fat, n.Fiber, n.Sugar,
		n.SaturatedFat, n.Sodium, n.Cholesterol, n.VitaminA, n.VitaminC,
		n.VitaminD, n.Calcium, n.Iron, n.Potassium,
	).Scan(&mealID)
	if err != nil {
		return 0, fmt.Errorf("failed to insert completed meal: %w", err)
	}
	return mealID, nil
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test -tags integrationTest ./internal/db/ -run TestMealsStore_InsertCompleted`
Expected: PASS (with DB). Without a DB, confirm `go build ./...` and `go vet ./...` pass.

- [ ] **Step 5: Commit**

```bash
git add server/internal/db/meals.go server/internal/db/meals_test.go
git commit -m "feat: add MealsStore.InsertCompleted for direct (non-analyzed) meals"
```

---

## Task 4: MCP log_meal tool

**Files:**
- Create: `server/internal/mcp/server.go`
- Create: `server/internal/mcp/server_test.go`

- [ ] **Step 1: Write the failing test**

Create `server/internal/mcp/server_test.go`:
```go
package mcp

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/mr_mattr/nutrits/server/internal/middleware"
	"github.com/mr_mattr/nutrits/server/models"
)

type fakeMealLogger struct {
	called         bool
	gotUserID      int
	gotDescription string
	gotEatenAt     time.Time
	gotNutrition   models.NutritionalData
	mealID         int
	err            error
}

func (f *fakeMealLogger) InsertCompleted(ctx context.Context, userID int, correlationID, description string, eatenAt time.Time, n models.NutritionalData) (int, error) {
	f.called = true
	f.gotUserID = userID
	f.gotDescription = description
	f.gotEatenAt = eatenAt
	f.gotNutrition = n
	return f.mealID, f.err
}

func validInput() LogMealInput {
	return LogMealInput{
		Description: "oatmeal", Calories: 300, ProteinG: 10, CarbohydratesG: 50, FatG: 5,
		FiberG: 8, SugarG: 1, SaturatedFatG: 1, SodiumMg: 0, CholesterolMg: 0,
		VitaminAMcg: 0, VitaminCMg: 0, VitaminDMcg: 0, CalciumMg: 20, IronMg: 2, PotassiumMg: 150,
	}
}

func ctxWithUser(id int) context.Context {
	return middleware.WithUserID(context.Background(), id)
}

func TestLogMeal_Success(t *testing.T) {
	fake := &fakeMealLogger{mealID: 42}
	tool := &logMealTool{meals: fake}
	res, out, err := tool.handle(ctxWithUser(7), nil, validInput())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.MealID != 42 || out.Status != "completed" {
		t.Fatalf("unexpected output: %+v", out)
	}
	if !fake.called || fake.gotUserID != 7 || fake.gotDescription != "oatmeal" {
		t.Fatalf("InsertCompleted not called correctly: %+v", fake)
	}
	if res == nil || len(res.Content) == 0 {
		t.Fatal("expected text content in result")
	}
}

func TestLogMeal_DefaultsEatenAtToNow(t *testing.T) {
	fake := &fakeMealLogger{mealID: 1}
	tool := &logMealTool{meals: fake}
	before := time.Now().Add(-time.Second)
	if _, _, err := tool.handle(ctxWithUser(1), nil, validInput()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fake.gotEatenAt.Before(before) {
		t.Fatalf("expected eaten_at defaulted to ~now, got %v", fake.gotEatenAt)
	}
}

func TestLogMeal_UsesProvidedEatenAt(t *testing.T) {
	fake := &fakeMealLogger{mealID: 1}
	tool := &logMealTool{meals: fake}
	in := validInput()
	ts := "2026-01-02T15:04:05Z"
	in.EatenAt = &ts
	if _, _, err := tool.handle(ctxWithUser(1), nil, in); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fake.gotEatenAt.UTC().Format(time.RFC3339) != ts {
		t.Fatalf("want eaten_at %s, got %v", ts, fake.gotEatenAt)
	}
}

func TestLogMeal_Unauthenticated(t *testing.T) {
	fake := &fakeMealLogger{}
	tool := &logMealTool{meals: fake}
	if _, _, err := tool.handle(context.Background(), nil, validInput()); err == nil {
		t.Fatal("expected error when no user id in context")
	}
	if fake.called {
		t.Fatal("InsertCompleted must not be called when unauthenticated")
	}
}

func TestLogMeal_NegativeNutrientRejected(t *testing.T) {
	in := validInput()
	in.SodiumMg = -1
	fake := &fakeMealLogger{}
	tool := &logMealTool{meals: fake}
	if _, _, err := tool.handle(ctxWithUser(1), nil, in); err == nil {
		t.Fatal("expected validation error for negative nutrient")
	}
	if fake.called {
		t.Fatal("InsertCompleted must not be called on invalid input")
	}
}

func TestLogMeal_EmptyDescriptionRejected(t *testing.T) {
	in := validInput()
	in.Description = ""
	tool := &logMealTool{meals: &fakeMealLogger{}}
	if _, _, err := tool.handle(ctxWithUser(1), nil, in); err == nil {
		t.Fatal("expected validation error for empty description")
	}
}

func TestLogMeal_BadEatenAtRejected(t *testing.T) {
	in := validInput()
	bad := "not-a-date"
	in.EatenAt = &bad
	tool := &logMealTool{meals: &fakeMealLogger{}}
	if _, _, err := tool.handle(ctxWithUser(1), nil, in); err == nil {
		t.Fatal("expected validation error for bad eaten_at")
	}
}

func TestLogMeal_ZeroNutrientsAccepted(t *testing.T) {
	in := validInput()
	in.Calories = 0
	in.VitaminDMcg = 0
	fake := &fakeMealLogger{mealID: 5}
	tool := &logMealTool{meals: fake}
	if _, _, err := tool.handle(ctxWithUser(1), nil, in); err != nil {
		t.Fatalf("zero nutrient values should be accepted: %v", err)
	}
}

func TestLogMeal_DBErrorReturnsError(t *testing.T) {
	fake := &fakeMealLogger{err: errors.New("db down")}
	tool := &logMealTool{meals: fake}
	if _, _, err := tool.handle(ctxWithUser(1), nil, validInput()); err == nil {
		t.Fatal("expected error when InsertCompleted fails")
	}
}

// Locks the core contract: description + all 15 nutrients required; eaten_at optional.
func TestLogMealInput_SchemaRequiredFields(t *testing.T) {
	schema, err := jsonschema.For[LogMealInput](nil)
	if err != nil {
		t.Fatalf("infer schema: %v", err)
	}
	required := map[string]bool{}
	for _, r := range schema.Required {
		required[r] = true
	}
	for _, f := range []string{
		"description", "calories", "protein_g", "carbohydrates_g", "fat_g", "fiber_g",
		"sugar_g", "saturated_fat_g", "sodium_mg", "cholesterol_mg", "vitamin_a_mcg",
		"vitamin_c_mg", "vitamin_d_mcg", "calcium_mg", "iron_mg", "potassium_mg",
	} {
		if !required[f] {
			t.Errorf("expected %q to be required", f)
		}
	}
	if required["eaten_at"] {
		t.Error("eaten_at should be optional")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/mcp/ -run TestLogMeal`
Expected: FAIL to compile — `undefined: LogMealInput`, `logMealTool`, etc.

> Note: the schema test imports `github.com/google/jsonschema-go/jsonschema`, a transitive dependency of the MCP SDK. It resolves through the module graph. If `go test` instead reports a missing `go.sum` entry for it, run `go get github.com/google/jsonschema-go/jsonschema` once, then re-run.

- [ ] **Step 3: Write the implementation**

Create `server/internal/mcp/server.go`:
```go
// Package mcp implements a Model Context Protocol server exposing a log_meal tool that
// persists a caller-supplied meal directly, without any Bedrock analysis.
package mcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mr_mattr/nutrits/server/internal/middleware"
	"github.com/mr_mattr/nutrits/server/models"
)

const maxDescriptionLength = 2000

// mealLogger is the subset of db.MealsStore the log_meal tool depends on.
type mealLogger interface {
	InsertCompleted(ctx context.Context, userID int, correlationID, description string, eatenAt time.Time, n models.NutritionalData) (int, error)
}

// LogMealInput is the typed argument schema for the log_meal tool. Nutrient fields are plain
// float64 so the SDK infers them as required (and validates presence before the handler);
// eaten_at is a pointer with ",omitempty" so it is inferred as optional.
type LogMealInput struct {
	Description    string  `json:"description" jsonschema:"the meal description, stored verbatim and never analyzed"`
	Calories       float64 `json:"calories" jsonschema:"total calories (kcal)"`
	ProteinG       float64 `json:"protein_g" jsonschema:"protein in grams"`
	CarbohydratesG float64 `json:"carbohydrates_g" jsonschema:"carbohydrates in grams"`
	FatG           float64 `json:"fat_g" jsonschema:"fat in grams"`
	FiberG         float64 `json:"fiber_g" jsonschema:"fiber in grams"`
	SugarG         float64 `json:"sugar_g" jsonschema:"sugar in grams"`
	SaturatedFatG  float64 `json:"saturated_fat_g" jsonschema:"saturated fat in grams"`
	SodiumMg       float64 `json:"sodium_mg" jsonschema:"sodium in milligrams"`
	CholesterolMg  float64 `json:"cholesterol_mg" jsonschema:"cholesterol in milligrams"`
	VitaminAMcg    float64 `json:"vitamin_a_mcg" jsonschema:"vitamin A in micrograms"`
	VitaminCMg     float64 `json:"vitamin_c_mg" jsonschema:"vitamin C in milligrams"`
	VitaminDMcg    float64 `json:"vitamin_d_mcg" jsonschema:"vitamin D in micrograms"`
	CalciumMg      float64 `json:"calcium_mg" jsonschema:"calcium in milligrams"`
	IronMg         float64 `json:"iron_mg" jsonschema:"iron in milligrams"`
	PotassiumMg    float64 `json:"potassium_mg" jsonschema:"potassium in milligrams"`
	EatenAt        *string `json:"eaten_at,omitempty" jsonschema:"RFC3339 timestamp when the meal was eaten; defaults to now"`
}

// LogMealOutput is the structured result of the log_meal tool.
type LogMealOutput struct {
	MealID int    `json:"meal_id"`
	Status string `json:"status"`
}

type logMealTool struct {
	meals mealLogger
}

func (t *logMealTool) handle(ctx context.Context, _ *mcp.CallToolRequest, in LogMealInput) (*mcp.CallToolResult, LogMealOutput, error) {
	userID := middleware.GetUserID(ctx)
	if userID == 0 {
		return nil, LogMealOutput{}, errors.New("unauthenticated: no user in context")
	}
	if err := validateInput(in); err != nil {
		return nil, LogMealOutput{}, err
	}

	eatenAt := time.Now()
	if in.EatenAt != nil && *in.EatenAt != "" {
		parsed, err := time.Parse(time.RFC3339, *in.EatenAt)
		if err != nil {
			return nil, LogMealOutput{}, fmt.Errorf("invalid eaten_at: must be an RFC3339 timestamp (%v)", err)
		}
		eatenAt = parsed
	}

	mealID, err := t.meals.InsertCompleted(ctx, userID, newCorrelationID(), in.Description, eatenAt, toNutritionalData(in))
	if err != nil {
		// Detail is logged by the caller; the tool surfaces a generic message.
		return nil, LogMealOutput{}, errors.New("failed to save meal")
	}

	out := LogMealOutput{MealID: mealID, Status: "completed"}
	text := fmt.Sprintf("Logged: %s — %.0f kcal", in.Description, in.Calories)
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, out, nil
}

func validateInput(in LogMealInput) error {
	if in.Description == "" {
		return errors.New("description is required")
	}
	if len(in.Description) > maxDescriptionLength {
		return fmt.Errorf("description must be at most %d characters", maxDescriptionLength)
	}
	for _, f := range []struct {
		name string
		val  float64
	}{
		{"calories", in.Calories}, {"protein_g", in.ProteinG}, {"carbohydrates_g", in.CarbohydratesG},
		{"fat_g", in.FatG}, {"fiber_g", in.FiberG}, {"sugar_g", in.SugarG},
		{"saturated_fat_g", in.SaturatedFatG}, {"sodium_mg", in.SodiumMg}, {"cholesterol_mg", in.CholesterolMg},
		{"vitamin_a_mcg", in.VitaminAMcg}, {"vitamin_c_mg", in.VitaminCMg}, {"vitamin_d_mcg", in.VitaminDMcg},
		{"calcium_mg", in.CalciumMg}, {"iron_mg", in.IronMg}, {"potassium_mg", in.PotassiumMg},
	} {
		if f.val < 0 {
			return fmt.Errorf("%s must be >= 0", f.name)
		}
	}
	return nil
}

func toNutritionalData(in LogMealInput) models.NutritionalData {
	return models.NutritionalData{
		Calories:      in.Calories,
		Protein:       in.ProteinG,
		Carbohydrates: in.CarbohydratesG,
		Fat:           in.FatG,
		Fiber:         in.FiberG,
		Sugar:         in.SugarG,
		SaturatedFat:  in.SaturatedFatG,
		Sodium:        in.SodiumMg,
		Cholesterol:   in.CholesterolMg,
		VitaminA:      in.VitaminAMcg,
		VitaminC:      in.VitaminCMg,
		VitaminD:      in.VitaminDMcg,
		Calcium:       in.CalciumMg,
		Iron:          in.IronMg,
		Potassium:     in.PotassiumMg,
	}
}

func newCorrelationID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "mcp-unknown"
	}
	return "mcp-" + hex.EncodeToString(b)
}

// NewServer builds an MCP server exposing the single log_meal tool.
func NewServer(meals mealLogger) *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "nutrits-meal-logger", Version: "1.0.0"}, nil)
	tool := &logMealTool{meals: meals}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "log_meal",
		Description: "Save a meal with its nutrition directly to the user's history. The description is stored verbatim and is NOT analyzed or modified.",
	}, tool.handle)
	return srv
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/mcp/ -run TestLogMeal`
Expected: PASS (all subtests).

- [ ] **Step 5: Commit**

```bash
git add server/internal/mcp/server.go server/internal/mcp/server_test.go
git commit -m "feat: add MCP log_meal tool with validation and required-field schema"
```

---

## Task 5: MCP Bearer-token auth middleware

**Files:**
- Create: `server/internal/mcp/auth.go`
- Create: `server/internal/mcp/auth_test.go`

- [ ] **Step 1: Write the failing test**

Create `server/internal/mcp/auth_test.go`:
```go
package mcp

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mr_mattr/nutrits/server/internal/middleware"
)

type fakeResolver struct {
	userID int
	err    error
	gotTok string
}

func (f *fakeResolver) ResolveToken(ctx context.Context, plaintext string) (int, error) {
	f.gotTok = plaintext
	return f.userID, f.err
}

func TestTokenAuth_MissingHeader(t *testing.T) {
	h := TokenAuth(&fakeResolver{}, slog.Default())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("next handler must not be called")
	}))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("POST", "/mcp", nil))
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("want 401, got %d", rr.Code)
	}
}

func TestTokenAuth_InvalidToken(t *testing.T) {
	h := TokenAuth(&fakeResolver{err: errors.New("nope")}, slog.Default())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("next handler must not be called")
	}))
	req := httptest.NewRequest("POST", "/mcp", nil)
	req.Header.Set("Authorization", "Bearer bad")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("want 401, got %d", rr.Code)
	}
}

func TestTokenAuth_InjectsUserID(t *testing.T) {
	resolver := &fakeResolver{userID: 99}
	var gotID int
	h := TokenAuth(resolver, slog.Default())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotID = middleware.GetUserID(r.Context())
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest("POST", "/mcp", nil)
	req.Header.Set("Authorization", "Bearer nutrits_pat_abc")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rr.Code)
	}
	if gotID != 99 {
		t.Fatalf("want user 99 injected, got %d", gotID)
	}
	if resolver.gotTok != "nutrits_pat_abc" {
		t.Fatalf("want token forwarded, got %q", resolver.gotTok)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/mcp/ -run TestTokenAuth`
Expected: FAIL to compile — `undefined: TokenAuth`.

- [ ] **Step 3: Write the implementation**

Create `server/internal/mcp/auth.go`:
```go
package mcp

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/mr_mattr/nutrits/server/internal/middleware"
)

// tokenResolver resolves a plaintext API token to a user ID.
type tokenResolver interface {
	ResolveToken(ctx context.Context, plaintext string) (int, error)
}

// TokenAuth returns middleware that authenticates a request via a Bearer API token and
// injects the resolved user ID into the request context. On a missing or invalid token it
// responds 401 and does not call the next handler.
func TokenAuth(tokens tokenResolver, logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			token := strings.TrimPrefix(authHeader, "Bearer ")
			if authHeader == "" || token == authHeader || token == "" {
				writeJSONError(w, http.StatusUnauthorized, "Bearer API token required")
				return
			}
			userID, err := tokens.ResolveToken(r.Context(), token)
			if err != nil {
				logger.Warn("MCP token auth failed", "error", err)
				writeJSONError(w, http.StatusUnauthorized, "Invalid API token")
				return
			}
			ctx := middleware.WithUserID(r.Context(), userID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	fmt.Fprintf(w, `{"error":%q}`, msg)
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/mcp/ -run TestTokenAuth`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/mcp/auth.go server/internal/mcp/auth_test.go
git commit -m "feat: add MCP Bearer-token auth middleware"
```

---

## Task 6: Assemble the MCP HTTP handler + end-to-end test

**Files:**
- Create: `server/internal/mcp/http.go`
- Create: `server/internal/mcp/http_test.go`

- [ ] **Step 1: Write the failing test**

Create `server/internal/mcp/http_test.go`. This drives the real Streamable-HTTP transport with the SDK client, asserting the tool persists via the fake and runs as the authenticated user:
```go
package mcp

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// bearerRoundTripper injects a fixed Bearer token on every outgoing request.
type bearerRoundTripper struct {
	token string
	base  http.RoundTripper
}

func (b *bearerRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return b.base.RoundTrip(r)
}

func bearerClient(token string) *http.Client {
	return &http.Client{Transport: &bearerRoundTripper{token: token, base: http.DefaultTransport}}
}

func TestEndToEnd_LogMealOverHTTP(t *testing.T) {
	fake := &fakeMealLogger{mealID: 7}
	handler := NewHTTPHandler(fake, &fakeResolver{userID: 3}, slog.Default())
	ts := httptest.NewServer(handler)
	defer ts.Close()

	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0.0.1"}, nil)
	transport := &mcp.StreamableClientTransport{
		Endpoint:             ts.URL,
		HTTPClient:           bearerClient("nutrits_pat_test"),
		DisableStandaloneSSE: true,
	}
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer session.Close()

	res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "log_meal",
		Arguments: validInput(),
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool returned error result: %+v", res.Content)
	}
	if !fake.called {
		t.Fatal("expected InsertCompleted to be called")
	}
	if fake.gotUserID != 3 {
		t.Fatalf("want meal logged as user 3, got %d", fake.gotUserID)
	}
	if fake.gotDescription != "oatmeal" {
		t.Fatalf("want description oatmeal, got %q", fake.gotDescription)
	}
}

func TestEndToEnd_Unauthorized(t *testing.T) {
	handler := NewHTTPHandler(&fakeMealLogger{}, &fakeResolver{}, slog.Default())
	ts := httptest.NewServer(handler)
	defer ts.Close()

	// No Authorization header -> the auth middleware should 401 before MCP.
	resp, err := http.Post(ts.URL, "application/json", nil)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("want 401, got %d", resp.StatusCode)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/mcp/ -run TestEndToEnd`
Expected: FAIL to compile — `undefined: NewHTTPHandler`.

- [ ] **Step 3: Write the implementation**

Create `server/internal/mcp/http.go`:
```go
package mcp

import (
	"log/slog"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// NewHTTPHandler returns the full MCP HTTP handler: Bearer-token auth wrapping a stateless
// Streamable-HTTP MCP server that exposes the log_meal tool. The same server instance is
// reused across requests; per-request identity flows through the request context.
func NewHTTPHandler(meals mealLogger, tokens tokenResolver, logger *slog.Logger) http.Handler {
	srv := NewServer(meals)
	streamable := mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return srv },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true},
	)
	return TokenAuth(tokens, logger)(streamable)
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/mcp/`
Expected: PASS (all tests in the package, including the end-to-end ones).

- [ ] **Step 5: Commit**

```bash
git add server/internal/mcp/http.go server/internal/mcp/http_test.go
git commit -m "feat: assemble MCP HTTP handler (auth + stateless streamable transport)"
```

---

## Task 7: Token-management HTTP handlers

**Files:**
- Create: `server/internal/handlers/tokens.go`
- Create: `server/internal/handlers/tokens_test.go`

- [ ] **Step 1: Write the failing test**

Create `server/internal/handlers/tokens_test.go`:
```go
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
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/handlers/ -run TestTokensHandler`
Expected: FAIL to compile — `undefined: NewTokensHandler`.

- [ ] **Step 3: Write the implementation**

Create `server/internal/handlers/tokens.go`:
```go
package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/mr_mattr/nutrits/server/internal/db"
	"github.com/mr_mattr/nutrits/server/internal/middleware"
)

const maxTokenNameLength = 100

// tokenManager is the subset of db.TokenStore these handlers depend on.
type tokenManager interface {
	CreateToken(ctx context.Context, userID int, name string) (string, error)
	ListTokens(ctx context.Context, userID int) ([]db.TokenInfo, error)
	RevokeToken(ctx context.Context, userID, id int) (bool, error)
}

// TokensHandler manages the per-user API tokens used to authenticate to the MCP server.
type TokensHandler struct {
	tokens tokenManager
}

// NewTokensHandler creates a new TokensHandler.
func NewTokensHandler(tokens tokenManager) *TokensHandler {
	return &TokensHandler{tokens: tokens}
}

type createTokenRequest struct {
	Name string `json:"name"`
}

// Create mints a new API token and returns the plaintext exactly once.
func (h *TokensHandler) Create(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	userID := middleware.GetUserID(ctx)

	var req createTokenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if len(req.Name) > maxTokenNameLength {
		Error(w, http.StatusBadRequest, "Token name too long")
		return
	}

	plaintext, err := h.tokens.CreateToken(ctx, userID, req.Name)
	if err != nil {
		logger.Error("Failed to create API token", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to create token")
		return
	}
	JSON(w, http.StatusCreated, map[string]string{"token": plaintext, "name": req.Name})
}

// List returns the caller's tokens (metadata only — never the secret).
func (h *TokensHandler) List(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	userID := middleware.GetUserID(ctx)

	tokens, err := h.tokens.ListTokens(ctx, userID)
	if err != nil {
		logger.Error("Failed to list API tokens", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to list tokens")
		return
	}
	JSON(w, http.StatusOK, tokens)
}

// Delete revokes one of the caller's tokens.
func (h *TokensHandler) Delete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	userID := middleware.GetUserID(ctx)

	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		Error(w, http.StatusBadRequest, "Invalid token id")
		return
	}
	found, err := h.tokens.RevokeToken(ctx, userID, id)
	if err != nil {
		logger.Error("Failed to revoke API token", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to revoke token")
		return
	}
	if !found {
		Error(w, http.StatusNotFound, "Token not found")
		return
	}
	JSON(w, http.StatusOK, map[string]string{"message": "Token revoked"})
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/handlers/ -run TestTokensHandler`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/handlers/tokens.go server/internal/handlers/tokens_test.go
git commit -m "feat: add JWT-protected API token management handlers"
```

---

## Task 8: Wire the new routes into the router

**Files:**
- Modify: `server/internal/handlers/router.go`

- [ ] **Step 1: Update `NewRouter` signature**

In `server/internal/handlers/router.go`, change the `NewRouter` parameter list to add the two new dependencies. Replace:
```go
	mealImageHandler *MealImageHandler,
) *Router {
```
with:
```go
	mealImageHandler *MealImageHandler,
	tokensHandler *TokensHandler,
	mcpHandler http.Handler,
) *Router {
```

- [ ] **Step 2: Register the new routes**

In the same function, immediately after this existing line:
```go
	mux.Handle("GET /meals/{id}/image-url", middleware.Auth(http.HandlerFunc(mealImageHandler.GetImageURL)))
```
add:
```go
	// API token management (JWT-protected; used to mint MCP credentials).
	mux.Handle("POST /user/api-tokens", middleware.Auth(http.HandlerFunc(tokensHandler.Create)))
	mux.Handle("GET /user/api-tokens", middleware.Auth(http.HandlerFunc(tokensHandler.List)))
	mux.Handle("DELETE /user/api-tokens/{id}", middleware.Auth(http.HandlerFunc(tokensHandler.Delete)))

	// MCP server. No method prefix so the SDK handler dispatches POST/GET itself;
	// authentication is handled inside mcpHandler via a Bearer API token (not JWT).
	mux.Handle("/mcp", mcpHandler)
```

- [ ] **Step 3: Verify it compiles (and that callers now fail)**

Run: `go build ./...`
Expected: FAIL — `handler.go` still calls `NewRouter` with the old argument count. This is expected and fixed in Task 9.

- [ ] **Step 4: Commit**

```bash
git add server/internal/handlers/router.go
git commit -m "feat: register /mcp and /user/api-tokens routes"
```

---

## Task 9: Wire dependencies in the application entrypoint

**Files:**
- Modify: `server/handler.go`

- [ ] **Step 1: Add the mcp import**

In `server/handler.go`, add to the internal-import group (alphabetical, after `internal/jobs`... before `internal/storage`):
```go
	"github.com/mr_mattr/nutrits/server/internal/mcp"
```

- [ ] **Step 2: Construct the new dependencies**

In `NewApp`, find:
```go
	mealsStore := db.NewMealsStore(app.database)
	usersStore := db.NewUsersStore(app.database)
```
and add immediately after:
```go
	tokenStore := db.NewTokenStore(app.database)
```

Then find the handler-construction block ending with:
```go
	mealImageHandler := handlers.NewMealImageHandler(mealsStore, s3Store)
```
and add immediately after:
```go
	tokensHandler := handlers.NewTokensHandler(tokenStore)
	mcpHandler := mcp.NewHTTPHandler(mealsStore, tokenStore, logger)
```

- [ ] **Step 3: Update the `NewRouter` call**

Replace:
```go
	app.router = handlers.NewRouter(logger, mealsHandler, chatHandler, authHandler, jobsHandler, goalsHandler, uploadsHandler, describeHandler, mealImageHandler)
```
with:
```go
	app.router = handlers.NewRouter(logger, mealsHandler, chatHandler, authHandler, jobsHandler, goalsHandler, uploadsHandler, describeHandler, mealImageHandler, tokensHandler, mcpHandler)
```

- [ ] **Step 4: Verify the whole module builds and all tests pass**

Run:
```bash
gofmt -l .
go vet ./...
go build ./...
go test ./...
```
Expected: `gofmt -l .` prints nothing; `go vet` clean; build succeeds; `go test ./...` passes (DB integration tests are excluded without the `integrationTest` tag).

- [ ] **Step 5: Commit**

```bash
git add server/handler.go
git commit -m "feat: wire MCP handler and token store into the app"
```

---

## Task 10: Infrastructure — API Gateway routes (separate `../infra` repo)

> This task is in the **infra repo**, not this one. Per CLAUDE.md, API Gateway routes must stay in sync with `internal/handlers/router.go`. The MCP server runs on the existing bedrock-processor Lambda, so **no new Lambda/IAM/VPC** is needed — only new API Gateway resources/methods that proxy to the existing Lambda. Apply with the botpile AWS profile (see memory: applying infra from this env).

- [ ] **Step 1: Add the API Gateway resources/methods**

In the infra repo `tf/modules/nutrits/main.tf`, following the existing pattern used for the other routes (e.g. `/meals`, `/user/goals`), add resources + methods that integrate with the bedrock-processor Lambda for:
- `POST /mcp` — and, because the MCP Streamable transport may also issue `GET`/`DELETE`, prefer an `ANY /mcp` method if the existing pattern supports it; otherwise add `POST`, `GET`, and `DELETE` methods on the `/mcp` resource. Include the `OPTIONS` CORS method consistent with the other routes.
- `POST /user/api-tokens`, `GET /user/api-tokens`, and `DELETE /user/api-tokens/{id}` (a child resource with an `{id}` path part), each integrating with the same Lambda, plus their `OPTIONS` CORS methods.

- [ ] **Step 2: Plan and apply staging**

Run (from `../infra/`, per its README/justfile):
```bash
just deploy-nutrits staging
```
Expected: Terraform plan shows only the new API Gateway resources/methods/deployment; apply succeeds.

- [ ] **Step 3: Apply the migration to the target environment**

The `api_tokens` migration (0006) must be applied to the environment's Aurora schema before the MCP endpoint is used. Use the existing migration deploy path:
```bash
# from this repo's scripts (staging schema), per scripts/deploy-migrate.sh
./scripts/deploy-migrate.sh staging
```
Expected: migration `0006_add_api_tokens` reported as applied.

- [ ] **Step 4: Smoke test**

Mint a token (using a valid login JWT) and call the MCP endpoint:
```bash
# 1) mint a token
curl -sX POST "$API_BASE/user/api-tokens" \
  -H "Authorization: Bearer $JWT" -H 'Content-Type: application/json' \
  -d '{"name":"smoke"}'
# 2) initialize an MCP session against /mcp with: Authorization: Bearer <token from step 1>
#    using an MCP client (e.g. Claude Desktop custom connector) and call log_meal.
```
Expected: step 1 returns a `nutrits_pat_...` token; a `log_meal` call returns a success result and the meal appears in `GET /meals` with `analysis: "Logged via MCP"` and `status: "completed"`.

- [ ] **Step 5: Commit the infra change (in the infra repo)**

```bash
git add tf/modules/nutrits/main.tf
git commit -m "feat: add API Gateway routes for /mcp and /user/api-tokens"
```

---

## Self-review notes

- **Spec coverage:** migration (Task 1) · `TokenStore` SHA-256 + create/resolve/list/revoke (Task 2) · `InsertCompleted` with `analysis='Logged via MCP'`, status completed, `raw_usda_data='[]'` (Task 3) · `log_meal` required/optional contract + `≥0` validation + `eaten_at` default + no-Bedrock invariant (Task 4) · Bearer-token 401 + user-id injection (Task 5) · stateless Streamable-HTTP assembly + end-to-end test (Task 6) · token-management endpoints (Task 7) · router `/mcp` + `/user/api-tokens` (Task 8) · app wiring (Task 9) · API Gateway + migration apply + smoke test (Task 10). No spec requirement is unaddressed.
- **No-Bedrock invariant:** enforced structurally — the `internal/mcp` package imports only `internal/middleware`, `models`, and the SDK; it never references `internal/async` or any `bedrock*` client. The end-to-end test (Task 6) confirms a tool call persists via `InsertCompleted` with no analysis path.
- **Type consistency:** `mealLogger.InsertCompleted` (Task 4) matches `MealsStore.InsertCompleted` (Task 3) exactly; `tokenResolver.ResolveToken` / `tokenManager` (Tasks 5, 7) match `TokenStore` method signatures (Task 2); `NewHTTPHandler(meals, tokens, logger)` (Task 6) matches the `handler.go` call (Task 9); `NewRouter` added params match the call site.
