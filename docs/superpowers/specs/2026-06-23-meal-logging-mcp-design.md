# Meal-logging MCP server — design

**Date:** 2026-06-23
**Status:** Approved (brainstorming) — pending implementation plan

## Problem

Today a user can only get a meal into their history by going through `POST /analyze-meal`,
which inserts a `pending` row and hands the description to a Bedrock inline agent for
nutritional analysis. There is no way for an external Model Context Protocol (MCP) client
(e.g. Claude) to log a meal whose nutrition the client already knows.

We want an MCP server that accepts a meal **description plus its nutrients** and saves the
entry directly. Critically, **a description submitted via MCP must never be analyzed or
processed by the app** — it is stored verbatim and the client-supplied nutrients are trusted.

## Goals

- Expose a remote MCP server, hosted in AWS, with a single `log_meal` tool.
- Persist the meal directly as `status='completed'`, bypassing Bedrock and the async path.
- Authenticate the calling user with a long-lived API token.
- Keep the new infrastructure footprint minimal.

## Non-goals (YAGNI)

- Token-management UI (tokens are minted via an authenticated HTTP endpoint with curl).
- Reading, listing, editing, or deleting meals via MCP (only `log_meal`).
- OAuth 2.1 / dynamic client registration / multi-user sharing.
- Any analysis, enrichment, or validation of the description's *content*.

## Key decisions (from brainstorming)

| Decision | Choice |
|---|---|
| Hosting model | Remote HTTP MCP hosted in AWS, reaching Aurora directly |
| Server placement | New `POST /mcp` route inside the **existing** bedrock-processor Lambda (no new Lambda) |
| Transport | Official Go SDK (`github.com/modelcontextprotocol/go-sdk`), Streamable HTTP, **stateless** mode |
| Auth | Long-lived per-user API token (Bearer), SHA-256 hashed at rest |
| Tool fields | All 15 nutrients **required (present), value ≥ 0**; `description` required; `eaten_at` optional |
| SQL style | Positional `$1…` (consistent with existing `meals.go`; `lib/pq` has no named-arg support) |

## Architecture

```
Claude (MCP client)
      │  HTTPS  POST /mcp   Authorization: Bearer nutrits_pat_xxx
      ▼
API Gateway (existing REST API)
      ▼
bedrock-processor Lambda (existing binary)
  router.go:  Handle("/mcp", mcpTokenAuth(mcpHandler))
      │  1. mcpTokenAuth: extract Bearer → TokenStore.ResolveToken → user_id (401 if bad)
      │  2. MCP SDK routes tools/call → log_meal handler
      │  3. validate → MealsStore.InsertCompleted (status=completed)
      ▼
Aurora Postgres  (meals row, status='completed', no Bedrock)
```

**Core invariant:** the `log_meal` path issues no async `MealProcessEvent` and never calls
`bedrockagentruntime`. The description is written to the `description` column unchanged.

## Components

### 1. Migration `0006_add_api_tokens.sql`

```sql
CREATE TABLE api_tokens (
    id           SERIAL PRIMARY KEY,
    user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash   TEXT NOT NULL UNIQUE,
    name         TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ,
    revoked_at   TIMESTAMPTZ
);
CREATE INDEX idx_api_tokens_user_id ON api_tokens(user_id);
```

Applied to Aurora via `cmd/migrate`. Respects `DB_SCHEMA` like the other migrations.

### 2. `internal/db/tokens.go` — `TokenStore`

- `CreateToken(ctx, userID int, name string) (plaintext string, err error)`
  - Generates `nutrits_pat_` + 32 cryptographically-random bytes (base64url).
  - Stores **SHA-256** hash of the plaintext. (SHA-256, not bcrypt: tokens are
    high-entropy secrets and must be looked up by hash via the unique index — bcrypt
    can't be queried by hash. A constant-time compare is unnecessary because lookup is
    by the hash itself.)
  - Returns the plaintext **once**; it is never recoverable afterward.
- `ResolveToken(ctx, plaintext string) (userID int, err error)`
  - Hashes input, selects the row where `token_hash = $1 AND revoked_at IS NULL`.
  - On hit, updates `last_used_at = now()` and returns `user_id`.
  - On miss, returns a sentinel `ErrInvalidToken`.
- `RevokeToken(ctx, userID, id int) error` — sets `revoked_at = now()` where the row
  belongs to `userID` (ownership-scoped).
- `ListTokens(ctx, userID int) ([]TokenInfo, error)` — returns id, name, created_at,
  last_used_at, revoked_at. **Never** returns the hash or plaintext.

### 3. Token issuance endpoints (JWT-protected, reuse `middleware.Auth`)

Added to `router.go`:

- `POST /user/api-tokens` — body `{ "name": "..." }`; mints a token, returns
  `{ "token": "nutrits_pat_...", "id": N, "name": "..." }` **once**.
- `GET /user/api-tokens` — lists the caller's tokens (metadata only).
- `DELETE /user/api-tokens/{id}` — revokes one of the caller's tokens.

A new `internal/handlers/tokens.go` `TokensHandler` wraps `TokenStore`. The user obtains
their login JWT from the existing UI/`POST /login` and calls these with curl. No UI.

### 4. `internal/db/meals.go` — `MealsStore.InsertCompleted`

```go
func (s *MealsStore) InsertCompleted(
    ctx context.Context,
    userID int,
    correlationID, description string,
    eatenAt time.Time,
    n models.NutritionalData,
) (int, error)
```

Single `INSERT` with positional args, `status='completed'`, all 15 nutrient columns set
from `n`, `analysis='Logged via MCP'`, `raw_usda_data='[]'::jsonb`, `error_message=NULL`.
Returns the new meal id. No status state machine, no second update.

### 5. `internal/mcp` — the MCP server

- Builds an `mcp.Server` from the official Go SDK and registers one tool, `log_meal`.
- **Input struct uses plain `float64`** for all 15 nutrient fields. The SDK infers the JSON
  schema from the struct and validates input *before* the handler runs: a plain field
  (no `,omitempty`) is inferred as **required**, so a missing nutrient is auto-rejected by
  schema validation — no pointers needed to detect absence. `description` is a `string`;
  `eaten_at` is an optional `*string` with `,omitempty` (so it is inferred as optional).
- Tool handler:
  1. Reads `user_id` from context (injected by the auth middleware).
  2. Validates: `description` non-empty and ≤ 2000; every nutrient `>= 0` (presence is
     already guaranteed by schema validation); `eaten_at` parses as RFC3339 (default
     `time.Now()` if absent).
  3. Calls `MealsStore.InsertCompleted`.
  4. Returns a tool result: human text (`"Logged: <desc> — <calories> kcal"`) plus
     structured content `{ "meal_id": N, "status": "completed" }`.
- Exposed via the SDK's stateless Streamable-HTTP handler (an `http.Handler`).

### 6. `mcpTokenAuth` middleware + router wiring

- `mcpTokenAuth(next http.Handler) http.Handler`: extracts `Authorization: Bearer <token>`,
  calls `TokenStore.ResolveToken`, and on success injects `user_id` into the request context
  (reusing `middleware.WithUserID`). On missing/invalid token responds `401`.
- `router.go`: `mux.Handle("/mcp", mcpTokenAuth(mcpHandler))` — registered **without** a
  method prefix so the SDK handler dispatches POST (and any protocol GET) itself.

## Data flow — `log_meal`

1. MCP client sends a `tools/call` for `log_meal` with the Bearer token.
2. `mcpTokenAuth` resolves the token → `user_id` (401 if invalid); `last_used_at` bumped.
3. SDK routes to the `log_meal` handler with typed args.
4. Handler validates fields (presence, non-negativity, length, `eaten_at` parse).
5. `InsertCompleted` writes one `completed` row.
6. Handler returns text + structured `{meal_id, status}`.
7. The meal appears in `GET /meals` immediately; its `analysis` reads `"Logged via MCP"`,
   distinguishing it from Bedrock-analyzed meals.

## Error handling

| Condition | Result |
|---|---|
| Missing / malformed / revoked token | HTTP `401` (before MCP dispatch) |
| Validation failure (missing field, negative, bad date, long description) | MCP tool result with `isError: true` and a specific message |
| DB failure | MCP tool result `isError: true`, generic message; details logged via `slog` |
| Any path | **No** async event emitted, **no** Bedrock call |

## Testing

- **Unit**
  - `TokenStore`: create → resolve round-trips to the right `user_id`; revoked tokens fail
    to resolve; list never leaks secrets.
  - `MealsStore.InsertCompleted`: row has `status='completed'`, correct nutrient columns,
    `analysis='Logged via MCP'`.
  - `log_meal` validation: table-driven — missing nutrient, negative value, empty/over-long
    description, missing vs zero (pointer) handling, default `eaten_at`.
  - `mcpTokenAuth`: 401 on missing/invalid/revoked; success injects `user_id`.
- **Integration** (`-tags integrationTest`)
  - Full MCP `tools/call` over HTTP → `200`, a `completed` row in the DB, **and assert no
    async/Bedrock event was emitted** (the core invariant).

## Infrastructure (sibling `infra` repo)

- Add an API Gateway resource/method for `/mcp` in `tf/modules/nutrits/main.tf`, kept in
  sync with `router.go` (per CLAUDE.md). The `/user/api-tokens` routes likewise need
  matching API Gateway entries.
- **No** new Lambda, IAM role, or VPC config — the existing bedrock-processor Lambda already
  has Aurora access and runs the router.
- New dependency: `github.com/modelcontextprotocol/go-sdk` (Go 1.26 satisfies its minimum).

## Open items for the implementation plan

- Confirm the exact API Gateway method wiring for a non-method-prefixed `/mcp` route
  (REST API needs an explicit method; likely `ANY /mcp`).
- Pin the MCP Go SDK version and confirm its stateless Streamable-HTTP handler signature.
