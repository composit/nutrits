# MCP OAuth Authorization Server — Design

**Date:** 2026-08-27
**Status:** Approved (design), pending implementation plan
**Branch:** `feature/mcp-oauth`

## Goal

Let users add the nutrits MCP server as a native **custom connector on claude.ai** (and Claude Desktop). Today `/mcp` is authenticated by a static personal access token (`nutrits_pat_…`), which claude.ai's connector UI cannot drive — it expects the MCP OAuth handshake. This work makes nutrits its own **OAuth 2.1 Authorization Server** so claude.ai can discover it, dynamically register, run authorization-code-with-PKCE against the user's real nutrits account, and obtain bearer tokens for `/mcp`.

The static-PAT auth path is **removed entirely** ("full replace") — OAuth becomes the only way to authenticate to `/mcp`.

## Non-goals

- Passkey (WebAuthn) login on the consent page. Password login only for now; passkeys can be layered in later as inline WebAuthn JS.
- Granular/multiple scopes. A single scope (`meals:write`) covering the `log_meal` tool.
- Changing the MCP transport (Streamable HTTP) or the `log_meal` tool — both unchanged. Only the auth layer on `/mcp` changes.
- Any change to the other app (`slowmonster`). Confirmed no coupling: nutrits' auth lives entirely in the `github.com/mr_mattr/nutrits/server` module; there are zero `slowmonster` references. This is a **self-contained, single-app** change.

## Decisions (locked)

| Decision | Choice | Rationale |
|---|---|---|
| Authorization Server | **Self-hosted** in the nutrits Go backend | Reuses existing users/passwords/passkeys; no new managed service; no identity migration. Infra has **no Cognito** and no external IdP. |
| Authorize UX | **Server-rendered login + consent page** on the backend | Self-contained; no CORS; sidesteps the SPA having no router; standard for an OAuth AS. |
| Token format | **Opaque, SHA-256-hashed tokens in Postgres** (access + refresh) | `/mcp` already does a per-call DB lookup; reuses the existing hashed-token pattern; gives clean instant revocation (a JWT can't be revoked without a denylist). |
| Legacy PATs | **Fully replaced / removed** | Single auth path; less surface. Existing `nutrits_pat_` tokens stop working by design. |

## Architecture

A new `internal/oauth` package on the **existing main Lambda** (`bedrock-processor`), co-located with `/mcp`. The MCP transport and `log_meal` tool are untouched; only the `/mcp` auth middleware changes from static-PAT resolution to OAuth-bearer validation.

### The handshake claude.ai drives

```
claude.ai → GET /mcp (no token)
         ← 401 + WWW-Authenticate: Bearer resource_metadata="…/.well-known/oauth-protected-resource"
claude.ai → GET /.well-known/oauth-protected-resource   → { authorization_servers: [issuer] }
claude.ai → GET /.well-known/oauth-authorization-server → endpoint URLs, S256, grant types
claude.ai → POST /oauth/register (Dynamic Client Registration) → { client_id, [client_secret] }
browser   → GET /oauth/authorize?client_id&redirect_uri&code_challenge&state&scope
         ← server-rendered login + consent page
browser   → POST /oauth/authorize (email+password+approve) → 302 redirect_uri?code=…&state=…
claude.ai → POST /oauth/token (code + PKCE verifier)      → { access_token, refresh_token, expires_in }
claude.ai → POST /mcp (Authorization: Bearer <access_token>) → log_meal works
```

### Endpoints (all on the main Lambda)

| Path | Purpose | Spec |
|---|---|---|
| `GET /.well-known/oauth-protected-resource` | Points at the AS | RFC 9728 |
| `GET /.well-known/oauth-authorization-server` | Endpoint discovery | RFC 8414 |
| `POST /oauth/register` | Dynamic client registration | RFC 7591 |
| `GET /oauth/authorize` | Server-rendered login + consent page | RFC 6749 §3.1 |
| `POST /oauth/authorize` | Verify password, mint auth code, 302 back | |
| `POST /oauth/token` | Code→token exchange + refresh rotation, PKCE-verified | RFC 6749 / RFC 7636 |
| `/mcp` | Now OAuth-bearer-authenticated | |

**Path namespacing rationale:** OAuth endpoints live under `/oauth/*` to avoid colliding with the existing `POST /register` (user signup) and `POST /login` on the same API Gateway. Only the DCR endpoint strictly collides (`/register`); `/oauth/authorize` and `/oauth/token` are prefixed for consistency and readability. The actual path strings are free — claude.ai reads `authorization_endpoint` / `token_endpoint` / `registration_endpoint` as absolute URLs from the metadata document. **The only must-be-exact paths are the two `.well-known` discovery URLs.**

## Storage — reusing the two existing patterns

### Postgres migration `0009_add_oauth.sql` (durable)

- `oauth_clients`: `client_id` (PK), `client_secret_hash` (nullable — public clients use PKCE only), `client_name`, `redirect_uris` (TEXT[]), `grant_types` (TEXT[]), `token_endpoint_auth_method`, `created_at`.
- `oauth_grants`: `id`, `user_id` (FK → users, ON DELETE CASCADE), `client_id` (FK → oauth_clients), `access_token_hash` (UNIQUE), `refresh_token_hash` (UNIQUE, nullable), `scope`, `access_expires_at`, `refresh_expires_at`, `revoked_at`, `created_at`, `last_used_at`.
- Tokens hashed with SHA-256 exactly like the current `db.TokenStore`.
- **Drops the now-unused `api_tokens` table** (PAT removal).

### DynamoDB `oauth-codes` table (ephemeral, TTL)

Mirrors the existing `webauthn_sessions` table pattern (short-lived cryptographic auth-ceremony state). Authorization codes: `code_hash` (PK), attributes `client_id`, `user_id`, `redirect_uri`, `code_challenge`, `code_challenge_method`, `scope`, and a TTL attribute (~60s). Single-use — deleted on redemption.

## Code structure (new `internal/oauth` package)

- `metadata.go` — the two discovery handlers.
- `register.go` — DCR handler + client persistence.
- `authorize.go` — GET/POST authorize handlers + HTML login/consent template; reuses `middleware.CheckPasswordHash` (bcrypt, `middleware/auth.go:150`) against a users-by-email lookup.
- `token.go` — token endpoint: code exchange + refresh rotation + PKCE S256 verification + client authentication.
- `pkce.go` — S256 challenge verification.
- `store.go` — Postgres client/grant persistence + DynamoDB code persistence (split into focused types if it grows).
- `bearer.go` — replaces `internal/mcp/auth.go`'s `TokenAuth`: validates an OAuth access token (hashed lookup, unexpired, not revoked) → injects `user_id` into context; on failure returns 401 with the `WWW-Authenticate` challenge header.

## Security

- **PKCE S256 mandatory**; `plain` rejected.
- Authorization codes: single-use, ≤60s TTL, bound to `client_id` + `redirect_uri` + `code_challenge`.
- Access token ~1h; refresh ~30d **with rotation** (old refresh invalidated on use); both hashed at rest.
- **Exact** `redirect_uri` match against the registered set — no wildcards, no prefix matching.
- Consent screen shows client name + requested scope before the user approves.
- Basic rate-limiting on `/oauth/authorize` password attempts.

## Removals (the "full replace")

- Delete `internal/mcp/auth.go` static `TokenAuth`.
- Delete `internal/handlers/tokens.go` and the three routes: `POST /user/api-tokens`, `GET /user/api-tokens`, `DELETE /user/api-tokens/{id}`.
- Delete `db.TokenStore` and drop the `api_tokens` table (migration `0009`).
- Remove the token-management UI in the Vue app.
- Remove the corresponding API Gateway resources in the infra repo.

## Infrastructure changes (sibling `infra` repo)

Application code here does not own Terraform; these go in `~/repos/infra` (`tf/modules/nutrits/main.tf` + friends). To be enumerated precisely in the implementation plan:

- New API Gateway resources/methods (+ CORS OPTIONS where browser-reached) for: `/.well-known/oauth-protected-resource`, `/.well-known/oauth-authorization-server` (and stage-suffixed variant — see risk below), `/oauth/register`, `/oauth/authorize` (GET + POST), `/oauth/token`.
- **Remove** the `/user/api-tokens` API Gateway resources.
- New DynamoDB table `${project}-${env}-oauth-codes` with TTL enabled, + IAM read/write for the `bedrock_processor` Lambda role — copy the `webauthn_sessions` wiring.
- New Lambda env var `OAUTH_ISSUER` (the full `https://<id>.execute-api.us-east-1.amazonaws.com/<stage>` base URL); optional TTL override vars.

## Top implementation risk — stage-path / well-known resolution

The issuer URL contains the API Gateway stage path (`…/prod`). RFC 8414 mandates the metadata live at `https://host/.well-known/oauth-authorization-server/prod` (the `.well-known` segment spliced **before** the issuer's path component). API Gateway strips the stage from the path the Lambda sees, so path handling here is fiddly and client-dependent (some clients also probe the root well-known ignoring the path).

**Mitigation:** serve the metadata at **both** the root `/.well-known/...` and the stage-suffixed `/.well-known/.../prod` paths, set `issuer` to the full `…/prod` URL, and **verify against a real claude.ai connection early** in implementation before building out the rest. This is the item most likely to need iteration.

## Testing

- **Unit:** PKCE S256 verify (match + mismatch); code issue/exchange/expiry/single-use; token issuance + refresh rotation; DCR request validation; exact `redirect_uri` matching (accept + reject); both discovery documents' shape; the `/mcp` 401 challenge header; access-token validation (valid, expired, revoked, unknown).
- **Integration (`-tags integrationTest`):** a scripted end-to-end that mimics claude.ai's full sequence — discovery → register → authorize (password POST) → token → authenticated `/mcp` `log_meal` — against a test Postgres + DynamoDB.

## Open items for the implementation plan

- Exact confidential-vs-public client handling from claude.ai's DCR request (support both: require `client_secret` at `/oauth/token` iff one was issued; always require PKCE).
- Whether to keep the `users`-by-email lookup in a new `oauth` store method or reuse an existing `UsersStore` method.
- Rate-limiting mechanism for `/oauth/authorize` (in-memory per-Lambda vs DynamoDB counter).
