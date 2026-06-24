-- 0012_revoked_tokens.up.sql

CREATE TABLE IF NOT EXISTS revoked_tokens (
    id uuid PRIMARY KEY DEFAULT uuid_generate_v4(),
    jti text NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_revoked_tokens_jti ON revoked_tokens(jti);
CREATE INDEX IF NOT EXISTS idx_revoked_tokens_expires ON revoked_tokens(expires_at);
