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
