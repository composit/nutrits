# MCP OAuth Authorization Server Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make nutrits a self-hosted OAuth 2.1 Authorization Server so claude.ai can add the MCP server (`/mcp`) as a native custom connector, replacing the static personal-access-token auth entirely.

**Architecture:** A new `internal/oauth` Go package on the existing main Lambda, co-located with `/mcp`. Durable records (clients, grants) live in Postgres (migration `0009`); ephemeral authorization codes live in a TTL'd DynamoDB table, mirroring the existing `webauthn` session store. The `/mcp` auth middleware changes from static-PAT resolution to OAuth-bearer validation. The static-PAT system (handlers, store, table, UI) is removed.

**Tech Stack:** Go 1.26, `net/http` handlers, `lib/pq` Postgres, `aws-sdk-go-v2/service/dynamodb`, `golang.org/x/crypto/bcrypt` (existing), SHA-256 token hashing (existing pattern).

**Spec:** `docs/superpowers/specs/2026-08-27-mcp-oauth-authorization-server-design.md`

---

## Conventions for every task

- Every Go function takes `ctx context.Context` as its first parameter and threads it through. Every returned `error` is checked.
- SQL uses **positional** `$1, $2` placeholders. The parent CLAUDE.md prefers named arguments, but the `lib/pq` driver does not support `sql.Named`; all existing queries are positional. Match them.
- Tokens are opaque high-entropy secrets, stored as hex SHA-256 hashes (identical to the retired `db.TokenStore`). Prefixes: access `nutrits_at_`, refresh `nutrits_rt_`, client secret `nutrits_cs_`.
- Run backend commands from `server/`. Tests: `go test ./...`. Build: `go build .`.
- Commit after each task with the message shown.

## File structure (what gets created / modified / deleted)

**Created:**
- `server/migrations/0009_add_oauth.sql` — oauth_clients + oauth_grants tables; drop api_tokens.
- `server/internal/oauth/pkce.go` — S256 verification (pure).
- `server/internal/oauth/tokens.go` — token generation + hashing helpers (pure).
- `server/internal/oauth/types.go` — `Client`, `AuthCode`, `Grant`, config.
- `server/internal/oauth/clientstore.go` — Postgres client persistence.
- `server/internal/oauth/grantstore.go` — Postgres grant persistence.
- `server/internal/oauth/codestore.go` — DynamoDB authorization-code store (TTL, single-use).
- `server/internal/oauth/metadata.go` — the two discovery handlers.
- `server/internal/oauth/register.go` — dynamic client registration handler.
- `server/internal/oauth/authorize.go` — GET/POST authorize handlers.
- `server/internal/oauth/consent.html.go` — the server-rendered login/consent template (Go string constant + render func).
- `server/internal/oauth/token.go` — token endpoint (code exchange + refresh).
- `server/internal/oauth/bearer.go` — `/mcp` bearer-auth middleware + 401 challenge.
- `server/internal/oauth/server.go` — `Server` struct wiring the stores + config, exposing `http.Handler`s.
- `server/internal/oauth/*_test.go` — unit tests per file.
- `server/internal/oauth/integration_test.go` — end-to-end flow (`//go:build integrationTest`).

**Modified:**
- `server/handler.go` — construct the oauth stores/server; swap `mcp.NewHTTPHandler`'s auth; pass oauth handler to router; drop `tokensHandler`.
- `server/internal/handlers/router.go` — register oauth + well-known routes; remove `/user/api-tokens` routes; drop `tokensHandler` param.
- `server/internal/mcp/http.go` — accept an injected auth middleware instead of building `TokenAuth`.
- `server/handler.go` config validation block — require `OAUTH_ISSUER`.

**Deleted:**
- `server/internal/mcp/auth.go` + `auth_test.go` (static `TokenAuth`).
- `server/internal/handlers/tokens.go` + `tokens_test.go`.
- `server/internal/db/tokens.go` + `tokens_test.go`.
- `ui/` token-management component(s) + API calls (Task 15).

**Infra repo (`~/repos/infra`):** Task 16 enumerates the Terraform changes; they are applied separately, not in this repo.

---

## Task 1: Postgres migration for OAuth tables

**Files:**
- Create: `server/migrations/0009_add_oauth.sql`

- [ ] **Step 1: Write the migration**

```sql
-- Migration: 0009_add_oauth
-- Description: Self-hosted OAuth 2.1 authorization server. oauth_clients holds
-- dynamically-registered clients; oauth_grants holds issued access/refresh tokens
-- (stored as SHA-256 hashes). Removes the retired static personal-access-token table.

CREATE TABLE IF NOT EXISTS oauth_clients (
    client_id                  TEXT PRIMARY KEY,
    client_secret_hash         TEXT,                 -- NULL for public (PKCE-only) clients
    client_name                TEXT NOT NULL DEFAULT '',
    redirect_uris              TEXT[] NOT NULL,
    grant_types                TEXT[] NOT NULL DEFAULT ARRAY['authorization_code','refresh_token'],
    token_endpoint_auth_method TEXT NOT NULL DEFAULT 'none',
    created_at                 TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS oauth_grants (
    id                  SERIAL PRIMARY KEY,
    user_id             INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    client_id           TEXT NOT NULL REFERENCES oauth_clients(client_id) ON DELETE CASCADE,
    access_token_hash   TEXT NOT NULL UNIQUE,
    refresh_token_hash  TEXT UNIQUE,
    scope               TEXT NOT NULL DEFAULT '',
    access_expires_at   TIMESTAMPTZ NOT NULL,
    refresh_expires_at  TIMESTAMPTZ,
    revoked_at          TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at        TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_oauth_grants_user_id ON oauth_grants (user_id);

DROP TABLE IF EXISTS api_tokens;
```

- [ ] **Step 2: Verify the migration parses (dry run against local DB if available)**

Run: `cd server && go run ./cmd/migrate -dry-run` (requires DB env vars; if no DB is reachable in this environment, skip and rely on CI — note that in the commit).
Expected: lists `0009_add_oauth` as pending, no SQL parse error.

- [ ] **Step 3: Commit**

```bash
git add server/migrations/0009_add_oauth.sql
git commit -m "feat(oauth): migration for oauth_clients/oauth_grants, drop api_tokens"
```

---

## Task 2: PKCE S256 verification (pure)

**Files:**
- Create: `server/internal/oauth/pkce.go`
- Test: `server/internal/oauth/pkce_test.go`

- [ ] **Step 1: Write the failing test**

```go
package oauth

import (
	"crypto/sha256"
	"encoding/base64"
	"testing"
)

func challengeFor(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func TestVerifyS256(t *testing.T) {
	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	if !VerifyS256(verifier, challengeFor(verifier)) {
		t.Fatal("expected matching verifier/challenge to verify")
	}
	if VerifyS256(verifier, challengeFor("different")) {
		t.Fatal("expected mismatched challenge to fail")
	}
	if VerifyS256("", "") {
		t.Fatal("expected empty verifier to fail")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd server && go test ./internal/oauth/ -run TestVerifyS256 -v`
Expected: FAIL — `undefined: VerifyS256`.

- [ ] **Step 3: Write the implementation**

```go
// Package oauth implements a self-hosted OAuth 2.1 authorization server used to
// authenticate MCP clients (e.g. claude.ai) to the /mcp endpoint.
package oauth

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
)

// VerifyS256 reports whether codeVerifier hashes to codeChallenge under the PKCE
// S256 method (RFC 7636): BASE64URL(SHA256(verifier)) == challenge. Empty inputs
// never verify. Comparison is constant-time.
func VerifyS256(codeVerifier, codeChallenge string) bool {
	if codeVerifier == "" || codeChallenge == "" {
		return false
	}
	sum := sha256.Sum256([]byte(codeVerifier))
	expected := base64.RawURLEncoding.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(expected), []byte(codeChallenge)) == 1
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd server && go test ./internal/oauth/ -run TestVerifyS256 -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/oauth/pkce.go server/internal/oauth/pkce_test.go
git commit -m "feat(oauth): PKCE S256 verification"
```

---

## Task 3: Token generation + hashing helpers (pure)

**Files:**
- Create: `server/internal/oauth/tokens.go`
- Test: `server/internal/oauth/tokens_test.go`

- [ ] **Step 1: Write the failing test**

```go
package oauth

import (
	"strings"
	"testing"
)

func TestNewSecretAndHash(t *testing.T) {
	tok, err := newSecret("nutrits_at_")
	if err != nil {
		t.Fatalf("newSecret: %v", err)
	}
	if !strings.HasPrefix(tok, "nutrits_at_") {
		t.Fatalf("missing prefix: %q", tok)
	}
	tok2, _ := newSecret("nutrits_at_")
	if tok == tok2 {
		t.Fatal("expected unique tokens")
	}
	h := hashSecret(tok)
	if h == tok || len(h) != 64 {
		t.Fatalf("expected 64-char hex hash distinct from token, got %q", h)
	}
	if hashSecret(tok) != h {
		t.Fatal("hash must be deterministic")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd server && go test ./internal/oauth/ -run TestNewSecretAndHash -v`
Expected: FAIL — `undefined: newSecret`.

- [ ] **Step 3: Write the implementation**

```go
package oauth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
)

// newSecret returns a high-entropy URL-safe secret with the given prefix.
func newSecret(prefix string) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate secret: %w", err)
	}
	return prefix + base64.RawURLEncoding.EncodeToString(raw), nil
}

// hashSecret returns the hex-encoded SHA-256 of a secret, for storage/lookup.
func hashSecret(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(sum[:])
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd server && go test ./internal/oauth/ -run TestNewSecretAndHash -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/oauth/tokens.go server/internal/oauth/tokens_test.go
git commit -m "feat(oauth): token generation and hashing helpers"
```

---

## Task 4: Core types and server config

**Files:**
- Create: `server/internal/oauth/types.go`
- Test: none (pure data + a trivial constructor tested via Task 5+).

- [ ] **Step 1: Write the types**

```go
package oauth

import "time"

// Scope is the single scope this AS issues, covering the log_meal tool.
const Scope = "meals:write"

const (
	accessTokenTTL  = time.Hour
	refreshTokenTTL = 30 * 24 * time.Hour
	authCodeTTL     = 60 * time.Second
)

// Client is a registered OAuth client (dynamically registered by claude.ai).
type Client struct {
	ID                      string
	SecretHash              string // empty for public clients
	Name                    string
	RedirectURIs            []string
	GrantTypes              []string
	TokenEndpointAuthMethod string
	CreatedAt               time.Time
}

// IsConfidential reports whether the client was issued a secret.
func (c Client) IsConfidential() bool { return c.SecretHash != "" }

// AllowsRedirect reports whether uri exactly matches a registered redirect URI.
func (c Client) AllowsRedirect(uri string) bool {
	for _, r := range c.RedirectURIs {
		if r == uri {
			return true
		}
	}
	return false
}

// AuthCode is the short-lived authorization-code record (stored in DynamoDB).
type AuthCode struct {
	ClientID            string `json:"client_id"`
	UserID              int    `json:"user_id"`
	RedirectURI         string `json:"redirect_uri"`
	CodeChallenge       string `json:"code_challenge"`
	CodeChallengeMethod string `json:"code_challenge_method"`
	Scope               string `json:"scope"`
}

// IssuedTokens is the result of minting a grant.
type IssuedTokens struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int // seconds
	Scope        string
}
```

- [ ] **Step 2: Build to verify it compiles**

Run: `cd server && go build ./internal/oauth/`
Expected: success (no other files reference these yet — a bare package with unused consts is fine because consts/types don't trigger "unused"). If the build complains about an unused import, none is imported here, so it passes.

- [ ] **Step 3: Commit**

```bash
git add server/internal/oauth/types.go
git commit -m "feat(oauth): core types, scope, and TTL constants"
```

---

## Task 5: Postgres client store

**Files:**
- Create: `server/internal/oauth/clientstore.go`
- Test: `server/internal/oauth/clientstore_test.go` (`//go:build integrationTest` — needs a DB)

**Note on tests:** Store tests that need Postgres are tagged `integrationTest` (run with `-tags integrationTest`, per repo convention). Pure-logic tests stay untagged.

- [ ] **Step 1: Write the failing integration test**

```go
//go:build integrationTest

package oauth

import (
	"context"
	"testing"
)

func TestClientStoreRoundTrip(t *testing.T) {
	ctx := context.Background()
	dbc := newTestDB(t) // helper defined in Task 5 step 3
	store := NewClientStore(dbc)

	c := Client{
		ID:                      "client-abc",
		SecretHash:              hashSecret("nutrits_cs_secret"),
		Name:                    "Claude",
		RedirectURIs:            []string{"https://claude.ai/api/mcp/auth_callback"},
		GrantTypes:              []string{"authorization_code", "refresh_token"},
		TokenEndpointAuthMethod: "client_secret_post",
	}
	if err := store.Create(ctx, c); err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, err := store.Get(ctx, "client-abc")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "Claude" || !got.AllowsRedirect("https://claude.ai/api/mcp/auth_callback") {
		t.Fatalf("unexpected client: %+v", got)
	}
	if _, err := store.Get(ctx, "missing"); err != ErrClientNotFound {
		t.Fatalf("expected ErrClientNotFound, got %v", err)
	}
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `cd server && go test -tags integrationTest ./internal/oauth/ -run TestClientStoreRoundTrip -v`
Expected: FAIL — `undefined: NewClientStore` / `undefined: newTestDB`.

- [ ] **Step 3: Write the implementation + the shared test DB helper**

`clientstore.go`:

```go
package oauth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/lib/pq"
)

// ErrClientNotFound is returned when a client_id does not exist.
var ErrClientNotFound = errors.New("oauth client not found")

// ClientStore persists dynamically-registered OAuth clients in Postgres.
type ClientStore struct{ db *sql.DB }

// NewClientStore creates a ClientStore.
func NewClientStore(db *sql.DB) *ClientStore { return &ClientStore{db: db} }

// Create inserts a client.
func (s *ClientStore) Create(ctx context.Context, c Client) error {
	var secret any
	if c.SecretHash != "" {
		secret = c.SecretHash
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO oauth_clients
			(client_id, client_secret_hash, client_name, redirect_uris, grant_types, token_endpoint_auth_method)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		c.ID, secret, c.Name, pq.Array(c.RedirectURIs), pq.Array(c.GrantTypes), c.TokenEndpointAuthMethod)
	if err != nil {
		return fmt.Errorf("insert oauth client: %w", err)
	}
	return nil
}

// Get loads a client by id, returning ErrClientNotFound if absent.
func (s *ClientStore) Get(ctx context.Context, id string) (Client, error) {
	var c Client
	var secret sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT client_id, client_secret_hash, client_name, redirect_uris,
		       grant_types, token_endpoint_auth_method, created_at
		FROM oauth_clients WHERE client_id = $1`, id).
		Scan(&c.ID, &secret, &c.Name, pq.Array(&c.RedirectURIs),
			pq.Array(&c.GrantTypes), &c.TokenEndpointAuthMethod, &c.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Client{}, ErrClientNotFound
	}
	if err != nil {
		return Client{}, fmt.Errorf("get oauth client: %w", err)
	}
	c.SecretHash = secret.String
	return c, nil
}
```

`dbtest_test.go` (shared helper, `//go:build integrationTest`):

```go
//go:build integrationTest

package oauth

import (
	"database/sql"
	"os"
	"testing"

	_ "github.com/lib/pq"
)

// newTestDB opens the integration-test database from TEST_DATABASE_URL and
// fails the test if it is unset or unreachable. Migrations 0001..0009 must be
// applied to it beforehand (CI applies them; locally run `go run ./cmd/migrate`).
func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	dbc, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	if err := dbc.Ping(); err != nil {
		t.Fatalf("ping test db: %v", err)
	}
	t.Cleanup(func() { _ = dbc.Close() })
	return dbc
}
```

- [ ] **Step 4: Run to verify it passes**

Run: `cd server && go test -tags integrationTest ./internal/oauth/ -run TestClientStoreRoundTrip -v`
Expected: PASS (or SKIP if `TEST_DATABASE_URL` unset — acceptable in this environment; CI has a DB).

- [ ] **Step 5: Commit**

```bash
git add server/internal/oauth/clientstore.go server/internal/oauth/clientstore_test.go server/internal/oauth/dbtest_test.go
git commit -m "feat(oauth): Postgres client store"
```

---

## Task 6: Postgres grant store (issue / resolve access / rotate refresh)

**Files:**
- Create: `server/internal/oauth/grantstore.go`
- Test: `server/internal/oauth/grantstore_test.go` (`//go:build integrationTest`)

- [ ] **Step 1: Write the failing integration test**

```go
//go:build integrationTest

package oauth

import (
	"context"
	"testing"
	"time"
)

func TestGrantStore(t *testing.T) {
	ctx := context.Background()
	dbc := newTestDB(t)
	// A user and client must exist for FK constraints.
	userID := seedUser(t, dbc)       // helper in Task 6 step 3
	seedClient(t, dbc, "grant-cli")  // helper in Task 6 step 3
	store := NewGrantStore(dbc)

	access, _ := newSecret("nutrits_at_")
	refresh, _ := newSecret("nutrits_rt_")
	err := store.Create(ctx, GrantInput{
		UserID: userID, ClientID: "grant-cli", Scope: Scope,
		AccessTokenHash: hashSecret(access), RefreshTokenHash: hashSecret(refresh),
		AccessExpiresAt: time.Now().Add(time.Hour), RefreshExpiresAt: time.Now().Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	uid, err := store.ResolveAccess(ctx, hashSecret(access))
	if err != nil || uid != userID {
		t.Fatalf("ResolveAccess = %d, %v; want %d", uid, err, userID)
	}
	if _, err := store.ResolveAccess(ctx, hashSecret("bogus")); err != ErrGrantNotFound {
		t.Fatalf("expected ErrGrantNotFound, got %v", err)
	}

	g, err := store.TakeRefresh(ctx, hashSecret(refresh))
	if err != nil || g.UserID != userID {
		t.Fatalf("TakeRefresh = %+v, %v", g, err)
	}
	// refresh is single-use: second take fails.
	if _, err := store.TakeRefresh(ctx, hashSecret(refresh)); err != ErrGrantNotFound {
		t.Fatalf("expected refresh single-use, got %v", err)
	}
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `cd server && go test -tags integrationTest ./internal/oauth/ -run TestGrantStore -v`
Expected: FAIL — undefined `NewGrantStore`, `GrantInput`, `seedUser`, `seedClient`.

- [ ] **Step 3: Write the implementation + seed helpers**

`grantstore.go`:

```go
package oauth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrGrantNotFound is returned when a token hash does not resolve to a live grant.
var ErrGrantNotFound = errors.New("oauth grant not found")

// GrantInput is the data needed to persist a newly-issued grant.
type GrantInput struct {
	UserID           int
	ClientID         string
	Scope            string
	AccessTokenHash  string
	RefreshTokenHash string
	AccessExpiresAt  time.Time
	RefreshExpiresAt time.Time
}

// Grant is a stored grant row (subset used by callers).
type Grant struct {
	ID       int
	UserID   int
	ClientID string
	Scope    string
}

// GrantStore persists issued access/refresh tokens in Postgres.
type GrantStore struct{ db *sql.DB }

// NewGrantStore creates a GrantStore.
func NewGrantStore(db *sql.DB) *GrantStore { return &GrantStore{db: db} }

// Create inserts a grant.
func (s *GrantStore) Create(ctx context.Context, in GrantInput) error {
	var refreshHash, refreshExp any
	if in.RefreshTokenHash != "" {
		refreshHash = in.RefreshTokenHash
		refreshExp = in.RefreshExpiresAt
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO oauth_grants
			(user_id, client_id, access_token_hash, refresh_token_hash,
			 scope, access_expires_at, refresh_expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		in.UserID, in.ClientID, in.AccessTokenHash, refreshHash,
		in.Scope, in.AccessExpiresAt, refreshExp)
	if err != nil {
		return fmt.Errorf("insert oauth grant: %w", err)
	}
	return nil
}

// ResolveAccess returns the user id for a valid, unexpired, unrevoked access token
// hash and bumps last_used_at. Returns ErrGrantNotFound otherwise.
func (s *GrantStore) ResolveAccess(ctx context.Context, accessHash string) (int, error) {
	var userID int
	err := s.db.QueryRowContext(ctx, `
		UPDATE oauth_grants SET last_used_at = now()
		WHERE access_token_hash = $1 AND revoked_at IS NULL AND access_expires_at > now()
		RETURNING user_id`, accessHash).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrGrantNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("resolve access token: %w", err)
	}
	return userID, nil
}

// TakeRefresh atomically consumes (revokes) a valid refresh token and returns its
// grant, so the caller can mint a rotated grant. Returns ErrGrantNotFound if the
// refresh token is unknown, expired, revoked, or already used.
func (s *GrantStore) TakeRefresh(ctx context.Context, refreshHash string) (Grant, error) {
	var g Grant
	err := s.db.QueryRowContext(ctx, `
		UPDATE oauth_grants SET revoked_at = now()
		WHERE refresh_token_hash = $1 AND revoked_at IS NULL AND refresh_expires_at > now()
		RETURNING id, user_id, client_id, scope`, refreshHash).
		Scan(&g.ID, &g.UserID, &g.ClientID, &g.Scope)
	if errors.Is(err, sql.ErrNoRows) {
		return Grant{}, ErrGrantNotFound
	}
	if err != nil {
		return Grant{}, fmt.Errorf("take refresh token: %w", err)
	}
	return g, nil
}
```

`seed_test.go` (`//go:build integrationTest`):

```go
//go:build integrationTest

package oauth

import (
	"database/sql"
	"testing"

	"github.com/lib/pq"
)

func seedUser(t *testing.T, dbc *sql.DB) int {
	t.Helper()
	var id int
	err := dbc.QueryRow(`
		INSERT INTO users (email, password_hash, first_name, last_name)
		VALUES ($1, $2, 'T', 'U') RETURNING id`,
		"oauth-test-"+randSuffix(t)+"@example.com", "x").Scan(&id)
	if err != nil {
		t.Fatalf("seed user: %v", err)
	}
	return id
}

func seedClient(t *testing.T, dbc *sql.DB, id string) {
	t.Helper()
	_, err := dbc.Exec(`
		INSERT INTO oauth_clients (client_id, redirect_uris, grant_types, token_endpoint_auth_method)
		VALUES ($1, $2, $3, 'none')`,
		id, pq.Array([]string{"https://example.com/cb"}),
		pq.Array([]string{"authorization_code", "refresh_token"}))
	if err != nil {
		t.Fatalf("seed client: %v", err)
	}
}

func randSuffix(t *testing.T) string {
	t.Helper()
	s, err := newSecret("")
	if err != nil {
		t.Fatalf("randSuffix: %v", err)
	}
	return s[:12]
}
```

> Note: adjust the `users` insert columns if the real schema differs (check `migrations/0001_initial_schema.sql` for exact NOT NULL columns before running).

- [ ] **Step 4: Run to verify it passes**

Run: `cd server && go test -tags integrationTest ./internal/oauth/ -run TestGrantStore -v`
Expected: PASS (or SKIP without `TEST_DATABASE_URL`).

- [ ] **Step 5: Commit**

```bash
git add server/internal/oauth/grantstore.go server/internal/oauth/grantstore_test.go server/internal/oauth/seed_test.go
git commit -m "feat(oauth): Postgres grant store with refresh rotation"
```

---

## Task 7: DynamoDB authorization-code store (TTL, single-use)

**Files:**
- Create: `server/internal/oauth/codestore.go`
- Test: `server/internal/oauth/codestore_test.go` (unit test of the marshal/expiry helpers; the DynamoDB round-trip is covered by the integration test in Task 14)

This mirrors `internal/webauthn/dynamo.go` (`Put` with TTL; `Take` = `DeleteItem` + `ReturnValueAllOld` + defensive expiry check).

- [ ] **Step 1: Write the failing test (pure expiry helper)**

```go
package oauth

import "testing"

func TestCodeExpired(t *testing.T) {
	if codeExpired("not-a-number") {
		t.Fatal("unparseable ttl should be treated as not-expired")
	}
	if !codeExpired("1") { // unix epoch 1 is far in the past
		t.Fatal("past ttl should be expired")
	}
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `cd server && go test ./internal/oauth/ -run TestCodeExpired -v`
Expected: FAIL — `undefined: codeExpired`.

- [ ] **Step 3: Write the implementation**

```go
package oauth

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// CodeStore stores single-use authorization codes in DynamoDB with a TTL.
type CodeStore struct {
	client    *dynamodb.Client
	tableName string
	nowUnix   func() int64 // injectable for tests
}

// NewCodeStore creates a CodeStore. Table name comes from OAUTH_CODES_TABLE
// (default "nutrits-oauth-codes").
func NewCodeStore(client *dynamodb.Client) *CodeStore {
	table := os.Getenv("OAUTH_CODES_TABLE")
	if table == "" {
		table = "nutrits-oauth-codes"
	}
	return &CodeStore{client: client, tableName: table, nowUnix: func() int64 { return time.Now().Unix() }}
}

// Put stores the code (keyed by its hash) with a TTL of authCodeTTL.
func (s *CodeStore) Put(ctx context.Context, codeHash string, code AuthCode) error {
	data, err := json.Marshal(code)
	if err != nil {
		return fmt.Errorf("encode auth code: %w", err)
	}
	_, err = s.client.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(s.tableName),
		Item: map[string]types.AttributeValue{
			"code_hash":  &types.AttributeValueMemberS{Value: codeHash},
			"data":       &types.AttributeValueMemberS{Value: string(data)},
			"expires_at": &types.AttributeValueMemberN{Value: strconv.FormatInt(s.nowUnix()+int64(authCodeTTL.Seconds()), 10)},
		},
	})
	if err != nil {
		return fmt.Errorf("put auth code: %w", err)
	}
	return nil
}

// Take atomically deletes and returns the code (single-use). The second return
// is false if the code is absent or already expired.
func (s *CodeStore) Take(ctx context.Context, codeHash string) (AuthCode, bool, error) {
	out, err := s.client.DeleteItem(ctx, &dynamodb.DeleteItemInput{
		TableName:    aws.String(s.tableName),
		Key:          map[string]types.AttributeValue{"code_hash": &types.AttributeValueMemberS{Value: codeHash}},
		ReturnValues: types.ReturnValueAllOld,
	})
	if err != nil {
		return AuthCode{}, false, fmt.Errorf("take auth code: %w", err)
	}
	raw, ok := out.Attributes["data"].(*types.AttributeValueMemberS)
	if !ok {
		return AuthCode{}, false, nil
	}
	if exp, ok := out.Attributes["expires_at"].(*types.AttributeValueMemberN); ok && codeExpired(exp.Value) {
		return AuthCode{}, false, nil
	}
	var decoded AuthCode
	if err := json.Unmarshal([]byte(raw.Value), &decoded); err != nil {
		return AuthCode{}, false, fmt.Errorf("decode auth code: %w", err)
	}
	return decoded, true, nil
}

// codeExpired reports whether a unix-seconds ttl string is in the past. An
// unparseable value is treated as not expired (fail-open to the caller's own checks).
func codeExpired(ttl string) bool {
	unix, err := strconv.ParseInt(ttl, 10, 64)
	if err != nil {
		return false
	}
	return time.Now().Unix() > unix
}
```

- [ ] **Step 4: Run to verify it passes**

Run: `cd server && go test ./internal/oauth/ -run TestCodeExpired -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/oauth/codestore.go server/internal/oauth/codestore_test.go
git commit -m "feat(oauth): DynamoDB single-use authorization-code store"
```

---

## Task 8: Server struct + config

**Files:**
- Create: `server/internal/oauth/server.go`
- Test: `server/internal/oauth/server_test.go`

The `Server` holds config + stores + a password verifier, and exposes the HTTP handlers built in later tasks. The password verifier is an interface so handlers/tests don't depend on `db`.

- [ ] **Step 1: Write the failing test**

```go
package oauth

import "testing"

func TestConfigMetadataURLs(t *testing.T) {
	cfg := Config{Issuer: "https://api.example.com/prod"}
	if got := cfg.authorizationEndpoint(); got != "https://api.example.com/prod/oauth/authorize" {
		t.Fatalf("authorizationEndpoint = %q", got)
	}
	if got := cfg.tokenEndpoint(); got != "https://api.example.com/prod/oauth/token" {
		t.Fatalf("tokenEndpoint = %q", got)
	}
	if got := cfg.registrationEndpoint(); got != "https://api.example.com/prod/oauth/register" {
		t.Fatalf("registrationEndpoint = %q", got)
	}
	if got := cfg.resource(); got != "https://api.example.com/prod/mcp" {
		t.Fatalf("resource = %q", got)
	}
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `cd server && go test ./internal/oauth/ -run TestConfigMetadataURLs -v`
Expected: FAIL — undefined `Config`.

- [ ] **Step 3: Write the implementation**

```go
package oauth

import (
	"context"
	"log/slog"
	"strings"
)

// PasswordVerifier resolves an email+password to a user id. Implemented in
// handler.go by an adapter over db.UsersStore + middleware.CheckPasswordHash.
type PasswordVerifier interface {
	VerifyPassword(ctx context.Context, email, password string) (userID int, err error)
}

// Config holds the AS configuration.
type Config struct {
	Issuer string // full stage base URL, e.g. https://<id>.execute-api.us-east-1.amazonaws.com/prod
}

func (c Config) base() string                 { return strings.TrimRight(c.Issuer, "/") }
func (c Config) authorizationEndpoint() string { return c.base() + "/oauth/authorize" }
func (c Config) tokenEndpoint() string         { return c.base() + "/oauth/token" }
func (c Config) registrationEndpoint() string  { return c.base() + "/oauth/register" }
func (c Config) resource() string              { return c.base() + "/mcp" }

// Server wires config, stores, and the password verifier into HTTP handlers.
type Server struct {
	cfg      Config
	clients  *ClientStore
	grants   *GrantStore
	codes    *CodeStore
	passwords PasswordVerifier
	logger   *slog.Logger
}

// NewServer constructs a Server.
func NewServer(cfg Config, clients *ClientStore, grants *GrantStore, codes *CodeStore, passwords PasswordVerifier, logger *slog.Logger) *Server {
	return &Server{cfg: cfg, clients: clients, grants: grants, codes: codes, passwords: passwords, logger: logger}
}
```

- [ ] **Step 4: Run to verify it passes**

Run: `cd server && go test ./internal/oauth/ -run TestConfigMetadataURLs -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/oauth/server.go server/internal/oauth/server_test.go
git commit -m "feat(oauth): Server struct, config, and endpoint URL derivation"
```

---

## Task 9: Discovery metadata handlers

**Files:**
- Create: `server/internal/oauth/metadata.go`
- Test: `server/internal/oauth/metadata_test.go`

- [ ] **Step 1: Write the failing test**

```go
package oauth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func testServer() *Server {
	return &Server{cfg: Config{Issuer: "https://api.example.com/prod"}}
}

func TestProtectedResourceMetadata(t *testing.T) {
	rec := httptest.NewRecorder()
	testServer().ProtectedResourceMetadata(rec, httptest.NewRequest(http.MethodGet, "/.well-known/oauth-protected-resource", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("json: %v", err)
	}
	if body["resource"] != "https://api.example.com/prod/mcp" {
		t.Fatalf("resource = %v", body["resource"])
	}
	servers, _ := body["authorization_servers"].([]any)
	if len(servers) != 1 || servers[0] != "https://api.example.com/prod" {
		t.Fatalf("authorization_servers = %v", body["authorization_servers"])
	}
}

func TestAuthServerMetadata(t *testing.T) {
	rec := httptest.NewRecorder()
	testServer().AuthorizationServerMetadata(rec, httptest.NewRequest(http.MethodGet, "/.well-known/oauth-authorization-server", nil))
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body["issuer"] != "https://api.example.com/prod" {
		t.Fatalf("issuer = %v", body["issuer"])
	}
	if body["token_endpoint"] != "https://api.example.com/prod/oauth/token" {
		t.Fatalf("token_endpoint = %v", body["token_endpoint"])
	}
	methods, _ := body["code_challenge_methods_supported"].([]any)
	if len(methods) != 1 || methods[0] != "S256" {
		t.Fatalf("code_challenge_methods_supported = %v", body["code_challenge_methods_supported"])
	}
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `cd server && go test ./internal/oauth/ -run 'TestProtectedResourceMetadata|TestAuthServerMetadata' -v`
Expected: FAIL — undefined methods.

- [ ] **Step 3: Write the implementation**

```go
package oauth

import (
	"encoding/json"
	"net/http"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// ProtectedResourceMetadata serves RFC 9728 metadata pointing at this AS.
func (s *Server) ProtectedResourceMetadata(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"resource":                s.cfg.resource(),
		"authorization_servers":   []string{s.cfg.base()},
		"scopes_supported":        []string{Scope},
		"bearer_methods_supported": []string{"header"},
	})
}

// AuthorizationServerMetadata serves RFC 8414 metadata.
func (s *Server) AuthorizationServerMetadata(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                s.cfg.base(),
		"authorization_endpoint":                s.cfg.authorizationEndpoint(),
		"token_endpoint":                        s.cfg.tokenEndpoint(),
		"registration_endpoint":                 s.cfg.registrationEndpoint(),
		"scopes_supported":                      []string{Scope},
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"none", "client_secret_post", "client_secret_basic"},
	})
}
```

- [ ] **Step 4: Run to verify it passes**

Run: `cd server && go test ./internal/oauth/ -run 'TestProtectedResourceMetadata|TestAuthServerMetadata' -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/oauth/metadata.go server/internal/oauth/metadata_test.go
git commit -m "feat(oauth): RFC 9728 + RFC 8414 discovery metadata handlers"
```

---

## Task 10: Dynamic client registration (RFC 7591)

**Files:**
- Create: `server/internal/oauth/register.go`
- Test: `server/internal/oauth/register_test.go` (uses a fake client store to stay untagged)

- [ ] **Step 1: Write the failing test**

```go
package oauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeClientStore struct{ created *Client }

func (f *fakeClientStore) Create(_ context.Context, c Client) error { f.created = &c; return nil }
func (f *fakeClientStore) Get(_ context.Context, id string) (Client, error) {
	if f.created != nil && f.created.ID == id {
		return *f.created, nil
	}
	return Client{}, ErrClientNotFound
}

func TestRegisterCreatesConfidentialClient(t *testing.T) {
	fcs := &fakeClientStore{}
	s := &Server{clients: nil, clientRepo: fcs, cfg: Config{Issuer: "https://x/prod"}}
	body := `{"redirect_uris":["https://claude.ai/api/mcp/auth_callback"],"client_name":"Claude"}`
	rec := httptest.NewRecorder()
	s.Register(rec, httptest.NewRequest(http.MethodPost, "/oauth/register", strings.NewReader(body)))

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body)
	}
	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["client_id"] == "" || resp["client_secret"] == "" {
		t.Fatalf("expected client_id+secret, got %v", resp)
	}
	if fcs.created == nil || !fcs.created.AllowsRedirect("https://claude.ai/api/mcp/auth_callback") {
		t.Fatalf("client not persisted with redirect")
	}
}

func TestRegisterRejectsMissingRedirect(t *testing.T) {
	s := &Server{clientRepo: &fakeClientStore{}}
	rec := httptest.NewRecorder()
	s.Register(rec, httptest.NewRequest(http.MethodPost, "/oauth/register", strings.NewReader(`{}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rec.Code)
	}
}
```

- [ ] **Step 2: Introduce the `clientRepo` interface on Server**

Because tests use a fake, `Server` must depend on an interface, not the concrete `*ClientStore`. Edit `server.go`: add the interface and field, and have `NewServer` set it from the concrete store.

```go
// clientRepository is the subset of ClientStore the handlers use.
type clientRepository interface {
	Create(ctx context.Context, c Client) error
	Get(ctx context.Context, id string) (Client, error)
}
```

In `Server` add field `clientRepo clientRepository` and in `NewServer` set `clientRepo: clients` (keep the `clients *ClientStore` field too, or replace it with the interface — replacing is cleaner; if you replace, update any references). Do the same interface treatment for grants and codes when their handlers arrive (Tasks 11–13): `grantRepository`, `codeRepository`.

- [ ] **Step 3: Run to verify it fails**

Run: `cd server && go test ./internal/oauth/ -run TestRegister -v`
Expected: FAIL — undefined `Register` (and `clientRepo`).

- [ ] **Step 4: Write the implementation**

```go
package oauth

import (
	"context"
	"encoding/json"
	"net/http"
)

type registerRequest struct {
	RedirectURIs            []string `json:"redirect_uris"`
	ClientName              string   `json:"client_name"`
	GrantTypes              []string `json:"grant_types"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}

// Register implements RFC 7591 dynamic client registration.
func (s *Server) Register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_client_metadata"})
		return
	}
	if len(req.RedirectURIs) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_redirect_uri"})
		return
	}
	clientID, err := newSecret("client_")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "server_error"})
		return
	}

	authMethod := req.TokenEndpointAuthMethod
	if authMethod == "" {
		authMethod = "client_secret_post" // default to confidential
	}
	grantTypes := req.GrantTypes
	if len(grantTypes) == 0 {
		grantTypes = []string{"authorization_code", "refresh_token"}
	}

	var secretPlain, secretHash string
	if authMethod != "none" {
		secretPlain, err = newSecret("nutrits_cs_")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "server_error"})
			return
		}
		secretHash = hashSecret(secretPlain)
	}

	c := Client{
		ID: clientID, SecretHash: secretHash, Name: req.ClientName,
		RedirectURIs: req.RedirectURIs, GrantTypes: grantTypes,
		TokenEndpointAuthMethod: authMethod,
	}
	if err := s.clientRepo.Create(r.Context(), c); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "server_error"})
		return
	}

	resp := map[string]any{
		"client_id":                  clientID,
		"redirect_uris":              req.RedirectURIs,
		"grant_types":                grantTypes,
		"token_endpoint_auth_method": authMethod,
	}
	if secretPlain != "" {
		resp["client_secret"] = secretPlain
	}
	writeJSON(w, http.StatusCreated, resp)
	_ = context.Canceled // (no-op to keep imports honest if trimmed)
}
```

> Remove the trailing `_ = context.Canceled` line and the `context` import if your linter flags it; it's only there so the snippet imports cleanly if you paste incrementally.

- [ ] **Step 5: Run to verify it passes**

Run: `cd server && go test ./internal/oauth/ -run TestRegister -v`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add server/internal/oauth/register.go server/internal/oauth/register_test.go server/internal/oauth/server.go
git commit -m "feat(oauth): dynamic client registration (RFC 7591)"
```

---

## Task 11: Authorize — GET (login/consent page) + POST (mint code)

**Files:**
- Create: `server/internal/oauth/consent.html.go`
- Create: `server/internal/oauth/authorize.go`
- Test: `server/internal/oauth/authorize_test.go`

Design: `GET /oauth/authorize` validates the client + redirect_uri, then renders an HTML page with a password form whose hidden fields carry the OAuth request params. `POST /oauth/authorize` re-validates, verifies the password, mints a code (hash stored in the code store), and 302-redirects to `redirect_uri?code=…&state=…`. No server session is needed.

- [ ] **Step 1: Write the consent template**

```go
package oauth

import (
	"html/template"
	"net/http"
)

// authorizeView carries the fields rendered into the consent page.
type authorizeView struct {
	ClientName          string
	Scope               string
	Error               string
	ClientID            string
	RedirectURI         string
	State               string
	CodeChallenge       string
	CodeChallengeMethod string
	RequestedScope      string
}

var consentTemplate = template.Must(template.New("consent").Parse(`<!doctype html>
<html><head><meta charset="utf-8"><title>Authorize {{.ClientName}}</title>
<meta name="viewport" content="width=device-width, initial-scale=1">
<style>body{font-family:system-ui,sans-serif;max-width:24rem;margin:3rem auto;padding:0 1rem}
input{display:block;width:100%;padding:.5rem;margin:.5rem 0;box-sizing:border-box}
button{padding:.6rem 1rem;width:100%}.err{color:#b00}</style></head>
<body>
<h1>Authorize access</h1>
<p><strong>{{.ClientName}}</strong> is requesting access to log meals to your nutrits account (scope: <code>{{.Scope}}</code>).</p>
{{if .Error}}<p class="err">{{.Error}}</p>{{end}}
<form method="post" action="/oauth/authorize">
  <input type="email" name="email" placeholder="Email" autocomplete="username" required>
  <input type="password" name="password" placeholder="Password" autocomplete="current-password" required>
  <input type="hidden" name="client_id" value="{{.ClientID}}">
  <input type="hidden" name="redirect_uri" value="{{.RedirectURI}}">
  <input type="hidden" name="state" value="{{.State}}">
  <input type="hidden" name="code_challenge" value="{{.CodeChallenge}}">
  <input type="hidden" name="code_challenge_method" value="{{.CodeChallengeMethod}}">
  <input type="hidden" name="scope" value="{{.RequestedScope}}">
  <button type="submit">Approve</button>
</form>
</body></html>`))

func renderConsent(w http.ResponseWriter, status int, v authorizeView) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = consentTemplate.Execute(w, v)
}
```

- [ ] **Step 2: Write the failing test**

```go
package oauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type fakePasswords struct{ id int; err error }

func (f fakePasswords) VerifyPassword(_ context.Context, _, _ string) (int, error) {
	return f.id, f.err
}

type fakeCodeStore struct{ put *AuthCode }

func (f *fakeCodeStore) Put(_ context.Context, _ string, c AuthCode) error { f.put = &c; return nil }
func (f *fakeCodeStore) Take(_ context.Context, _ string) (AuthCode, bool, error) {
	if f.put == nil {
		return AuthCode{}, false, nil
	}
	return *f.put, true, nil
}

func authorizeServer(pw PasswordVerifier, codes *fakeCodeStore) *Server {
	fcs := &fakeClientStore{}
	_ = fcs.Create(context.Background(), Client{
		ID: "cli", RedirectURIs: []string{"https://claude.ai/cb"},
		GrantTypes: []string{"authorization_code"}, TokenEndpointAuthMethod: "none",
	})
	return &Server{clientRepo: fcs, codeRepo: codes, passwords: pw, cfg: Config{Issuer: "https://x/prod"}}
}

func TestAuthorizeGETRendersForm(t *testing.T) {
	s := authorizeServer(fakePasswords{id: 1}, &fakeCodeStore{})
	q := url.Values{"client_id": {"cli"}, "redirect_uri": {"https://claude.ai/cb"},
		"response_type": {"code"}, "code_challenge": {"abc"}, "code_challenge_method": {"S256"}, "state": {"xyz"}}
	rec := httptest.NewRecorder()
	s.AuthorizeGET(rec, httptest.NewRequest(http.MethodGet, "/oauth/authorize?"+q.Encode(), nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Approve") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
	}
}

func TestAuthorizeGETRejectsBadRedirect(t *testing.T) {
	s := authorizeServer(fakePasswords{id: 1}, &fakeCodeStore{})
	q := url.Values{"client_id": {"cli"}, "redirect_uri": {"https://evil.example/cb"},
		"response_type": {"code"}, "code_challenge": {"abc"}, "code_challenge_method": {"S256"}}
	rec := httptest.NewRecorder()
	s.AuthorizeGET(rec, httptest.NewRequest(http.MethodGet, "/oauth/authorize?"+q.Encode(), nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unregistered redirect, got %d", rec.Code)
	}
}

func TestAuthorizePOSTMintsCodeAndRedirects(t *testing.T) {
	codes := &fakeCodeStore{}
	s := authorizeServer(fakePasswords{id: 7}, codes)
	form := url.Values{"email": {"a@b.c"}, "password": {"pw"}, "client_id": {"cli"},
		"redirect_uri": {"https://claude.ai/cb"}, "state": {"xyz"},
		"code_challenge": {"abc"}, "code_challenge_method": {"S256"}, "scope": {Scope}}
	req := httptest.NewRequest(http.MethodPost, "/oauth/authorize", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.AuthorizePOST(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
	}
	loc := rec.Header().Get("Location")
	if !strings.HasPrefix(loc, "https://claude.ai/cb?") || !strings.Contains(loc, "state=xyz") || !strings.Contains(loc, "code=") {
		t.Fatalf("redirect = %q", loc)
	}
	if codes.put == nil || codes.put.UserID != 7 || codes.put.CodeChallenge != "abc" {
		t.Fatalf("code not stored correctly: %+v", codes.put)
	}
}

func TestAuthorizePOSTBadPasswordReRenders(t *testing.T) {
	s := authorizeServer(fakePasswords{err: ErrBadCredentials}, &fakeCodeStore{})
	form := url.Values{"email": {"a@b.c"}, "password": {"wrong"}, "client_id": {"cli"},
		"redirect_uri": {"https://claude.ai/cb"}, "code_challenge": {"abc"}, "code_challenge_method": {"S256"}, "scope": {Scope}}
	req := httptest.NewRequest(http.MethodPost, "/oauth/authorize", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.AuthorizePOST(rec, req)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "Invalid") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
	}
}
```

- [ ] **Step 3: Add the `codeRepository` interface + `ErrBadCredentials`**

In `server.go` add:

```go
// codeRepository is the subset of CodeStore the handlers use.
type codeRepository interface {
	Put(ctx context.Context, codeHash string, c AuthCode) error
	Take(ctx context.Context, codeHash string) (AuthCode, bool, error)
}
```

Add field `codeRepo codeRepository` to `Server`, set from `codes` in `NewServer`. In a shared errors file (add to `types.go`):

```go
// ErrBadCredentials is returned by a PasswordVerifier when email/password is wrong.
var ErrBadCredentials = errors.New("invalid credentials")
```

(add `"errors"` import to `types.go`).

- [ ] **Step 4: Run to verify it fails**

Run: `cd server && go test ./internal/oauth/ -run TestAuthorize -v`
Expected: FAIL — undefined `AuthorizeGET` / `AuthorizePOST`.

- [ ] **Step 5: Write the implementation**

```go
package oauth

import (
	"net/http"
	"net/url"
)

// authParams are the OAuth request parameters shared by GET and POST.
type authParams struct {
	clientID            string
	redirectURI         string
	responseType        string
	state               string
	codeChallenge       string
	codeChallengeMethod string
	scope               string
}

func parseAuthParams(get func(string) string) authParams {
	return authParams{
		clientID:            get("client_id"),
		redirectURI:         get("redirect_uri"),
		responseType:        get("response_type"),
		state:               get("state"),
		codeChallenge:       get("code_challenge"),
		codeChallengeMethod: get("code_challenge_method"),
		scope:               get("scope"),
	}
}

// validateAuthRequest checks the client, redirect URI, and PKCE method. It returns
// the client and an empty string on success, or a human-readable error message.
func (s *Server) validateAuthRequest(r *http.Request, p authParams) (Client, string) {
	c, err := s.clientRepo.Get(r.Context(), p.clientID)
	if err != nil {
		return Client{}, "Unknown client."
	}
	if !c.AllowsRedirect(p.redirectURI) {
		return Client{}, "Invalid redirect URI."
	}
	if p.codeChallenge == "" || p.codeChallengeMethod != "S256" {
		return Client{}, "PKCE with S256 is required."
	}
	return c, ""
}

// AuthorizeGET renders the login + consent page.
func (s *Server) AuthorizeGET(w http.ResponseWriter, r *http.Request) {
	p := parseAuthParams(r.URL.Query().Get)
	c, msg := s.validateAuthRequest(r, p)
	if msg != "" {
		http.Error(w, msg, http.StatusBadRequest)
		return
	}
	renderConsent(w, http.StatusOK, authorizeView{
		ClientName: clientLabel(c), Scope: Scope,
		ClientID: p.clientID, RedirectURI: p.redirectURI, State: p.state,
		CodeChallenge: p.codeChallenge, CodeChallengeMethod: p.codeChallengeMethod, RequestedScope: p.scope,
	})
}

// AuthorizePOST verifies the password, mints an authorization code, and redirects.
func (s *Server) AuthorizePOST(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	p := parseAuthParams(r.PostForm.Get)
	c, msg := s.validateAuthRequest(r, p)
	if msg != "" {
		http.Error(w, msg, http.StatusBadRequest)
		return
	}

	userID, err := s.passwords.VerifyPassword(r.Context(), r.PostForm.Get("email"), r.PostForm.Get("password"))
	if err != nil {
		renderConsent(w, http.StatusUnauthorized, authorizeView{
			ClientName: clientLabel(c), Scope: Scope, Error: "Invalid email or password.",
			ClientID: p.clientID, RedirectURI: p.redirectURI, State: p.state,
			CodeChallenge: p.codeChallenge, CodeChallengeMethod: p.codeChallengeMethod, RequestedScope: p.scope,
		})
		return
	}

	code, err := newSecret("code_")
	if err != nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	err = s.codeRepo.Put(r.Context(), hashSecret(code), AuthCode{
		ClientID: p.clientID, UserID: userID, RedirectURI: p.redirectURI,
		CodeChallenge: p.codeChallenge, CodeChallengeMethod: p.codeChallengeMethod, Scope: Scope,
	})
	if err != nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}

	redir, err := url.Parse(p.redirectURI)
	if err != nil {
		http.Error(w, "bad redirect", http.StatusBadRequest)
		return
	}
	q := redir.Query()
	q.Set("code", code)
	if p.state != "" {
		q.Set("state", p.state)
	}
	redir.RawQuery = q.Encode()
	http.Redirect(w, r, redir.String(), http.StatusFound)
}

func clientLabel(c Client) string {
	if c.Name != "" {
		return c.Name
	}
	return "An application"
}
```

- [ ] **Step 6: Run to verify it passes**

Run: `cd server && go test ./internal/oauth/ -run TestAuthorize -v`
Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add server/internal/oauth/consent.html.go server/internal/oauth/authorize.go server/internal/oauth/authorize_test.go server/internal/oauth/server.go server/internal/oauth/types.go
git commit -m "feat(oauth): authorize endpoint with server-rendered login/consent"
```

---

## Task 12: Token endpoint (code exchange + refresh rotation)

**Files:**
- Create: `server/internal/oauth/token.go`
- Test: `server/internal/oauth/token_test.go`

- [ ] **Step 1: Write the failing test**

```go
package oauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type fakeGrantStore struct{ created *GrantInput }

func (f *fakeGrantStore) Create(_ context.Context, in GrantInput) error { f.created = &in; return nil }
func (f *fakeGrantStore) ResolveAccess(_ context.Context, _ string) (int, error) { return 0, ErrGrantNotFound }
func (f *fakeGrantStore) TakeRefresh(_ context.Context, _ string) (Grant, error) {
	return Grant{UserID: 7, ClientID: "cli", Scope: Scope}, nil
}

func tokenServer(codes *fakeCodeStore, grants *fakeGrantStore) *Server {
	fcs := &fakeClientStore{}
	_ = fcs.Create(context.Background(), Client{ID: "cli", RedirectURIs: []string{"https://claude.ai/cb"}, TokenEndpointAuthMethod: "none"})
	return &Server{clientRepo: fcs, codeRepo: codes, grantRepo: grants, cfg: Config{Issuer: "https://x/prod"}}
}

func TestTokenAuthorizationCodeFlow(t *testing.T) {
	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	codes := &fakeCodeStore{put: &AuthCode{
		ClientID: "cli", UserID: 7, RedirectURI: "https://claude.ai/cb",
		CodeChallenge: challengeFor(verifier), CodeChallengeMethod: "S256", Scope: Scope,
	}}
	grants := &fakeGrantStore{}
	s := tokenServer(codes, grants)

	form := url.Values{"grant_type": {"authorization_code"}, "code": {"anything"},
		"redirect_uri": {"https://claude.ai/cb"}, "client_id": {"cli"}, "code_verifier": {verifier}}
	req := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.Token(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
	}
	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["access_token"] == "" || resp["refresh_token"] == "" || resp["token_type"] != "Bearer" {
		t.Fatalf("bad token response: %v", resp)
	}
	if grants.created == nil || grants.created.UserID != 7 {
		t.Fatalf("grant not persisted: %+v", grants.created)
	}
}

func TestTokenRejectsBadPKCE(t *testing.T) {
	codes := &fakeCodeStore{put: &AuthCode{
		ClientID: "cli", UserID: 7, RedirectURI: "https://claude.ai/cb",
		CodeChallenge: challengeFor("real"), CodeChallengeMethod: "S256", Scope: Scope,
	}}
	s := tokenServer(codes, &fakeGrantStore{})
	form := url.Values{"grant_type": {"authorization_code"}, "code": {"x"},
		"redirect_uri": {"https://claude.ai/cb"}, "client_id": {"cli"}, "code_verifier": {"wrong"}}
	req := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.Token(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestTokenRefreshRotation(t *testing.T) {
	grants := &fakeGrantStore{}
	s := tokenServer(&fakeCodeStore{}, grants)
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {"nutrits_rt_x"}, "client_id": {"cli"}}
	req := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.Token(rec, req)
	if rec.Code != http.StatusOK || grants.created == nil {
		t.Fatalf("status=%d created=%v", rec.Code, grants.created)
	}
}
```

- [ ] **Step 2: Add the `grantRepository` interface**

In `server.go`:

```go
// grantRepository is the subset of GrantStore the handlers use.
type grantRepository interface {
	Create(ctx context.Context, in GrantInput) error
	ResolveAccess(ctx context.Context, accessHash string) (int, error)
	TakeRefresh(ctx context.Context, refreshHash string) (Grant, error)
}
```

Add `grantRepo grantRepository` to `Server`; set from `grants` in `NewServer`.

- [ ] **Step 3: Run to verify it fails**

Run: `cd server && go test ./internal/oauth/ -run TestToken -v`
Expected: FAIL — undefined `Token`.

- [ ] **Step 4: Write the implementation**

```go
package oauth

import (
	"net/http"
	"time"
)

func tokenError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

// Token implements the OAuth token endpoint for authorization_code and refresh_token.
func (s *Server) Token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		tokenError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	client, ok := s.authenticateClient(r)
	if !ok {
		tokenError(w, http.StatusUnauthorized, "invalid_client")
		return
	}
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		s.grantAuthorizationCode(w, r, client)
	case "refresh_token":
		s.grantRefreshToken(w, r, client)
	default:
		tokenError(w, http.StatusBadRequest, "unsupported_grant_type")
	}
}

// authenticateClient resolves the client and, for confidential clients, checks the secret.
func (s *Server) authenticateClient(r *http.Request) (Client, bool) {
	clientID := r.PostForm.Get("client_id")
	secret := r.PostForm.Get("client_secret")
	if u, p, hasBasic := r.BasicAuth(); hasBasic {
		clientID, secret = u, p
	}
	c, err := s.clientRepo.Get(r.Context(), clientID)
	if err != nil {
		return Client{}, false
	}
	if c.IsConfidential() && hashSecret(secret) != c.SecretHash {
		return Client{}, false
	}
	return c, true
}

func (s *Server) grantAuthorizationCode(w http.ResponseWriter, r *http.Request, client Client) {
	code := r.PostForm.Get("code")
	ac, ok, err := s.codeRepo.Take(r.Context(), hashSecret(code))
	if err != nil {
		tokenError(w, http.StatusInternalServerError, "server_error")
		return
	}
	if !ok || ac.ClientID != client.ID ||
		ac.RedirectURI != r.PostForm.Get("redirect_uri") ||
		!VerifyS256(r.PostForm.Get("code_verifier"), ac.CodeChallenge) {
		tokenError(w, http.StatusBadRequest, "invalid_grant")
		return
	}
	s.issue(w, r, ac.UserID, client.ID, ac.Scope)
}

func (s *Server) grantRefreshToken(w http.ResponseWriter, r *http.Request, client Client) {
	g, err := s.grantRepo.TakeRefresh(r.Context(), hashSecret(r.PostForm.Get("refresh_token")))
	if err != nil {
		tokenError(w, http.StatusBadRequest, "invalid_grant")
		return
	}
	if g.ClientID != client.ID {
		tokenError(w, http.StatusBadRequest, "invalid_grant")
		return
	}
	s.issue(w, r, g.UserID, client.ID, g.Scope)
}

// issue mints and persists a fresh access+refresh grant and writes the token response.
func (s *Server) issue(w http.ResponseWriter, r *http.Request, userID int, clientID, scope string) {
	access, err := newSecret("nutrits_at_")
	if err != nil {
		tokenError(w, http.StatusInternalServerError, "server_error")
		return
	}
	refresh, err := newSecret("nutrits_rt_")
	if err != nil {
		tokenError(w, http.StatusInternalServerError, "server_error")
		return
	}
	now := time.Now()
	err = s.grantRepo.Create(r.Context(), GrantInput{
		UserID: userID, ClientID: clientID, Scope: scope,
		AccessTokenHash: hashSecret(access), RefreshTokenHash: hashSecret(refresh),
		AccessExpiresAt: now.Add(accessTokenTTL), RefreshExpiresAt: now.Add(refreshTokenTTL),
	})
	if err != nil {
		tokenError(w, http.StatusInternalServerError, "server_error")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  access,
		"token_type":    "Bearer",
		"expires_in":    int(accessTokenTTL.Seconds()),
		"refresh_token": refresh,
		"scope":         scope,
	})
}
```

- [ ] **Step 5: Run to verify it passes**

Run: `cd server && go test ./internal/oauth/ -run TestToken -v`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add server/internal/oauth/token.go server/internal/oauth/token_test.go server/internal/oauth/server.go
git commit -m "feat(oauth): token endpoint (auth-code exchange + refresh rotation, PKCE)"
```

---

## Task 13: Bearer middleware for /mcp + 401 challenge

**Files:**
- Create: `server/internal/oauth/bearer.go`
- Test: `server/internal/oauth/bearer_test.go`

This replaces `internal/mcp.TokenAuth`. It validates an OAuth access token via `grantRepo.ResolveAccess`, injects `user_id` into context (via `middleware.WithUserID`, same as before), and on failure returns 401 with the RFC 9728 `WWW-Authenticate` challenge.

- [ ] **Step 1: Write the failing test**

```go
package oauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mr_mattr/nutrits/server/internal/middleware"
)

type resolveOnlyGrants struct{ userID int; err error }

func (r resolveOnlyGrants) Create(context.Context, GrantInput) error       { return nil }
func (r resolveOnlyGrants) ResolveAccess(context.Context, string) (int, error) { return r.userID, r.err }
func (r resolveOnlyGrants) TakeRefresh(context.Context, string) (Grant, error) { return Grant{}, ErrGrantNotFound }

func TestBearerAuthValid(t *testing.T) {
	s := &Server{grantRepo: resolveOnlyGrants{userID: 42}, cfg: Config{Issuer: "https://x/prod"}}
	var gotUser int
	next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		gotUser = middleware.GetUserID(r.Context())
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.Header.Set("Authorization", "Bearer nutrits_at_good")
	s.BearerAuth(next).ServeHTTP(rec, req)
	if gotUser != 42 {
		t.Fatalf("user id in context = %d", gotUser)
	}
}

func TestBearerAuthMissingChallenges(t *testing.T) {
	s := &Server{grantRepo: resolveOnlyGrants{err: ErrGrantNotFound}, cfg: Config{Issuer: "https://x/prod"}}
	rec := httptest.NewRecorder()
	s.BearerAuth(http.NotFoundHandler()).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/mcp", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("WWW-Authenticate"); !strings.Contains(got, "oauth-protected-resource") {
		t.Fatalf("challenge header = %q", got)
	}
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `cd server && go test ./internal/oauth/ -run TestBearerAuth -v`
Expected: FAIL — undefined `BearerAuth`.

- [ ] **Step 3: Write the implementation**

```go
package oauth

import (
	"net/http"
	"strings"

	"github.com/mr_mattr/nutrits/server/internal/middleware"
)

// BearerAuth authenticates an /mcp request via an OAuth access token and injects
// the resolved user id into the request context. On failure it returns 401 with a
// WWW-Authenticate challenge pointing at the protected-resource metadata (RFC 9728).
func (s *Server) BearerAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		token := strings.TrimPrefix(authHeader, "Bearer ")
		if authHeader == "" || token == authHeader || token == "" {
			s.challenge(w)
			return
		}
		userID, err := s.grantRepo.ResolveAccess(r.Context(), hashSecret(token))
		if err != nil {
			s.logger.Warn("MCP OAuth token auth failed", "error", err)
			s.challenge(w)
			return
		}
		ctx := middleware.WithUserID(r.Context(), userID)
		ctx = middleware.WithLogger(ctx, middleware.GetLogger(ctx).With("user_id", userID))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) challenge(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate",
		`Bearer resource_metadata="`+s.cfg.base()+`/.well-known/oauth-protected-resource"`)
	writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_token"})
}
```

> Note: `s.logger` may be nil in unit tests. Either give `testServer()`-style helpers a `logger: slog.Default()`, or guard with `if s.logger != nil`. Prefer setting `logger: slog.New(slog.NewTextHandler(io.Discard, nil))` in the test constructors. Update the bearer test server accordingly.

- [ ] **Step 4: Run to verify it passes**

Run: `cd server && go test ./internal/oauth/ -run TestBearerAuth -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/oauth/bearer.go server/internal/oauth/bearer_test.go
git commit -m "feat(oauth): /mcp bearer auth with RFC 9728 challenge"
```

---

## Task 14: Wire routes + handler.go; remove PAT auth from mcp

**Files:**
- Modify: `server/internal/mcp/http.go`
- Delete: `server/internal/mcp/auth.go`, `server/internal/mcp/auth_test.go`
- Modify: `server/internal/handlers/router.go`
- Modify: `server/handler.go`

- [ ] **Step 1: Make `mcp.NewHTTPHandler` accept an injected auth middleware**

Replace `internal/mcp/http.go` with:

```go
package mcp

import (
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// AuthMiddleware wraps the MCP handler with authentication.
type AuthMiddleware func(http.Handler) http.Handler

// NewHTTPHandler returns the MCP HTTP handler: the given auth middleware wrapping a
// stateless Streamable-HTTP MCP server exposing the log_meal tool.
func NewHTTPHandler(meals mealLogger, auth AuthMiddleware) http.Handler {
	srv := NewServer(meals)
	streamable := mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return srv },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true},
	)
	return auth(streamable)
}
```

Then delete the static-PAT auth:

```bash
git rm server/internal/mcp/auth.go server/internal/mcp/auth_test.go
```

> `tokenResolver` lived in `auth.go`; confirm nothing else in `internal/mcp` references it after deletion (`grep -rn tokenResolver server/internal/mcp`). Remove any leftover reference.

- [ ] **Step 2: Update the router**

In `internal/handlers/router.go`: remove the `tokensHandler *TokensHandler` parameter and its three routes; add an `oauthServer` parameter and register the OAuth + well-known routes. Add to `NewRouter`'s signature `oauth *oauth.Server` (import `github.com/mr_mattr/nutrits/server/internal/oauth`) and register:

```go
	// OAuth 2.1 authorization server (public — no JWT).
	mux.HandleFunc("GET /.well-known/oauth-protected-resource", oauth.ProtectedResourceMetadata)
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", oauth.AuthorizationServerMetadata)
	// Stage-suffixed variants (API Gateway stage path in the issuer — see plan risk section).
	mux.HandleFunc("GET /.well-known/oauth-protected-resource/{stage}", oauth.ProtectedResourceMetadata)
	mux.HandleFunc("GET /.well-known/oauth-authorization-server/{stage}", oauth.AuthorizationServerMetadata)
	mux.HandleFunc("POST /oauth/register", oauth.Register)
	mux.HandleFunc("GET /oauth/authorize", oauth.AuthorizeGET)
	mux.HandleFunc("POST /oauth/authorize", oauth.AuthorizePOST)
	mux.HandleFunc("POST /oauth/token", oauth.Token)
```

Remove:

```go
	mux.Handle("POST /user/api-tokens", middleware.Auth(http.HandlerFunc(tokensHandler.Create)))
	mux.Handle("GET /user/api-tokens", middleware.Auth(http.HandlerFunc(tokensHandler.List)))
	mux.Handle("DELETE /user/api-tokens/{id}", middleware.Auth(http.HandlerFunc(tokensHandler.Delete)))
```

- [ ] **Step 3: Update `handler.go` wiring**

Replace the token/mcp block (currently `handler.go:74`, `:103`, `:104`, `:115`) with OAuth construction. Add near the other stores:

```go
	oauthClients := oauth.NewClientStore(app.database)
	oauthGrants := oauth.NewGrantStore(app.database)
	oauthCodes := oauth.NewCodeStore(dynamoClient)
	pwVerifier := handlers.NewPasswordVerifier(usersStore) // adapter, Task 14 step 4
	oauthServer := oauth.NewServer(
		oauth.Config{Issuer: os.Getenv("OAUTH_ISSUER")},
		oauthClients, oauthGrants, oauthCodes, pwVerifier, logger,
	)
	mcpHandler := mcp.NewHTTPHandler(mealsStore, oauthServer.BearerAuth)
```

Remove `tokenStore := db.NewTokenStore(app.database)` and `tokensHandler := handlers.NewTokensHandler(tokenStore)`. Update the `NewRouter(...)` call: drop `tokensHandler`, add `oauthServer`. Add `"github.com/mr_mattr/nutrits/server/internal/oauth"` to imports.

- [ ] **Step 4: Add the password-verifier adapter**

Create `server/internal/handlers/password_verifier.go`:

```go
package handlers

import (
	"context"
	"database/sql"
	"errors"

	"github.com/mr_mattr/nutrits/server/internal/middleware"
	"github.com/mr_mattr/nutrits/server/internal/oauth"
)

// usersByEmail is the subset of db.UsersStore the verifier needs.
type usersByEmail interface {
	GetByEmail(email string) (interface{ GetID() int }, string, error)
}

// PasswordVerifier adapts UsersStore + bcrypt check to oauth.PasswordVerifier.
type PasswordVerifier struct {
	users *db.UsersStore
}

// NewPasswordVerifier creates a PasswordVerifier.
func NewPasswordVerifier(users *db.UsersStore) *PasswordVerifier {
	return &PasswordVerifier{users: users}
}

// VerifyPassword returns the user id for valid credentials, or oauth.ErrBadCredentials.
func (v *PasswordVerifier) VerifyPassword(_ context.Context, email, password string) (int, error) {
	user, hash, err := v.users.GetByEmail(email)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, oauth.ErrBadCredentials
	}
	if err != nil {
		return 0, err
	}
	if !middleware.CheckPasswordHash(password, hash) {
		return 0, oauth.ErrBadCredentials
	}
	return user.ID, nil
}
```

> Fix imports: this needs `github.com/mr_mattr/nutrits/server/internal/db`. Remove the unused `usersByEmail` interface sketch — it was illustrative; `GetByEmail` returns `(*models.User, string, error)`, so use `user.ID` directly. Final file imports: `context`, `database/sql`, `errors`, `db`, `middleware`, `oauth`.

- [ ] **Step 5: Build the whole server**

Run: `cd server && go build ./...`
Expected: success. Fix any remaining references to the removed `tokensHandler`/`TokenStore` the compiler flags.

- [ ] **Step 6: Run the full unit suite**

Run: `cd server && go test ./...`
Expected: PASS (oauth package + everything else). The deleted `mcp/auth_test.go` no longer runs; `mcp` package tests for the server tool still pass.

- [ ] **Step 7: Commit**

```bash
git add -A
git commit -m "feat(oauth): wire OAuth AS into router + handler, remove static-PAT mcp auth"
```

---

## Task 15: Remove the PAT handlers, store, and UI

**Files:**
- Delete: `server/internal/handlers/tokens.go`, `server/internal/handlers/tokens_test.go`
- Delete: `server/internal/db/tokens.go`, `server/internal/db/tokens_test.go`
- Modify: `ui/` — remove the API-token management UI + API calls

- [ ] **Step 1: Delete the Go PAT code**

```bash
git rm server/internal/handlers/tokens.go server/internal/handlers/tokens_test.go
git rm server/internal/db/tokens.go server/internal/db/tokens_test.go
```

- [ ] **Step 2: Build to find dangling references**

Run: `cd server && go build ./... && go test ./...`
Expected: PASS. If anything still imports `NewTokenStore`/`NewTokensHandler`, remove those references (should already be gone after Task 14).

- [ ] **Step 3: Find and remove the UI token-management surface**

Run: `cd ui && grep -rn "api-tokens\|apiToken\|API token\|MCP token" src/`
Expected: a component (likely under `src/components/`) + calls in `src/services/api.js` + a composable. Remove the component, its `<... />` usage in the parent view, the composable, and the `api.js` functions. Then:

Run: `cd ui && npm run lint && npm run build`
Expected: build succeeds with no unresolved imports.

- [ ] **Step 4: Commit**

```bash
git add -A
git commit -m "chore(oauth): remove retired static personal-access-token feature (server + UI)"
```

---

## Task 16: Integration test — full claude.ai-style flow

**Files:**
- Create: `server/internal/oauth/integration_test.go` (`//go:build integrationTest`)

This drives the real Postgres stores + a DynamoDB (LocalStack/dynamodb-local via `AWS_ENDPOINT_URL` or the CI test table) through discovery → register → authorize (password POST) → token → bearer-authenticated resolve.

- [ ] **Step 1: Write the test**

```go
//go:build integrationTest

package oauth

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
)

func TestEndToEndAuthorizationCodeFlow(t *testing.T) {
	ctx := context.Background()
	dbc := newTestDB(t)
	userID := seedUser(t, dbc)

	awsCfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		t.Fatalf("aws config: %v", err)
	}
	dynamo := dynamodb.NewFromConfig(awsCfg)

	s := NewServer(
		Config{Issuer: "https://api.example.com/prod"},
		NewClientStore(dbc), NewGrantStore(dbc), NewCodeStore(dynamo),
		staticPW{userID: userID}, slog.New(slog.NewTextHandler(io.Discard, nil)),
	)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /oauth/register", s.Register)
	mux.HandleFunc("POST /oauth/authorize", s.AuthorizePOST)
	mux.HandleFunc("POST /oauth/token", s.Token)

	// 1. Register
	regBody := `{"redirect_uris":["https://claude.ai/cb"],"client_name":"Claude","token_endpoint_auth_method":"none"}`
	rec := do(mux, httptest.NewRequest("POST", "/oauth/register", strings.NewReader(regBody)))
	clientID := jsonField(t, rec.Body.Bytes(), "client_id")

	// 2. Authorize (PKCE)
	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	form := url.Values{"email": {"x"}, "password": {"y"}, "client_id": {clientID},
		"redirect_uri": {"https://claude.ai/cb"}, "state": {"st"},
		"code_challenge": {challengeFor(verifier)}, "code_challenge_method": {"S256"}, "scope": {Scope}}
	req := httptest.NewRequest("POST", "/oauth/authorize", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = do(mux, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("authorize status %d", rec.Code)
	}
	loc, _ := url.Parse(rec.Header().Get("Location"))
	code := loc.Query().Get("code")

	// 3. Token
	tform := url.Values{"grant_type": {"authorization_code"}, "code": {code},
		"redirect_uri": {"https://claude.ai/cb"}, "client_id": {clientID}, "code_verifier": {verifier}}
	treq := httptest.NewRequest("POST", "/oauth/token", strings.NewReader(tform.Encode()))
	treq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = do(mux, treq)
	access := jsonField(t, rec.Body.Bytes(), "access_token")

	// 4. Resolve the access token as /mcp would
	gotUser, err := NewGrantStore(dbc).ResolveAccess(ctx, hashSecret(access))
	if err != nil || gotUser != userID {
		t.Fatalf("ResolveAccess = %d, %v; want %d", gotUser, err, userID)
	}
}

type staticPW struct{ userID int }

func (s staticPW) VerifyPassword(context.Context, string, string) (int, error) { return s.userID, nil }

func do(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}
```

Add the `jsonField` helper (in `integration_test.go`):

```go
func jsonField(t *testing.T, body []byte, key string) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("json: %v (body=%s)", err, body)
	}
	s, _ := m[key].(string)
	if s == "" {
		t.Fatalf("missing %q in %s", key, body)
	}
	return s
}
```

(add `"encoding/json"` to imports.)

- [ ] **Step 2: Run it**

Run: `cd server && go test -tags integrationTest ./internal/oauth/ -run TestEndToEnd -v`
Expected: PASS against a test DB + DynamoDB, or SKIP if `TEST_DATABASE_URL`/DynamoDB endpoint unset. Document which in the commit.

- [ ] **Step 3: Commit**

```bash
git add server/internal/oauth/integration_test.go
git commit -m "test(oauth): end-to-end register/authorize/token/resolve flow"
```

---

## Task 17: Config validation + local-dev support

**Files:**
- Modify: `server/handler.go` (the `validateConfig` required-vars block near `handler.go:228`)

- [ ] **Step 1: Require `OAUTH_ISSUER` in both modes**

Add `"OAUTH_ISSUER": os.Getenv("OAUTH_ISSUER")` to the `requiredVars` map that applies in both local and prod branches (place it with the always-required entries alongside `JWT_SECRET`). This ensures a missing issuer fails fast at startup rather than producing broken discovery documents.

- [ ] **Step 2: Build + test**

Run: `cd server && go build ./... && go test ./...`
Expected: PASS.

- [ ] **Step 3: Commit**

```bash
git add server/handler.go
git commit -m "feat(oauth): require OAUTH_ISSUER at startup"
```

---

## Task 18: Infrastructure changes (sibling `infra` repo — separate apply)

**This task is performed in `~/repos/infra`, not this repo.** It is documented here so the plan is complete, but its steps produce a Terraform change set applied via `just deploy-nutrits staging` / `prod`. Do NOT commit these into the nutrits repo.

Files to modify: `tf/modules/nutrits/main.tf`, `tf/modules/nutrits/variables.tf`, `tf/nutrits/{staging,prod}/*.tf`.

- [ ] **Step 1: New DynamoDB table `oauth-codes`**

Add (copy the `webauthn_sessions` table block, which already has TTL wired):

```hcl
resource "aws_dynamodb_table" "oauth_codes" {
  name         = "${var.project_name}-${var.environment}-oauth-codes"
  billing_mode = "PAY_PER_REQUEST"
  hash_key     = "code_hash"

  attribute {
    name = "code_hash"
    type = "S"
  }

  ttl {
    attribute_name = "expires_at"
    enabled        = true
  }

  tags = { Name = "${var.project_name}-${var.environment}-oauth-codes" }
}
```

- [ ] **Step 2: IAM — grant the bedrock_processor role read/write on the new table**

Add the table ARN to the DynamoDB access policy statement that already lists `jobs` / `webauthn_sessions` (grep the module for `aws_dynamodb_table.webauthn_sessions.arn` and add `aws_dynamodb_table.oauth_codes.arn` alongside it).

- [ ] **Step 3: Lambda env vars**

On the `bedrock_processor` function's `environment { variables = { ... } }`, add:
- `OAUTH_ISSUER = "https://${aws_api_gateway_rest_api.api.id}.execute-api.${var.aws_region}.amazonaws.com/${var.environment}"` (or the existing stage name — match how the stage is named in this module).
- `OAUTH_CODES_TABLE = aws_dynamodb_table.oauth_codes.name`

- [ ] **Step 4: API Gateway resources/methods**

Add resources + `ANY`/method integrations + CORS `OPTIONS` (reuse the `cors_endpoints` map pattern the CLAUDE.md references) for, as proxy integrations to the `bedrock_processor` Lambda:
- `/.well-known/oauth-protected-resource`
- `/.well-known/oauth-authorization-server`
- `/oauth/register`, `/oauth/authorize`, `/oauth/token`

Because API Gateway REST APIs don't match dotted path segments trivially and the `.well-known` + stage-suffix path is fiddly, prefer a **`{proxy+}` greedy resource** for the `.well-known` and `/oauth` prefixes if the module doesn't already route unknown paths to the Lambda. Verify the actual path the Lambda receives (stage stripped) matches the router's registered patterns.

Remove the `/user/api-tokens` and `/user/api-tokens/{id}` resources/methods.

- [ ] **Step 5: Apply to staging and verify**

```bash
cd ~/repos/infra && just deploy-nutrits staging
```

Then verify discovery resolves and the challenge fires:

```bash
BASE=https://<id>.execute-api.us-east-1.amazonaws.com/staging
curl -s $BASE/.well-known/oauth-authorization-server | jq .
curl -s -i $BASE/mcp -X POST | grep -i www-authenticate
```

Expected: metadata JSON with correct absolute endpoint URLs; the `/mcp` POST returns `401` with a `WWW-Authenticate: Bearer resource_metadata=...` header.

- [ ] **Step 6: End-to-end verify with claude.ai (the top risk)**

In claude.ai → Settings → Connectors → Add custom connector → enter `$BASE/mcp`. Confirm it discovers, registers, opens the consent page, accepts login, and the `log_meal` tool appears. If discovery fails, inspect `/aws/apigateway/nutrits-staging-api` logs for the exact path claude.ai requested and adjust the well-known routing (this is the anticipated iteration point from the spec's risk section).

---

## Self-review notes (author)

- **Spec coverage:** discovery (Task 9), DCR (10), authorize/consent (11), token+refresh+PKCE (12), bearer+401 (13), storage Postgres (5,6) + DynamoDB codes (7), removals (14,15), infra incl. the stage-path risk mitigation (18), issuer config (17), tests unit (2–13) + integration (16). All spec sections map to a task.
- **Type consistency:** stores expose `Create`/`Get`/`ResolveAccess`/`TakeRefresh`/`Put`/`Take`; handlers depend on the `clientRepository`/`grantRepository`/`codeRepository` interfaces (introduced in Tasks 10/12/11) so fakes work; `Server` fields `clientRepo`/`grantRepo`/`codeRepo`/`passwords`/`cfg`/`logger` are used consistently across tasks.
- **Known follow-ups the executor must resolve inline (flagged in-place):** exact `users` table columns in `seedUser` (Task 6); the illustrative-only sketches in Task 10 step 4 trailing line and Task 14 step 4 `usersByEmail` interface (delete them, noted inline); the precise UI files (Task 15 grep drives this); the exact API Gateway routing mechanism for `.well-known`/`/oauth` (Task 18, verified against real requests).
