# Passkey (WebAuthn) Login Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add passkey (WebAuthn/FIDO2) authentication as a passkey-first, password-fallback login method, with usernameless discoverable-credential autofill on the login screen.

**Architecture:** A new `internal/webauthn` package wraps `github.com/go-webauthn/webauthn` and owns the challenge `SessionStore` (DynamoDB with TTL, in-memory fake for tests). A new `db.WebAuthnStore` persists credentials + the per-user handle in Postgres. A new `WebAuthnHandler` exposes six routes (register begin/finish, login begin/finish, list, delete). The Vue SPA drives `navigator.credentials` with conditional-UI autofill and an Account/Security panel. Login `finish` issues the same JWT as password login, so nothing downstream changes.

**Tech Stack:** Go 1.26, `github.com/go-webauthn/webauthn`, AWS DynamoDB (aws-sdk-go-v2), Postgres (lib/pq), Vue 3 + Vite, Vitest.

---

## Reference spec

`docs/superpowers/specs/2026-08-03-passkey-webauthn-login-design.md`

## Repository & working directory

All backend paths are relative to `server/` in the worktree; frontend paths relative to `ui/`. Per the project's CLAUDE.md, do this work in a git worktree under `./trees`.

## A note on named vs positional SQL args

Parent CLAUDE.md prefers named arguments, but this project's driver is `lib/pq`, which does **not** support named placeholders (`sql.Named`) — every existing query uses positional `$1, $2`. Follow the existing positional style for consistency and driver compatibility; this is the only option lib/pq supports.

## File map

Backend — create:
- `server/migrations/0008_add_webauthn.sql` — user handle column + credentials table
- `server/internal/db/webauthn.go` — `WebAuthnStore` (handle + credential persistence)
- `server/internal/db/webauthn_test.go` — integration tests (`integrationTest` tag)
- `server/internal/webauthn/user.go` — `webauthn.User` adapter + credential conversion
- `server/internal/webauthn/session.go` — `SessionStore` interface + `MemStore` fake
- `server/internal/webauthn/dynamo.go` — DynamoDB `SessionStore` implementation
- `server/internal/webauthn/service.go` — `Service` wrapping go-webauthn
- `server/internal/webauthn/service_test.go` — service unit tests (with `MemStore`)
- `server/internal/handlers/webauthn.go` — `WebAuthnHandler`
- `server/internal/handlers/webauthn_test.go` — handler tests (with fakes)

Backend — modify:
- `server/go.mod` / `server/go.sum` — add dependency
- `server/internal/handlers/router.go` — register six routes
- `server/handler.go` — construct stores/service/handler, pass to router
- `server/handler.go` (`validateConfig`) — require the WebAuthn RP env vars

Frontend — create:
- `ui/src/services/webauthn.js` — base64url helpers
- `ui/src/services/webauthn.test.js` — helper tests
- `ui/src/composables/usePasskeys.js` — enrollment + management calls
- `ui/src/components/AccountPanel.vue` — Account/Security panel
- `ui/src/components/PasskeyPrompt.vue` — post-registration prompt

Frontend — modify:
- `ui/src/services/api.js` — six passkey API calls
- `ui/src/services/api.test.js` — cover the new calls
- `ui/src/components/LoginForm.vue` — conditional-UI autofill
- `ui/src/App.vue` — mount AccountPanel + PasskeyPrompt entry points

Infra (separate `../infra` repo) — modify:
- `tf/modules/nutrits/main.tf` — DynamoDB `webauthn-sessions` table, IAM, six API Gateway routes + CORS, RP env vars

---

## Task 1: Add and pin the go-webauthn dependency

**Files:**
- Modify: `server/go.mod`, `server/go.sum`

- [ ] **Step 1: Add the dependency**

Run from `server/`:
```bash
go get github.com/go-webauthn/webauthn@latest
```
Expected: `go.mod`/`go.sum` updated with `github.com/go-webauthn/webauthn` and its transitive deps (`github.com/go-webauthn/x`, `github.com/golang-jwt/jwt/v5` already present, `github.com/fxamacker/cbor/v2`).

- [ ] **Step 2: Verify the API surface you will code against**

The library's exact signatures shift between versions. Confirm the ones this plan relies on before writing code:
```bash
go doc github.com/go-webauthn/webauthn/webauthn WebAuthn
go doc github.com/go-webauthn/webauthn/webauthn Credential
go doc github.com/go-webauthn/webauthn/webauthn SessionData
go doc github.com/go-webauthn/webauthn/webauthn.WebAuthn BeginRegistration
go doc github.com/go-webauthn/webauthn/webauthn.WebAuthn CreateCredential
go doc github.com/go-webauthn/webauthn/webauthn.WebAuthn BeginDiscoverableLogin
go doc github.com/go-webauthn/webauthn/webauthn.WebAuthn ValidateDiscoverableLogin
go doc github.com/go-webauthn/webauthn/protocol ParseCredentialCreationResponseBody
go doc github.com/go-webauthn/webauthn/protocol ParseCredentialRequestResponseBody
```
Expected: the `webauthn.User` interface requires `WebAuthnID`, `WebAuthnName`, `WebAuthnDisplayName`, `WebAuthnCredentials`. If this version also requires `WebAuthnIcon() string`, add that method (returning `""`) to the `User` type in Task 4. If `CreateCredential`/`ValidateDiscoverableLogin` are named differently in this version (e.g. `FinishRegistration` taking `*http.Request`), adapt Task 6 to the parse-then-validate variants shown by `go doc`.

- [ ] **Step 3: Confirm the module builds**

Run: `go build ./...`
Expected: builds clean (no code uses the library yet; this just verifies the dependency graph resolves).

- [ ] **Step 4: Commit**

```bash
git add server/go.mod server/go.sum
git commit -m "build: add go-webauthn dependency"
```

---

## Task 2: Database migration

**Files:**
- Create: `server/migrations/0008_add_webauthn.sql`

- [ ] **Step 1: Write the migration**

Create `server/migrations/0008_add_webauthn.sql`:
```sql
-- Migration: 0008_add_webauthn
-- Description: Passkey (WebAuthn) support. A per-user discoverable-credential handle
-- on users, plus a table of enrolled credentials.

ALTER TABLE users ADD COLUMN IF NOT EXISTS webauthn_user_handle BYTEA;

CREATE TABLE IF NOT EXISTS webauthn_credentials (
    id               SERIAL PRIMARY KEY,
    user_id          INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    credential_id    BYTEA NOT NULL UNIQUE,
    public_key       BYTEA NOT NULL,
    attestation_type TEXT NOT NULL DEFAULT '',
    transports       JSONB NOT NULL DEFAULT '[]'::jsonb,
    aaguid           BYTEA,
    sign_count       BIGINT NOT NULL DEFAULT 0,
    backup_eligible  BOOLEAN NOT NULL DEFAULT false,
    backup_state     BOOLEAN NOT NULL DEFAULT false,
    name             TEXT,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at     TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_webauthn_credentials_user_id ON webauthn_credentials (user_id);
```

- [ ] **Step 2: Apply against a local DB to verify SQL is valid**

Run from `server/` (against the docker-compose Postgres or a scratch DB with `DB_*`/`DB_PASSWORD` set, `BEDROCK_MOCK_URL` set to force local mode):
```bash
go run ./cmd/migrate -dry-run
```
Expected: lists `0008_add_webauthn` as pending. Then apply:
```bash
go run ./cmd/migrate
```
Expected: applies without error; `\d webauthn_credentials` shows the table.

- [ ] **Step 3: Commit**

```bash
git add server/migrations/0008_add_webauthn.sql
git commit -m "feat: migration for webauthn credentials"
```

---

## Task 3: `db.WebAuthnStore`

**Files:**
- Create: `server/internal/db/webauthn.go`
- Test: `server/internal/db/webauthn_test.go`

- [ ] **Step 1: Write the store**

Create `server/internal/db/webauthn.go`:
```go
package db

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// WebAuthnCredential is a stored passkey credential, in driver-neutral primitive
// types (the internal/webauthn package converts to/from go-webauthn's Credential).
type WebAuthnCredential struct {
	ID              int
	UserID          int
	CredentialID    []byte
	PublicKey       []byte
	AttestationType string
	Transports      []string
	AAGUID          []byte
	SignCount       uint32
	BackupEligible  bool
	BackupState     bool
	Name            string
	CreatedAt       time.Time
	LastUsedAt      *time.Time
}

// WebAuthnStore persists passkey credentials and the per-user handle.
type WebAuthnStore struct {
	db *sql.DB
}

// NewWebAuthnStore creates a new WebAuthnStore.
func NewWebAuthnStore(db *sql.DB) *WebAuthnStore { return &WebAuthnStore{db: db} }

// EnsureUserHandle returns the user's WebAuthn handle, generating and persisting a
// random 16-byte handle on first use.
func (s *WebAuthnStore) EnsureUserHandle(ctx context.Context, userID int) ([]byte, error) {
	var handle []byte
	err := s.db.QueryRowContext(ctx,
		`SELECT webauthn_user_handle FROM users WHERE id = $1`, userID).Scan(&handle)
	if err != nil {
		return nil, fmt.Errorf("failed to read user handle: %w", err)
	}
	if len(handle) > 0 {
		return handle, nil
	}
	handle = make([]byte, 16)
	if _, err := rand.Read(handle); err != nil {
		return nil, fmt.Errorf("failed to generate user handle: %w", err)
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE users SET webauthn_user_handle = $1 WHERE id = $2`, handle, userID); err != nil {
		return nil, fmt.Errorf("failed to persist user handle: %w", err)
	}
	return handle, nil
}

// UserByHandle returns the user id and email for a WebAuthn handle.
func (s *WebAuthnStore) UserByHandle(ctx context.Context, handle []byte) (userID int, email string, err error) {
	err = s.db.QueryRowContext(ctx,
		`SELECT id, email FROM users WHERE webauthn_user_handle = $1`, handle).
		Scan(&userID, &email)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", sql.ErrNoRows
	}
	if err != nil {
		return 0, "", fmt.Errorf("failed to look up user by handle: %w", err)
	}
	return userID, email, nil
}

// CreateCredential inserts a new credential for the user.
func (s *WebAuthnStore) CreateCredential(ctx context.Context, c WebAuthnCredential) (int, error) {
	transports, err := json.Marshal(c.Transports)
	if err != nil {
		return 0, fmt.Errorf("failed to encode transports: %w", err)
	}
	var name any
	if c.Name != "" {
		name = c.Name
	}
	var id int
	err = s.db.QueryRowContext(ctx, `
		INSERT INTO webauthn_credentials
			(user_id, credential_id, public_key, attestation_type, transports,
			 aaguid, sign_count, backup_eligible, backup_state, name)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id`,
		c.UserID, c.CredentialID, c.PublicKey, c.AttestationType, transports,
		c.AAGUID, int64(c.SignCount), c.BackupEligible, c.BackupState, name).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("failed to insert credential: %w", err)
	}
	return id, nil
}

// ListByUser returns the user's credentials, newest first.
func (s *WebAuthnStore) ListByUser(ctx context.Context, userID int) ([]WebAuthnCredential, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, user_id, credential_id, public_key, attestation_type, transports,
		       aaguid, sign_count, backup_eligible, backup_state, name, created_at, last_used_at
		FROM webauthn_credentials WHERE user_id = $1 ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to query credentials: %w", err)
	}
	defer rows.Close()
	return scanCredentials(rows)
}

// ListByHandle returns the credentials belonging to the user with the given handle.
func (s *WebAuthnStore) ListByHandle(ctx context.Context, handle []byte) ([]WebAuthnCredential, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.user_id, c.credential_id, c.public_key, c.attestation_type, c.transports,
		       c.aaguid, c.sign_count, c.backup_eligible, c.backup_state, c.name, c.created_at, c.last_used_at
		FROM webauthn_credentials c
		JOIN users u ON u.id = c.user_id
		WHERE u.webauthn_user_handle = $1
		ORDER BY c.created_at DESC`, handle)
	if err != nil {
		return nil, fmt.Errorf("failed to query credentials by handle: %w", err)
	}
	defer rows.Close()
	return scanCredentials(rows)
}

// UpdateSignCount bumps the stored sign count and last_used_at for a credential.
func (s *WebAuthnStore) UpdateSignCount(ctx context.Context, credentialID []byte, signCount uint32) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE webauthn_credentials SET sign_count = $1, last_used_at = now()
		WHERE credential_id = $2`, int64(signCount), credentialID)
	if err != nil {
		return fmt.Errorf("failed to update sign count: %w", err)
	}
	return nil
}

// Delete removes one of the user's credentials, returning whether a row was deleted.
func (s *WebAuthnStore) Delete(ctx context.Context, userID, id int) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM webauthn_credentials WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return false, fmt.Errorf("failed to delete credential: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("failed to read rows affected: %w", err)
	}
	return n > 0, nil
}

func scanCredentials(rows *sql.Rows) ([]WebAuthnCredential, error) {
	var out []WebAuthnCredential
	for rows.Next() {
		var c WebAuthnCredential
		var transports []byte
		var signCount int64
		var name sql.NullString
		var lastUsed sql.NullTime
		if err := rows.Scan(&c.ID, &c.UserID, &c.CredentialID, &c.PublicKey, &c.AttestationType,
			&transports, &c.AAGUID, &signCount, &c.BackupEligible, &c.BackupState,
			&name, &c.CreatedAt, &lastUsed); err != nil {
			return nil, fmt.Errorf("failed to scan credential: %w", err)
		}
		c.SignCount = uint32(signCount)
		c.Name = name.String
		if lastUsed.Valid {
			t := lastUsed.Time
			c.LastUsedAt = &t
		}
		if len(transports) > 0 {
			if err := json.Unmarshal(transports, &c.Transports); err != nil {
				return nil, fmt.Errorf("failed to decode transports: %w", err)
			}
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed iterating credentials: %w", err)
	}
	return out, nil
}
```

- [ ] **Step 2: Write integration tests**

Create `server/internal/db/webauthn_test.go`. Mirror the setup used by the existing DB integration tests (`users_targets_test.go`) for opening the DB and the `integrationTest` build tag:
```go
//go:build integrationTest

package db

import (
	"context"
	"testing"
)

func TestWebAuthnStore_HandleAndCredentialRoundTrip(t *testing.T) {
	ctx := context.Background()
	database := openTestDB(t)          // reuse the existing test helper (see users_targets_test.go)
	users := NewUsersStore(database)
	store := NewWebAuthnStore(database)

	user, err := users.Create("passkey@example.com", "x", "Pass", "Key")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	handle, err := store.EnsureUserHandle(ctx, user.ID)
	if err != nil || len(handle) != 16 {
		t.Fatalf("ensure handle: %v handle=%x", err, handle)
	}
	handle2, err := store.EnsureUserHandle(ctx, user.ID)
	if err != nil || string(handle2) != string(handle) {
		t.Fatalf("handle not stable: %v", err)
	}

	id, err := store.CreateCredential(ctx, WebAuthnCredential{
		UserID:       user.ID,
		CredentialID: []byte("cred-1"),
		PublicKey:    []byte("pub"),
		Transports:   []string{"internal", "hybrid"},
		SignCount:    0,
		Name:         "Laptop",
	})
	if err != nil || id == 0 {
		t.Fatalf("create credential: %v", err)
	}

	byHandle, err := store.ListByHandle(ctx, handle)
	if err != nil || len(byHandle) != 1 || string(byHandle[0].CredentialID) != "cred-1" {
		t.Fatalf("list by handle: %v %+v", err, byHandle)
	}
	if len(byHandle[0].Transports) != 2 {
		t.Fatalf("transports not round-tripped: %+v", byHandle[0].Transports)
	}

	if err := store.UpdateSignCount(ctx, []byte("cred-1"), 5); err != nil {
		t.Fatalf("update sign count: %v", err)
	}
	byUser, err := store.ListByUser(ctx, user.ID)
	if err != nil || byUser[0].SignCount != 5 || byUser[0].LastUsedAt == nil {
		t.Fatalf("sign count/last used not updated: %v %+v", err, byUser)
	}

	deleted, err := store.Delete(ctx, user.ID, id)
	if err != nil || !deleted {
		t.Fatalf("delete: %v deleted=%v", err, deleted)
	}
}
```
Note: if `users_targets_test.go` names its DB helper differently than `openTestDB`, use that name. Read `server/internal/db/users_targets_test.go` first and match its exact setup/skip logic.

- [ ] **Step 3: Run the integration test**

Run from `server/` (with a live test Postgres configured the way the existing integration tests expect):
```bash
go test -tags integrationTest -run TestWebAuthnStore ./internal/db/ -v
```
Expected: PASS. (If no DB is available in this environment, at minimum run `go build ./internal/db/` to confirm it compiles, and note the integration test must be run where Postgres is reachable.)

- [ ] **Step 4: Commit**

```bash
git add server/internal/db/webauthn.go server/internal/db/webauthn_test.go
git commit -m "feat: webauthn credential store"
```

---

## Task 4: `webauthn.User` adapter + credential conversion

**Files:**
- Create: `server/internal/webauthn/user.go`

- [ ] **Step 1: Write the adapter**

Create `server/internal/webauthn/user.go`:
```go
// Package webauthn wraps go-webauthn for passkey registration and login.
package webauthn

import (
	"github.com/go-webauthn/webauthn/protocol"
	walib "github.com/go-webauthn/webauthn/webauthn"

	"github.com/mr_mattr/nutrits/server/internal/db"
)

// User adapts our user + stored credentials to the go-webauthn User interface.
type User struct {
	Handle      []byte
	Email       string
	Display     string
	Credentials []walib.Credential
}

// WebAuthnID returns the discoverable-credential user handle.
func (u *User) WebAuthnID() []byte { return u.Handle }

// WebAuthnName returns a human-facing identifier (the email).
func (u *User) WebAuthnName() string { return u.Email }

// WebAuthnDisplayName returns the display name.
func (u *User) WebAuthnDisplayName() string {
	if u.Display != "" {
		return u.Display
	}
	return u.Email
}

// WebAuthnCredentials returns the user's enrolled credentials.
func (u *User) WebAuthnCredentials() []walib.Credential { return u.Credentials }

// NewUser builds a go-webauthn user from a handle, email, and stored credentials.
func NewUser(handle []byte, email, display string, stored []db.WebAuthnCredential) *User {
	creds := make([]walib.Credential, 0, len(stored))
	for _, c := range stored {
		creds = append(creds, FromStored(c))
	}
	return &User{Handle: handle, Email: email, Display: display, Credentials: creds}
}

// FromStored converts a DB credential into a go-webauthn Credential.
func FromStored(c db.WebAuthnCredential) walib.Credential {
	transports := make([]protocol.AuthenticatorTransport, 0, len(c.Transports))
	for _, t := range c.Transports {
		transports = append(transports, protocol.AuthenticatorTransport(t))
	}
	return walib.Credential{
		ID:              c.CredentialID,
		PublicKey:       c.PublicKey,
		AttestationType: c.AttestationType,
		Transport:       transports,
		Flags: walib.CredentialFlags{
			BackupEligible: c.BackupEligible,
			BackupState:    c.BackupState,
		},
		Authenticator: walib.Authenticator{
			AAGUID:    c.AAGUID,
			SignCount: c.SignCount,
		},
	}
}

// ToStored converts a go-webauthn Credential into a DB credential for a user.
func ToStored(userID int, name string, c *walib.Credential) db.WebAuthnCredential {
	transports := make([]string, 0, len(c.Transport))
	for _, t := range c.Transport {
		transports = append(transports, string(t))
	}
	return db.WebAuthnCredential{
		UserID:          userID,
		CredentialID:    c.ID,
		PublicKey:       c.PublicKey,
		AttestationType: c.AttestationType,
		Transports:      transports,
		AAGUID:          c.Authenticator.AAGUID,
		SignCount:       c.Authenticator.SignCount,
		BackupEligible:  c.Flags.BackupEligible,
		BackupState:     c.Flags.BackupState,
		Name:            name,
	}
}
```
Note: this uses `protocol.AuthenticatorTransport` as `walib.Credential.Transport`'s element type. Confirm that against the `go doc webauthn Credential` output from Task 1; if this version names the field or type differently, adjust the conversion accordingly.

- [ ] **Step 2: Verify it compiles**

Run: `go build ./internal/webauthn/`
Expected: builds (types match go-webauthn). Fix field names if `go doc` from Task 1 showed different names.

- [ ] **Step 3: Commit**

```bash
git add server/internal/webauthn/user.go
git commit -m "feat: webauthn user adapter and credential conversion"
```

---

## Task 5: `SessionStore` interface + in-memory fake

**Files:**
- Create: `server/internal/webauthn/session.go`

- [ ] **Step 1: Write the interface and fake**

Create `server/internal/webauthn/session.go`:
```go
package webauthn

import (
	"context"
	"sync"

	walib "github.com/go-webauthn/webauthn/webauthn"
)

// Session is the persisted WebAuthn ceremony state, keyed by an opaque id.
type Session struct {
	Data   walib.SessionData `json:"data"`
	Type   string            `json:"type"`    // "register" | "login"
	UserID int               `json:"user_id"` // 0 for discoverable login
}

// SessionStore persists ceremony state between the begin and finish steps.
type SessionStore interface {
	// Put stores session data under id with a TTL, returning any error.
	Put(ctx context.Context, id string, s Session) error
	// Take atomically loads and deletes the session (single-use). Returns
	// (Session, true, nil) when found, (_, false, nil) when absent/expired.
	Take(ctx context.Context, id string) (Session, bool, error)
}

// MemStore is an in-memory SessionStore for tests.
type MemStore struct {
	mu sync.Mutex
	m  map[string]Session
}

// NewMemStore creates an empty in-memory store.
func NewMemStore() *MemStore { return &MemStore{m: map[string]Session{}} }

// Put stores the session.
func (s *MemStore) Put(_ context.Context, id string, sess Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[id] = sess
	return nil
}

// Take loads and deletes the session.
func (s *MemStore) Take(_ context.Context, id string) (Session, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.m[id]
	delete(s.m, id)
	return sess, ok, nil
}
```

- [ ] **Step 2: Verify it compiles**

Run: `go build ./internal/webauthn/`
Expected: builds.

- [ ] **Step 3: Commit**

```bash
git add server/internal/webauthn/session.go
git commit -m "feat: webauthn session store interface and fake"
```

---

## Task 6: `Service` wrapping go-webauthn

**Files:**
- Create: `server/internal/webauthn/service.go`
- Create: `server/internal/webauthn/dynamo.go`
- Test: `server/internal/webauthn/service_test.go`

- [ ] **Step 1: Write the service**

Create `server/internal/webauthn/service.go`:
```go
package webauthn

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/go-webauthn/webauthn/protocol"
	walib "github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
)

// Service wraps go-webauthn and the session store.
type Service struct {
	wa       *walib.WebAuthn
	sessions SessionStore
}

// NewService constructs a Service from the WEBAUTHN_RP_* environment variables.
func NewService(sessions SessionStore) (*Service, error) {
	rpID := os.Getenv("WEBAUTHN_RP_ID")
	origins := os.Getenv("WEBAUTHN_RP_ORIGINS")
	display := os.Getenv("WEBAUTHN_RP_DISPLAY_NAME")
	if rpID == "" || origins == "" || display == "" {
		return nil, fmt.Errorf("WEBAUTHN_RP_ID, WEBAUTHN_RP_ORIGINS and WEBAUTHN_RP_DISPLAY_NAME must be set")
	}
	wa, err := walib.New(&walib.Config{
		RPID:          rpID,
		RPDisplayName: display,
		RPOrigins:     strings.Split(origins, ","),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to init webauthn: %w", err)
	}
	return &Service{wa: wa, sessions: sessions}, nil
}

// BeginRegistration starts enrolling a passkey for a logged-in user. It returns the
// creation options to send to the browser and an opaque session id.
func (s *Service) BeginRegistration(ctx context.Context, u *User, userID int) (*protocol.CredentialCreation, string, error) {
	// Require a resident/discoverable credential so usernameless login works.
	opts, session, err := s.wa.BeginRegistration(u,
		walib.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
	)
	if err != nil {
		return nil, "", fmt.Errorf("begin registration: %w", err)
	}
	id := uuid.NewString()
	if err := s.sessions.Put(ctx, id, Session{Data: *session, Type: "register", UserID: userID}); err != nil {
		return nil, "", fmt.Errorf("store session: %w", err)
	}
	return opts, id, nil
}

// FinishRegistration validates the attestation and returns the new credential.
func (s *Service) FinishRegistration(ctx context.Context, u *User, sessionID string, credential []byte) (*walib.Credential, int, error) {
	sess, ok, err := s.sessions.Take(ctx, sessionID)
	if err != nil {
		return nil, 0, fmt.Errorf("take session: %w", err)
	}
	if !ok || sess.Type != "register" {
		return nil, 0, ErrSession
	}
	parsed, err := protocol.ParseCredentialCreationResponseBody(bytes.NewReader(credential))
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %v", ErrCeremony, err)
	}
	cred, err := s.wa.CreateCredential(u, sess.Data, parsed)
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %v", ErrCeremony, err)
	}
	return cred, sess.UserID, nil
}

// BeginLogin starts a usernameless (discoverable) login ceremony.
func (s *Service) BeginLogin(ctx context.Context) (*protocol.CredentialAssertion, string, error) {
	opts, session, err := s.wa.BeginDiscoverableLogin()
	if err != nil {
		return nil, "", fmt.Errorf("begin login: %w", err)
	}
	id := uuid.NewString()
	if err := s.sessions.Put(ctx, id, Session{Data: *session, Type: "login"}); err != nil {
		return nil, "", fmt.Errorf("store session: %w", err)
	}
	return opts, id, nil
}

// UserHandler resolves (rawID, userHandle) to the matching go-webauthn user.
type UserHandler func(rawID, userHandle []byte) (walib.User, error)

// FinishLogin validates the assertion. The lookup resolves the user from the
// returned user handle; it must return the SAME user object whose credential matches.
func (s *Service) FinishLogin(ctx context.Context, sessionID string, credential []byte, lookup UserHandler) (*walib.Credential, error) {
	sess, ok, err := s.sessions.Take(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("take session: %w", err)
	}
	if !ok || sess.Type != "login" {
		return nil, ErrSession
	}
	parsed, err := protocol.ParseCredentialRequestResponseBody(bytes.NewReader(credential))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCeremony, err)
	}
	cred, err := s.wa.ValidateDiscoverableLogin(walib.DiscoverableUserHandler(lookup), sess.Data, parsed)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCeremony, err)
	}
	return cred, nil
}
```
Add the sentinel errors in the same file (or `errors.go`):
```go
import "errors"

// ErrSession indicates a missing, expired, or already-consumed ceremony session.
var ErrSession = errors.New("webauthn session not found")

// ErrCeremony indicates the attestation/assertion failed verification.
var ErrCeremony = errors.New("webauthn ceremony failed")
```
Note: reconcile `WithResidentKeyRequirement`, `DiscoverableUserHandler`, and the `BeginDiscoverableLogin`/`ValidateDiscoverableLogin` signatures with the `go doc` output from Task 1 — option-helper names occasionally differ by version. If `DiscoverableUserHandler` is not a named type in this version, `ValidateDiscoverableLogin` takes the bare `func(rawID, userHandle []byte) (walib.User, error)` directly; pass `lookup` as-is.

- [ ] **Step 2: Write the DynamoDB store**

Create `server/internal/webauthn/dynamo.go`:
```go
package webauthn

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

const sessionTTL = 5 * time.Minute

// DynamoStore is a DynamoDB-backed SessionStore with TTL.
type DynamoStore struct {
	client    *dynamodb.Client
	tableName string
}

// NewDynamoStore creates a DynamoStore. Table name comes from
// WEBAUTHN_SESSIONS_TABLE (default "nutrits-webauthn-sessions").
func NewDynamoStore(client *dynamodb.Client) *DynamoStore {
	table := os.Getenv("WEBAUTHN_SESSIONS_TABLE")
	if table == "" {
		table = "nutrits-webauthn-sessions"
	}
	return &DynamoStore{client: client, tableName: table}
}

// Put stores the session with a TTL.
func (s *DynamoStore) Put(ctx context.Context, id string, sess Session) error {
	data, err := json.Marshal(sess)
	if err != nil {
		return fmt.Errorf("encode session: %w", err)
	}
	_, err = s.client.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(s.tableName),
		Item: map[string]types.AttributeValue{
			"session_id": &types.AttributeValueMemberS{Value: id},
			"data":       &types.AttributeValueMemberS{Value: string(data)},
			"expires_at": &types.AttributeValueMemberN{Value: strconv.FormatInt(time.Now().Add(sessionTTL).Unix(), 10)},
		},
	})
	if err != nil {
		return fmt.Errorf("put session: %w", err)
	}
	return nil
}

// Take loads and deletes the session (single-use).
func (s *DynamoStore) Take(ctx context.Context, id string) (Session, bool, error) {
	out, err := s.client.DeleteItem(ctx, &dynamodb.DeleteItemInput{
		TableName:    aws.String(s.tableName),
		Key:          map[string]types.AttributeValue{"session_id": &types.AttributeValueMemberS{Value: id}},
		ReturnValues: types.ReturnValueAllOld,
	})
	if err != nil {
		return Session{}, false, fmt.Errorf("take session: %w", err)
	}
	raw, ok := out.Attributes["data"].(*types.AttributeValueMemberS)
	if !ok {
		return Session{}, false, nil
	}
	// TTL deletion is not instantaneous; treat an expired-but-present row as absent.
	if exp, ok := out.Attributes["expires_at"].(*types.AttributeValueMemberN); ok {
		if unix, perr := strconv.ParseInt(exp.Value, 10, 64); perr == nil && time.Now().Unix() > unix {
			return Session{}, false, nil
		}
	}
	var sess Session
	if err := json.Unmarshal([]byte(raw.Value), &sess); err != nil {
		return Session{}, false, fmt.Errorf("decode session: %w", err)
	}
	return sess, true, nil
}
```

- [ ] **Step 3: Write service unit tests**

Create `server/internal/webauthn/service_test.go`:
```go
package webauthn

import (
	"context"
	"testing"
)

// A missing/absent session id is reported as ErrSession, not a generic error.
func TestFinishRegistration_MissingSession(t *testing.T) {
	svc := &Service{sessions: NewMemStore()} // wa unused on this path
	_, _, err := svc.FinishRegistration(context.Background(), &User{}, "nope", []byte(`{}`))
	if err != ErrSession {
		t.Fatalf("want ErrSession, got %v", err)
	}
}

// A session is single-use: Take removes it so a replay sees ErrSession.
func TestSession_SingleUse(t *testing.T) {
	store := NewMemStore()
	ctx := context.Background()
	if err := store.Put(ctx, "abc", Session{Type: "login"}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := store.Take(ctx, "abc"); !ok {
		t.Fatal("first take should find session")
	}
	if _, ok, _ := store.Take(ctx, "abc"); ok {
		t.Fatal("second take should not find session (single-use)")
	}
}

// Wrong ceremony type is rejected.
func TestFinishLogin_WrongType(t *testing.T) {
	store := NewMemStore()
	ctx := context.Background()
	_ = store.Put(ctx, "s1", Session{Type: "register"})
	svc := &Service{sessions: store}
	_, err := svc.FinishLogin(ctx, "s1", []byte(`{}`), nil)
	if err != ErrSession {
		t.Fatalf("want ErrSession for wrong type, got %v", err)
	}
}
```
Full end-to-end attestation/assertion verification requires a virtual authenticator; that is covered by the frontend/manual testing and the handler tests. These unit tests lock the session lifecycle and error mapping that the handlers depend on.

- [ ] **Step 4: Run the tests**

Run: `go test ./internal/webauthn/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/webauthn/service.go server/internal/webauthn/dynamo.go server/internal/webauthn/service_test.go
git commit -m "feat: webauthn service and dynamodb session store"
```

---

## Task 7: `WebAuthnHandler`

**Files:**
- Create: `server/internal/handlers/webauthn.go`
- Test: `server/internal/handlers/webauthn_test.go`

- [ ] **Step 1: Write the handler**

Create `server/internal/handlers/webauthn.go`:
```go
package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	waservice "github.com/mr_mattr/nutrits/server/internal/webauthn"

	walib "github.com/go-webauthn/webauthn/webauthn"

	"github.com/mr_mattr/nutrits/server/internal/db"
	"github.com/mr_mattr/nutrits/server/internal/middleware"
	"github.com/mr_mattr/nutrits/server/models"
)

const maxPasskeyNameLength = 100

// webAuthnCredentials is the DB subset the handler depends on.
type webAuthnCredentials interface {
	EnsureUserHandle(ctx context.Context, userID int) ([]byte, error)
	UserByHandle(ctx context.Context, handle []byte) (int, string, error)
	CreateCredential(ctx context.Context, c db.WebAuthnCredential) (int, error)
	ListByUser(ctx context.Context, userID int) ([]db.WebAuthnCredential, error)
	ListByHandle(ctx context.Context, handle []byte) ([]db.WebAuthnCredential, error)
	UpdateSignCount(ctx context.Context, credentialID []byte, signCount uint32) error
	Delete(ctx context.Context, userID, id int) (bool, error)
}

// userLookup is the UsersStore subset used to resolve the email for registration.
type userLookup interface {
	GetByEmail(email string) (*models.User, string, error)
}

// WebAuthnHandler handles passkey registration and login.
type WebAuthnHandler struct {
	svc   *waservice.Service
	creds webAuthnCredentials
	users *db.UsersStore
}

// NewWebAuthnHandler creates a WebAuthnHandler.
func NewWebAuthnHandler(svc *waservice.Service, creds webAuthnCredentials, users *db.UsersStore) *WebAuthnHandler {
	return &WebAuthnHandler{svc: svc, creds: creds, users: users}
}

type finishRequest struct {
	SessionID  string          `json:"session_id"`
	Name       string          `json:"name"`
	Credential json.RawMessage `json:"credential"`
}

// RegisterBegin starts enrolling a passkey for the logged-in user.
func (h *WebAuthnHandler) RegisterBegin(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	userID := middleware.GetUserID(ctx)

	user, _, err := h.users.GetByID(userID) // see note below
	if err != nil {
		logger.Error("Failed to load user for passkey registration", "error", err)
		Error(w, http.StatusInternalServerError, "Registration failed")
		return
	}
	handle, err := h.creds.EnsureUserHandle(ctx, userID)
	if err != nil {
		logger.Error("Failed to ensure user handle", "error", err)
		Error(w, http.StatusInternalServerError, "Registration failed")
		return
	}
	stored, err := h.creds.ListByUser(ctx, userID)
	if err != nil {
		logger.Error("Failed to list credentials", "error", err)
		Error(w, http.StatusInternalServerError, "Registration failed")
		return
	}
	waUser := waservice.NewUser(handle, user.Email, displayName(user), stored)
	opts, sessionID, err := h.svc.BeginRegistration(ctx, waUser, userID)
	if err != nil {
		logger.Error("Failed to begin passkey registration", "error", err)
		Error(w, http.StatusInternalServerError, "Registration failed")
		return
	}
	JSON(w, http.StatusOK, map[string]any{"session_id": sessionID, "options": opts})
}

// RegisterFinish stores the newly attested credential.
func (h *WebAuthnHandler) RegisterFinish(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	userID := middleware.GetUserID(ctx)

	var req finishRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if len(req.Name) > maxPasskeyNameLength {
		Error(w, http.StatusBadRequest, "Passkey name too long")
		return
	}
	user, _, err := h.users.GetByID(userID)
	if err != nil {
		Error(w, http.StatusInternalServerError, "Registration failed")
		return
	}
	handle, err := h.creds.EnsureUserHandle(ctx, userID)
	if err != nil {
		Error(w, http.StatusInternalServerError, "Registration failed")
		return
	}
	stored, err := h.creds.ListByUser(ctx, userID)
	if err != nil {
		Error(w, http.StatusInternalServerError, "Registration failed")
		return
	}
	waUser := waservice.NewUser(handle, user.Email, displayName(user), stored)
	cred, _, err := h.svc.FinishRegistration(ctx, waUser, req.SessionID, req.Credential)
	if err != nil {
		logger.Warn("Passkey registration failed", "error", err)
		Error(w, http.StatusBadRequest, "Passkey registration failed")
		return
	}
	if _, err := h.creds.CreateCredential(ctx, waservice.ToStored(userID, req.Name, cred)); err != nil {
		logger.Error("Failed to persist credential", "error", err)
		Error(w, http.StatusInternalServerError, "Registration failed")
		return
	}
	JSON(w, http.StatusCreated, map[string]string{"message": "Passkey registered"})
}

// LoginBegin starts a usernameless login ceremony.
func (h *WebAuthnHandler) LoginBegin(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	opts, sessionID, err := h.svc.BeginLogin(ctx)
	if err != nil {
		logger.Error("Failed to begin passkey login", "error", err)
		Error(w, http.StatusInternalServerError, "Login failed")
		return
	}
	JSON(w, http.StatusOK, map[string]any{"session_id": sessionID, "options": opts})
}

// LoginFinish verifies the assertion and issues a JWT.
func (h *WebAuthnHandler) LoginFinish(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)

	var req finishRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	var matchedUserID int
	var matchedEmail string
	lookup := func(rawID, userHandle []byte) (walib.User, error) {
		uid, email, err := h.creds.UserByHandle(ctx, userHandle)
		if err != nil {
			return nil, err
		}
		stored, err := h.creds.ListByHandle(ctx, userHandle)
		if err != nil {
			return nil, err
		}
		matchedUserID, matchedEmail = uid, email
		return waservice.NewUser(userHandle, email, email, stored), nil
	}

	cred, err := h.svc.FinishLogin(ctx, req.SessionID, req.Credential, lookup)
	if err != nil {
		logger.Warn("Passkey login failed", "error", err)
		Error(w, http.StatusUnauthorized, "Invalid credentials")
		return
	}
	if err := h.creds.UpdateSignCount(ctx, cred.ID, cred.Authenticator.SignCount); err != nil {
		logger.Warn("Failed to update sign count", "error", err)
	}
	token, err := middleware.GenerateJWT(matchedUserID)
	if err != nil {
		logger.Error("Failed to generate JWT", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to generate token")
		return
	}
	logger.Info("Passkey login success", "user_id", matchedUserID)
	user, _, err := h.users.GetByEmail(matchedEmail)
	if err != nil {
		Error(w, http.StatusInternalServerError, "Login failed")
		return
	}
	JSON(w, http.StatusOK, models.AuthResponse{Token: token, User: *user})
}

// List returns the caller's enrolled passkeys (metadata only).
func (h *WebAuthnHandler) List(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	userID := middleware.GetUserID(ctx)
	creds, err := h.creds.ListByUser(ctx, userID)
	if err != nil {
		logger.Error("Failed to list passkeys", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to list passkeys")
		return
	}
	type view struct {
		ID         int        `json:"id"`
		Name       string     `json:"name"`
		CreatedAt  time.Time  `json:"created_at"`
		LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	}
	out := make([]view, 0, len(creds))
	for _, c := range creds {
		out = append(out, view{ID: c.ID, Name: c.Name, CreatedAt: c.CreatedAt, LastUsedAt: c.LastUsedAt})
	}
	JSON(w, http.StatusOK, out)
}

// Delete revokes one of the caller's passkeys.
func (h *WebAuthnHandler) Delete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := middleware.GetLogger(ctx)
	userID := middleware.GetUserID(ctx)
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		Error(w, http.StatusBadRequest, "Invalid passkey id")
		return
	}
	found, err := h.creds.Delete(ctx, userID, id)
	if err != nil {
		logger.Error("Failed to delete passkey", "error", err)
		Error(w, http.StatusInternalServerError, "Failed to delete passkey")
		return
	}
	if !found {
		Error(w, http.StatusNotFound, "Passkey not found")
		return
	}
	JSON(w, http.StatusOK, map[string]string{"message": "Passkey removed"})
}

func displayName(u *models.User) string {
	if u.FirstName.Valid && u.FirstName.String != "" {
		return u.FirstName.String
	}
	return u.Email
}

var _ = errors.Is
var _ = sql.ErrNoRows
```

- [ ] **Step 2: Add the `GetByID` method the handler needs**

`UsersStore` has `GetByEmail` but not `GetByID`. Add to `server/internal/db/users.go`:
```go
// GetByID retrieves a user by primary key.
func (s *UsersStore) GetByID(id int) (*models.User, string, error) {
	var user models.User
	var passwordHash string
	err := s.db.QueryRow(`
		SELECT id, email, password_hash, first_name, last_name, goals, created_at
		FROM users WHERE id = $1`, id).
		Scan(&user.ID, &user.Email, &passwordHash, &user.FirstName, &user.LastName, &user.Goals, &user.CreatedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, "", sql.ErrNoRows
		}
		return nil, "", fmt.Errorf("failed to query user by id: %w", err)
	}
	return &user, passwordHash, nil
}
```
Then remove the unused `var _ = errors.Is` / `var _ = sql.ErrNoRows` guards from `webauthn.go` and drop any imports that end up unused (`errors`, `sql`) — run `goimports`/`go build` to settle imports.

- [ ] **Step 3: Write handler tests**

Create `server/internal/handlers/webauthn_test.go`:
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

type fakeCreds struct {
	deleted   bool
	deleteErr error
	list      []db.WebAuthnCredential
	gotUserID int
	gotID     int
}

func (f *fakeCreds) EnsureUserHandle(ctx context.Context, userID int) ([]byte, error) {
	return []byte("handle"), nil
}
func (f *fakeCreds) UserByHandle(ctx context.Context, h []byte) (int, string, error) {
	return 5, "a@b.c", nil
}
func (f *fakeCreds) CreateCredential(ctx context.Context, c db.WebAuthnCredential) (int, error) {
	return 1, nil
}
func (f *fakeCreds) ListByUser(ctx context.Context, userID int) ([]db.WebAuthnCredential, error) {
	f.gotUserID = userID
	return f.list, nil
}
func (f *fakeCreds) ListByHandle(ctx context.Context, h []byte) ([]db.WebAuthnCredential, error) {
	return f.list, nil
}
func (f *fakeCreds) UpdateSignCount(ctx context.Context, id []byte, n uint32) error { return nil }
func (f *fakeCreds) Delete(ctx context.Context, userID, id int) (bool, error) {
	f.gotUserID, f.gotID = userID, id
	return f.deleted, f.deleteErr
}

func TestWebAuthn_ListEmpty(t *testing.T) {
	fake := &fakeCreds{list: nil}
	h := &WebAuthnHandler{creds: fake}
	req := httptest.NewRequest("GET", "/webauthn/credentials", nil)
	req = req.WithContext(middleware.WithUserID(req.Context(), 5))
	rr := httptest.NewRecorder()
	h.List(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rr.Code)
	}
	if strings.TrimSpace(rr.Body.String()) != "[]" {
		t.Fatalf("want empty json array, got %s", rr.Body.String())
	}
	if fake.gotUserID != 5 {
		t.Fatalf("want userID 5, got %d", fake.gotUserID)
	}
}

func TestWebAuthn_DeleteNotFound(t *testing.T) {
	fake := &fakeCreds{deleted: false}
	h := &WebAuthnHandler{creds: fake}
	req := httptest.NewRequest("DELETE", "/webauthn/credentials/7", nil)
	req.SetPathValue("id", "7")
	req = req.WithContext(middleware.WithUserID(req.Context(), 5))
	rr := httptest.NewRecorder()
	h.Delete(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("want 404, got %d", rr.Code)
	}
	if fake.gotID != 7 {
		t.Fatalf("want id 7, got %d", fake.gotID)
	}
}
```
Note: `List` and `Delete` don't touch `svc` or `users`, so a zero-value `WebAuthnHandler{creds: fake}` is sufficient for these tests. The full begin/finish flows are exercised by frontend + manual testing (they need a real authenticator).

- [ ] **Step 4: Run the tests**

Run: `go test ./internal/handlers/ -run TestWebAuthn -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add server/internal/handlers/webauthn.go server/internal/handlers/webauthn_test.go server/internal/db/users.go
git commit -m "feat: webauthn http handlers"
```

---

## Task 8: Wire routes and app construction

**Files:**
- Modify: `server/internal/handlers/router.go`
- Modify: `server/handler.go`

- [ ] **Step 1: Add the handler parameter to the router**

In `server/internal/handlers/router.go`, add `webAuthnHandler *WebAuthnHandler` to `NewRouter`'s signature (after `tokensHandler`), and register the routes. Add to the public block:
```go
	mux.HandleFunc("POST /webauthn/login/begin", webAuthnHandler.LoginBegin)
	mux.HandleFunc("POST /webauthn/login/finish", webAuthnHandler.LoginFinish)
```
Add to the protected block:
```go
	mux.Handle("POST /webauthn/register/begin", middleware.Auth(http.HandlerFunc(webAuthnHandler.RegisterBegin)))
	mux.Handle("POST /webauthn/register/finish", middleware.Auth(http.HandlerFunc(webAuthnHandler.RegisterFinish)))
	mux.Handle("GET /webauthn/credentials", middleware.Auth(http.HandlerFunc(webAuthnHandler.List)))
	mux.Handle("DELETE /webauthn/credentials/{id}", middleware.Auth(http.HandlerFunc(webAuthnHandler.Delete)))
```

- [ ] **Step 2: Construct the service, store, and handler in `NewApp`**

In `server/handler.go` `NewApp`, after the existing store construction, add:
```go
	webAuthnStore := db.NewWebAuthnStore(app.database)
	webAuthnSessions := webauthnpkg.NewDynamoStore(dynamoClient)
	webAuthnService, err := webauthnpkg.NewService(webAuthnSessions)
	if err != nil {
		return nil, fmt.Errorf("failed to init webauthn service: %w", err)
	}
	webAuthnHandler := handlers.NewWebAuthnHandler(webAuthnService, webAuthnStore, usersStore)
```
Add the import `webauthnpkg "github.com/mr_mattr/nutrits/server/internal/webauthn"`. Pass `webAuthnHandler` into the `handlers.NewRouter(...)` call (append it after `tokensHandler`, matching the new parameter position; keep `mcpHandler` last).

- [ ] **Step 3: Require the RP env vars in `validateConfig`**

In `server/handler.go` `validateConfig`, add to the always-required `requiredVars` map (alongside `JWT_SECRET`):
```go
		"WEBAUTHN_RP_ID":           os.Getenv("WEBAUTHN_RP_ID"),
		"WEBAUTHN_RP_ORIGINS":      os.Getenv("WEBAUTHN_RP_ORIGINS"),
		"WEBAUTHN_RP_DISPLAY_NAME": os.Getenv("WEBAUTHN_RP_DISPLAY_NAME"),
```

- [ ] **Step 4: Build and run the full server test suite**

Run from `server/`:
```bash
go build ./...
go test ./...
```
Expected: builds clean and all tests pass. Set the three `WEBAUTHN_RP_*` vars in the local/dev environment (and in `../infra/nutrits/dev` docker-compose) so `validateConfig` passes at startup.

- [ ] **Step 5: Commit**

```bash
git add server/internal/handlers/router.go server/handler.go
git commit -m "feat: wire webauthn routes and service"
```

---

## Task 9: Frontend base64url helpers + API calls

**Files:**
- Create: `ui/src/services/webauthn.js`
- Test: `ui/src/services/webauthn.test.js`
- Modify: `ui/src/services/api.js`
- Modify: `ui/src/services/api.test.js`

- [ ] **Step 1: Write the encoding helpers**

Create `ui/src/services/webauthn.js`:
```js
// Base64url <-> ArrayBuffer helpers for the WebAuthn binary fields.

export function base64urlToBuffer(base64url) {
  const padded = base64url.replace(/-/g, '+').replace(/_/g, '/')
    .padEnd(Math.ceil(base64url.length / 4) * 4, '=')
  const binary = atob(padded)
  const bytes = new Uint8Array(binary.length)
  for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i)
  return bytes.buffer
}

export function bufferToBase64url(buffer) {
  const bytes = new Uint8Array(buffer)
  let binary = ''
  for (let i = 0; i < bytes.length; i++) binary += String.fromCharCode(bytes[i])
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

// Convert server creation options (base64url strings) into the binary shape
// navigator.credentials.create() expects.
export function decodeCreationOptions(options) {
  const publicKey = { ...options.publicKey }
  publicKey.challenge = base64urlToBuffer(publicKey.challenge)
  publicKey.user = { ...publicKey.user, id: base64urlToBuffer(publicKey.user.id) }
  if (publicKey.excludeCredentials) {
    publicKey.excludeCredentials = publicKey.excludeCredentials.map((c) => ({
      ...c, id: base64urlToBuffer(c.id),
    }))
  }
  return publicKey
}

// Convert server request options into the shape navigator.credentials.get() expects.
export function decodeRequestOptions(options) {
  const publicKey = { ...options.publicKey }
  publicKey.challenge = base64urlToBuffer(publicKey.challenge)
  if (publicKey.allowCredentials) {
    publicKey.allowCredentials = publicKey.allowCredentials.map((c) => ({
      ...c, id: base64urlToBuffer(c.id),
    }))
  }
  return publicKey
}

// Serialize a PublicKeyCredential (create or get) into the JSON the server parses.
export function encodeCredential(cred) {
  const response = {}
  const r = cred.response
  if (r.attestationObject) {
    response.attestationObject = bufferToBase64url(r.attestationObject)
    response.clientDataJSON = bufferToBase64url(r.clientDataJSON)
  } else {
    response.authenticatorData = bufferToBase64url(r.authenticatorData)
    response.clientDataJSON = bufferToBase64url(r.clientDataJSON)
    response.signature = bufferToBase64url(r.signature)
    response.userHandle = r.userHandle ? bufferToBase64url(r.userHandle) : null
  }
  return {
    id: cred.id,
    rawId: bufferToBase64url(cred.rawId),
    type: cred.type,
    clientExtensionResults: cred.getClientExtensionResults ? cred.getClientExtensionResults() : {},
    response,
  }
}
```

- [ ] **Step 2: Write helper tests**

Create `ui/src/services/webauthn.test.js`:
```js
import { describe, it, expect } from 'vitest'
import { base64urlToBuffer, bufferToBase64url } from './webauthn'

describe('base64url helpers', () => {
  it('round-trips bytes', () => {
    const original = new Uint8Array([0, 1, 2, 250, 251, 252, 253, 254, 255])
    const encoded = bufferToBase64url(original.buffer)
    expect(encoded).not.toMatch(/[+/=]/) // url-safe, unpadded
    const decoded = new Uint8Array(base64urlToBuffer(encoded))
    expect(Array.from(decoded)).toEqual(Array.from(original))
  })

  it('decodes a known base64url value', () => {
    const decoded = new Uint8Array(base64urlToBuffer('aGVsbG8'))
    expect(new TextDecoder().decode(decoded)).toBe('hello')
  })
})
```

- [ ] **Step 3: Run the helper tests**

Run from `ui/`: `npx vitest run src/services/webauthn.test.js`
Expected: PASS.

- [ ] **Step 4: Add the API calls**

In `ui/src/services/api.js`, follow the existing exported-function style (the client already auto-attaches the JWT and correlation id). Add:
```js
export async function passkeyRegisterBegin() {
  const { data } = await apiClient.post('/webauthn/register/begin', {})
  return data
}

export async function passkeyRegisterFinish(sessionId, name, credential) {
  const { data } = await apiClient.post('/webauthn/register/finish', {
    session_id: sessionId, name, credential,
  })
  return data
}

export async function passkeyLoginBegin() {
  const { data } = await apiClient.post('/webauthn/login/begin', {})
  return data
}

export async function passkeyLoginFinish(sessionId, credential) {
  const { data } = await apiClient.post('/webauthn/login/finish', {
    session_id: sessionId, credential,
  })
  return data // { token, user }
}

export async function listPasskeys() {
  const { data } = await apiClient.get('/webauthn/credentials')
  return data
}

export async function deletePasskey(id) {
  await apiClient.delete(`/webauthn/credentials/${id}`)
}
```
Match the exact HTTP-client identifier used in `api.js` (it may be `apiClient`, `client`, or an axios instance — read the file and reuse its name/pattern). `passkeyLoginBegin`/`passkeyLoginFinish` must NOT require an auth token (they are the login path); confirm the client doesn't hard-fail when no token is present, matching how `loginUser` works.

- [ ] **Step 5: Extend api.test.js**

In `ui/src/services/api.test.js`, add a test that `passkeyLoginFinish` POSTs to `/webauthn/login/finish` with the session id and credential and returns `{token, user}`, mirroring the existing `loginUser` test's mocking approach.

- [ ] **Step 6: Run frontend tests**

Run from `ui/`: `npx vitest run src/services/`
Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add ui/src/services/webauthn.js ui/src/services/webauthn.test.js ui/src/services/api.js ui/src/services/api.test.js
git commit -m "feat: frontend webauthn helpers and api calls"
```

---

## Task 10: Conditional-UI autofill on the login form

**Files:**
- Modify: `ui/src/components/LoginForm.vue`

- [ ] **Step 1: Add the `usePasskeys` composable's login helper**

Create `ui/src/composables/usePasskeys.js`:
```js
import { passkeyLoginBegin, passkeyLoginFinish, passkeyRegisterBegin, passkeyRegisterFinish } from '../services/api'
import { decodeCreationOptions, decodeRequestOptions, encodeCredential } from '../services/webauthn'

// Starts a usernameless login. Pass an AbortSignal for conditional (autofill) UI.
export async function loginWithPasskey({ signal, conditional = false } = {}) {
  const begin = await passkeyLoginBegin()
  const publicKey = decodeRequestOptions(begin.options)
  const assertion = await navigator.credentials.get({
    publicKey,
    signal,
    mediation: conditional ? 'conditional' : 'optional',
  })
  if (!assertion) return null
  return passkeyLoginFinish(begin.session_id, encodeCredential(assertion))
}

// Enrolls a passkey for the logged-in user.
export async function enrollPasskey(name) {
  const begin = await passkeyRegisterBegin()
  const publicKey = decodeCreationOptions(begin.options)
  const cred = await navigator.credentials.create({ publicKey })
  return passkeyRegisterFinish(begin.session_id, name || '', encodeCredential(cred))
}

// True when the browser supports conditional-UI (autofill) passkeys.
export async function conditionalUiAvailable() {
  return !!(window.PublicKeyCredential
    && PublicKeyCredential.isConditionalMediationAvailable
    && await PublicKeyCredential.isConditionalMediationAvailable())
}
```

- [ ] **Step 2: Wire autofill into LoginForm**

In `ui/src/components/LoginForm.vue`:
- Add `autocomplete="username webauthn"` to the email `<input>`.
- In `setup`, import `onMounted`, `onUnmounted`, and the composable, plus the auth store's `login`.
```js
import { onMounted, onUnmounted } from 'vue'
import { loginWithPasskey, conditionalUiAvailable } from '../composables/usePasskeys'

let passkeyAbort = null
onMounted(async () => {
  if (!(await conditionalUiAvailable())) return
  passkeyAbort = new AbortController()
  try {
    const result = await loginWithPasskey({ signal: passkeyAbort.signal, conditional: true })
    if (result) {
      login(result.token, result.user) // match the auth store's login signature
      emit('login-success')
    }
  } catch (e) {
    if (e.name !== 'AbortError' && e.name !== 'NotAllowedError') {
      console.error('Passkey autofill failed:', e)
    }
  }
})
onUnmounted(() => passkeyAbort?.abort())
```
Read `ui/src/stores/auth.js` first to confirm the `login` action's exact signature (it may take `{token, user}` or `(token, user)`); the LoginForm already uses `useAuth().login` for password login, so reuse that exact call shape.

- [ ] **Step 3: Manual verification (documented; requires a browser + authenticator)**

Run the dev stack (`npm run dev` in `ui/`, backend via the infra `nutrits/dev` docker-compose) over HTTPS or `localhost` (WebAuthn requires a secure context; `localhost` counts). Confirm: focusing the email field on a browser with a saved passkey shows it in the autofill dropdown. This can't be unit-tested (no real authenticator); note it in the task's review.

- [ ] **Step 4: Run frontend lint + build**

Run from `ui/`:
```bash
npm run lint
npm run build
```
Expected: lint clean, build succeeds.

- [ ] **Step 5: Commit**

```bash
git add ui/src/composables/usePasskeys.js ui/src/components/LoginForm.vue
git commit -m "feat: passkey autofill on login form"
```

---

## Task 11: Post-registration passkey prompt

**Files:**
- Create: `ui/src/components/PasskeyPrompt.vue`
- Modify: `ui/src/components/LoginForm.vue` or `ui/src/App.vue` (whichever owns post-registration flow)

- [ ] **Step 1: Write the prompt component**

Create `ui/src/components/PasskeyPrompt.vue` — a small dismissible card with "Add a passkey for faster sign-in" and two buttons (Add / Not now). On Add, call `enrollPasskey(defaultName)` from `usePasskeys.js` and emit `done`; on error show a message; on Not now emit `dismiss`. Use a sensible default name like the device/browser (e.g. `navigator.userAgentData?.platform || 'This device'`). Follow the existing `base/BaseButton.vue` styling patterns.

```vue
<template>
  <div v-if="visible" class="passkey-prompt">
    <p class="pp-title">Add a passkey for faster sign-in</p>
    <p class="pp-sub">Use Face ID, Touch ID, or your device PIN next time.</p>
    <div class="pp-actions">
      <BaseButton :disabled="busy" @click="add">Add a passkey</BaseButton>
      <button class="pp-skip" :disabled="busy" @click="$emit('dismiss')">Not now</button>
    </div>
    <p v-if="error" class="pp-error">⚠️ {{ error }}</p>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import BaseButton from './base/BaseButton.vue'
import { enrollPasskey } from '../composables/usePasskeys'

defineProps({ visible: { type: Boolean, default: true } })
const emit = defineEmits(['done', 'dismiss'])
const busy = ref(false)
const error = ref('')

async function add() {
  busy.value = true
  error.value = ''
  try {
    await enrollPasskey(navigator.userAgentData?.platform || 'This device')
    emit('done')
  } catch (e) {
    if (e.name === 'NotAllowedError') { emit('dismiss'); return }
    error.value = 'Could not add a passkey. You can try again later in Account.'
  } finally {
    busy.value = false
  }
}
</script>
```

- [ ] **Step 2: Show it after successful registration**

In the component that owns registration success (LoginForm emits `login-success` after register; App.vue toggles to the main view), show `<PasskeyPrompt>` once, right after a *registration* (not a plain login). Track a flag (e.g. the registration path sets `showPasskeyPrompt.value = true`), and hide on `done`/`dismiss`. Keep it skippable and non-blocking.

- [ ] **Step 3: Lint + build**

Run from `ui/`: `npm run lint && npm run build`
Expected: clean.

- [ ] **Step 4: Commit**

```bash
git add ui/src/components/PasskeyPrompt.vue ui/src/components/LoginForm.vue ui/src/App.vue
git commit -m "feat: post-registration passkey prompt"
```

---

## Task 12: Account / Security panel

**Files:**
- Create: `ui/src/components/AccountPanel.vue`
- Modify: `ui/src/App.vue` (header entry point)

- [ ] **Step 1: Write the panel**

Create `ui/src/components/AccountPanel.vue` — a modal/sheet listing passkeys with add + remove:
```vue
<template>
  <div class="account-panel">
    <header class="ap-head">
      <h2>Passkeys</h2>
      <button class="ap-close" @click="$emit('close')">✕</button>
    </header>

    <ul class="ap-list">
      <li v-for="k in passkeys" :key="k.id" class="ap-item">
        <div>
          <div class="ap-name">{{ k.name || 'Passkey' }}</div>
          <div class="ap-meta">Added {{ formatDate(k.created_at) }}</div>
        </div>
        <button class="ap-remove" :disabled="busy" @click="remove(k.id)">Remove</button>
      </li>
      <li v-if="!passkeys.length" class="ap-empty">No passkeys yet.</li>
    </ul>

    <BaseButton :disabled="busy" @click="add">Add a passkey</BaseButton>
    <p v-if="error" class="ap-error">⚠️ {{ error }}</p>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import BaseButton from './base/BaseButton.vue'
import { listPasskeys, deletePasskey } from '../services/api'
import { enrollPasskey } from '../composables/usePasskeys'

defineEmits(['close'])
const passkeys = ref([])
const busy = ref(false)
const error = ref('')

function formatDate(s) { return new Date(s).toLocaleDateString() }

async function load() {
  try { passkeys.value = await listPasskeys() }
  catch (e) { error.value = 'Could not load passkeys.' }
}
onMounted(load)

async function add() {
  busy.value = true; error.value = ''
  try { await enrollPasskey(navigator.userAgentData?.platform || 'This device'); await load() }
  catch (e) { if (e.name !== 'NotAllowedError') error.value = 'Could not add a passkey.' }
  finally { busy.value = false }
}

async function remove(id) {
  busy.value = true; error.value = ''
  try { await deletePasskey(id); await load() }
  catch (e) { error.value = 'Could not remove passkey.' }
  finally { busy.value = false }
}
</script>
```

- [ ] **Step 2: Add a header entry point in App.vue**

There is no settings view today. Add a small gear/avatar button in the app header (near the logout control) that toggles a `showAccount` ref; render `<AccountPanel v-if="showAccount" @close="showAccount = false" />` as an overlay. Reuse the existing logout button's placement/styling.

- [ ] **Step 3: Lint + build**

Run from `ui/`: `npm run lint && npm run build`
Expected: clean.

- [ ] **Step 4: Commit**

```bash
git add ui/src/components/AccountPanel.vue ui/src/App.vue
git commit -m "feat: account panel for passkey management"
```

---

## Task 13: Infrastructure (separate `../infra` repo)

This task is Terraform in a **different repository** — not TDD. Make these changes in `../infra` and apply to `staging` first.

**Files:**
- Modify: `../infra/tf/modules/nutrits/main.tf`
- Modify: the per-env stacks under `../infra/tf/nutrits/{staging,prod}/` if RP values are passed as variables.

- [ ] **Step 1: DynamoDB sessions table**

Add an `aws_dynamodb_table` `nutrits-<env>-webauthn-sessions` with hash key `session_id` (S), `PAY_PER_REQUEST` billing, and TTL enabled on attribute `expires_at`. Grant the `bedrock_processor` Lambda role `dynamodb:PutItem`, `dynamodb:DeleteItem` (and `GetItem` for safety) on that table ARN.

- [ ] **Step 2: Env vars**

Set `WEBAUTHN_RP_ID`, `WEBAUTHN_RP_ORIGINS`, `WEBAUTHN_RP_DISPLAY_NAME`, and `WEBAUTHN_SESSIONS_TABLE` in the `bedrock_processor` Lambda environment, per env (staging vs prod differ by domain). `WEBAUTHN_RP_ID` is the CloudFront/app domain; `WEBAUTHN_RP_ORIGINS` is `https://<that domain>`.

- [ ] **Step 3: API Gateway routes**

Add `aws_api_gateway_resource`/`aws_api_gateway_method` + CORS-OPTIONS for all six routes (mirror the existing `cors_endpoints` map pattern):
`/webauthn/register/begin`, `/webauthn/register/finish`, `/webauthn/login/begin`, `/webauthn/login/finish`, `/webauthn/credentials`, `/webauthn/credentials/{id}` (the last needs the `{id}` path param + DELETE). All proxy to the `bedrock_processor` Lambda.

- [ ] **Step 4: Apply to staging and smoke-test**

Run from `../infra/`:
```bash
just deploy-nutrits staging
```
Then run the app-code migration against staging (`cmd/migrate -schema staging` via the bastion tunnel) and exercise register/login end-to-end in a browser. Verify a passkey enrolls and signs in, and that a wrong-origin request is rejected.

- [ ] **Step 5: Local dev parity**

Update `../infra/nutrits/dev` docker-compose / local-server env to set the three `WEBAUTHN_RP_*` vars (`WEBAUTHN_RP_ID=localhost`, `WEBAUTHN_RP_ORIGINS=http://localhost:5173`, `WEBAUTHN_RP_DISPLAY_NAME=Nutrits`) and, if the local server talks to a real DynamoDB local, provision the sessions table there. Confirm `validateConfig` no longer fails at startup.

- [ ] **Step 6: Apply to prod (after staging is verified)**

```bash
just deploy-nutrits prod
```
Then migrate prod and smoke-test.

---

## Final verification

- [ ] `cd server && go build ./... && go test ./...` — all green.
- [ ] `cd server && go test -tags integrationTest ./internal/db/ -run TestWebAuthn` — green against a live Postgres.
- [ ] `cd ui && npm run lint && npm run build && npx vitest run` — all green.
- [ ] Staging end-to-end: register account → prompted to add passkey → sign out → sign in via passkey autofill → manage (add/remove) in Account panel.
- [ ] Router routes match infra API Gateway routes (six `/webauthn/*` entries) — per CLAUDE.md, these must stay in lockstep.
