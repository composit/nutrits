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
