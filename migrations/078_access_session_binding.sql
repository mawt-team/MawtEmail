-- Bind access tokens to revocable server-side sessions.
ALTER TABLE user_sessions
    ADD COLUMN IF NOT EXISTS access_jti_hash TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_user_sessions_access_jti
    ON user_sessions (user_id, access_jti_hash)
    WHERE NOT is_deleted AND revoked_at IS NULL;

COMMENT ON COLUMN user_sessions.access_jti_hash IS 'SHA-256 of the active access-token session identifier';
