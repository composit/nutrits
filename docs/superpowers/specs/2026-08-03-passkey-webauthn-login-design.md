# Passkey (WebAuthn) Login — Design

**Date:** 2026-08-03
**Status:** Approved, ready for implementation planning

## Summary

Add passkey (WebAuthn / FIDO2) authentication to Nutrits as a **passkey-first,
password-fallback** login method. Existing email/password login stays exactly as
it is; passkeys become the encouraged primary way to sign in. Every account keeps
its password as a guaranteed fallback/recovery path.

Sign-in uses **usernameless (discoverable-credential) autofill** via WebAuthn
conditional UI — the browser surfaces saved passkeys directly in the email field's
autofill dropdown, so the user never types their email or clicks a dedicated
passkey button. The existing password form remains visible as the fallback for
browsers without conditional-UI support.

## Goals

- Logged-in users can enroll one or more passkeys.
- New users, immediately after the normal invite-code + password registration, are
  prompted to add a passkey.
- Returning users sign in with a passkey through browser autofill (Face ID / Touch
  ID / device PIN / password-manager), receiving the same JWT as password login.
- Users can view, rename, and revoke their enrolled passkeys.

## Non-goals

- Removing passwords / full passwordless onboarding (password stays as fallback).
- An explicit "Sign in with a passkey" button (autofill only; password form is the
  fallback entry point).
- Cross-device passkey syncing logic — that is handled by the platform
  authenticators / password managers, not our app.
- Migrating the existing api-token management to a UI (out of scope, though the new
  Account/Security panel is a natural future home for it).

## Library & configuration

Use **`github.com/go-webauthn/webauthn`**, the de-facto standard Go FIDO2 library.
It handles attestation and assertion verification, challenge validation, and
sign-count regression checks. We wrap it behind a small service so HTTP handlers
stay testable and the session store is swappable.

New environment variables (set per environment in the infra repo, injected into the
`bedrock-processor` Lambda):

- `WEBAUTHN_RP_ID` — the registrable domain, e.g. `nutrits.example.com`.
- `WEBAUTHN_RP_ORIGINS` — comma-separated allowed origins, e.g.
  `https://nutrits.example.com`.
- `WEBAUTHN_RP_DISPLAY_NAME` — human-readable RP name, e.g. `Nutrits`.

Local dev (`BEDROCK_MOCK_URL` mode) uses `localhost` / `http://localhost:5173`.

## Data model

### `users` — new column (migration in this repo)

- `webauthn_user_handle BYTEA` — a random 16-byte, non-PII, stable identifier used
  as the WebAuthn user handle for discoverable credentials. Generated lazily on the
  user's first passkey enrollment (NULL until then). Deliberately **not** derived
  from the email, per the WebAuthn spec's guidance against PII in the user handle.

### `webauthn_credentials` — new table (migration in this repo)

Maps 1:1 to go-webauthn's `webauthn.Credential`.

| Column | Type | Notes |
|---|---|---|
| `id` | `SERIAL PRIMARY KEY` | |
| `user_id` | `INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE` | |
| `credential_id` | `BYTEA NOT NULL UNIQUE` | raw WebAuthn credential ID |
| `public_key` | `BYTEA NOT NULL` | COSE public key |
| `attestation_type` | `TEXT` | |
| `transports` | `JSONB` | authenticator transports array |
| `aaguid` | `BYTEA` | authenticator model identifier |
| `sign_count` | `BIGINT NOT NULL DEFAULT 0` | |
| `backup_eligible` | `BOOLEAN NOT NULL DEFAULT false` | credential flags |
| `backup_state` | `BOOLEAN NOT NULL DEFAULT false` | |
| `name` | `TEXT` | user-supplied nickname |
| `created_at` | `TIMESTAMPTZ NOT NULL DEFAULT now()` | |
| `last_used_at` | `TIMESTAMPTZ` | updated on each successful assertion |

Indexes: `idx_webauthn_credentials_user_id (user_id)`, plus the unique index on
`credential_id`.

### DynamoDB `webauthn-sessions` — new table (infra repo)

Holds the WebAuthn `SessionData` (challenge, user handle, allowed credentials)
between the `begin` and `finish` steps, since the Lambda is stateless and freezes
between invocations.

- Partition key: `session_id` (opaque UUID string).
- Attributes: serialized `SessionData` (JSON), `type` (`register` | `login`),
  optional `user_id` (for registration).
- TTL attribute (`expires_at`, ~5 minutes) for automatic expiry.
- The row is **deleted on `finish`** to enforce single-use (defense against replay);
  TTL is the backstop for abandoned ceremonies.

## Endpoints & ceremonies

New routes in `internal/handlers/router.go`. **Each new route also needs a matching
API Gateway resource/method + CORS-OPTIONS entry in the infra repo**
(`tf/modules/nutrits/main.tf`), or it 403s in deployed environments.

| Route | Auth | Purpose |
|---|---|---|
| `POST /webauthn/register/begin` | JWT | Logged-in user starts enrolling a passkey → returns creation options + `session_id`. Lazily assigns `webauthn_user_handle` if unset. |
| `POST /webauthn/register/finish` | JWT | Verifies attestation, stores the credential row. Accepts an optional nickname. |
| `POST /webauthn/login/begin` | public | Discoverable login → returns request options (empty allow-list) + `session_id`. |
| `POST /webauthn/login/finish` | public | Verifies assertion, identifies the user via the returned `userHandle`, updates `sign_count`/`last_used_at`, issues the standard JWT. |
| `GET /webauthn/credentials` | JWT | List the user's enrolled passkeys (id, name, created_at, last_used_at). |
| `DELETE /webauthn/credentials/{id}` | JWT | Revoke (delete) a passkey the user owns. |

Login `finish` reuses `middleware.GenerateJWT(user.ID)` and returns the same
`models.AuthResponse` (`{token, user}`) shape as password login, so nothing
downstream (frontend auth store, protected routes) changes.

### Component boundaries

- `internal/webauthn` (new package): owns the go-webauthn service wrapper, the
  `SessionStore` interface (DynamoDB implementation + in-memory fake for tests), and
  translation between go-webauthn's `Credential` and our DB rows. It implements the
  `webauthn.User` interface over our `User` + credentials.
- `internal/db`: new `WebAuthnCredentialsStore` (credential CRUD, user-handle
  read/write) alongside the existing `UsersStore`.
- `internal/handlers`: a new `WebAuthnHandler` with the six methods above, following
  the existing handler style (`middleware.GetLogger(ctx)`, `JSON`/`Error` helpers).

## Frontend

- **`services/api.js`**: add the six passkey calls plus base64url ⇄ `ArrayBuffer`
  helpers to encode/decode the challenge, user handle, and credential IDs that
  WebAuthn requires as binary.
- **`components/LoginForm.vue`**: add `autocomplete="username webauthn"` to the email
  input; on mount, if `PublicKeyCredential.isConditionalMediationAvailable?.()`
  resolves true, start `navigator.credentials.get({ mediation: 'conditional', ... })`
  so passkeys appear in the browser's autofill. On selection, POST to
  `/webauthn/login/finish` and complete login through the existing auth store. The
  password form stays visible as the fallback; there is no explicit passkey button.
- **Enrollment**: `navigator.credentials.create()` driven from the post-registration
  prompt and the Account/Security panel.
- **Post-registration prompt**: after a successful invite-code + password
  registration, show an "Add a passkey for faster sign-in" prompt (skippable).
- **Account / Security panel** (new lightweight surface, reached from a small
  gear/avatar control in the header — there is no settings view today): lists
  enrolled passkeys with add / rename / revoke actions.

## Onboarding & fallback flow

1. New user registers with invite code + email + password (existing flow, unchanged).
2. Immediately prompted to add a passkey (skippable). Every account therefore always
   has a password fallback.
3. Returning user lands on the login screen; the browser offers their passkey via
   autofill. If no passkey / unsupported browser, they use the password form.

## Error handling

- `begin` endpoints: 500 if RP config env vars are missing (logged precisely, like
  the existing config checks).
- `finish` endpoints: 400 on attestation/assertion verification failure or an
  expired/missing/already-consumed session; 401 on login when no matching credential
  or user handle is found. Error copy stays generic to avoid credential enumeration,
  mirroring the existing `"Invalid credentials"` pattern.
- Sign-count regression (possible cloned authenticator) is logged as a warning;
  policy is to allow but flag (go-webauthn surfaces this).
- All handlers use `middleware.GetLogger(ctx)` and thread `context.Context`.

## Testing

- **Go unit tests**: the `SessionStore` (via the in-memory fake), `WebAuthnHandler`
  wiring (begin returns options + persists session; finish consumes session and
  rejects replay because the row is deleted), and login `finish` issuing a valid JWT.
  go-webauthn verification is exercised with fixture ceremony data / its test helpers.
- **Go integration tests** (`-tags integrationTest`): `WebAuthnCredentialsStore`
  against a real Postgres (create, list, delete, sign-count update, user-handle
  round-trip).
- **Frontend unit tests**: base64url helpers and the api client calls, mocking
  `navigator.credentials`.

## Infra repo changes (separate `../infra` repo)

- New DynamoDB `webauthn-sessions` table (with TTL) + IAM read/write for the
  `bedrock-processor` Lambda role.
- New API Gateway resources/methods + CORS-OPTIONS for all six `/webauthn/*` routes
  (kept in sync with `router.go`).
- `WEBAUTHN_RP_ID`, `WEBAUTHN_RP_ORIGINS`, `WEBAUTHN_RP_DISPLAY_NAME` env vars per
  environment.

## Rollout notes

- Postgres migrations (`webauthn_user_handle` column, `webauthn_credentials` table)
  ship via `cmd/migrate` as usual.
- The DynamoDB table, IAM, API Gateway routes, and env vars must be applied in the
  infra repo before the app code depends on them.
- Feature is additive; existing password login is untouched, so there is no forced
  migration for current users.
