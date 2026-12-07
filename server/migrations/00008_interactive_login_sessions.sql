-- +goose Up
CREATE TABLE iam_login_sessions (
    id VARCHAR(64) PRIMARY KEY,
    tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
    user_id VARCHAR(64) NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'revoked')),
    created_at TIMESTAMPTZ NOT NULL,
    last_seen_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ
);
CREATE INDEX idx_iam_login_sessions_user ON iam_login_sessions(tenant_id, user_id, status);
CREATE INDEX idx_iam_login_sessions_expiry ON iam_login_sessions(status, expires_at);

ALTER TABLE iam_refresh_tokens ADD COLUMN session_id VARCHAR(64) NOT NULL DEFAULT '';
CREATE INDEX idx_iam_refresh_tokens_session ON iam_refresh_tokens(tenant_id, session_id);

-- +goose Down
DROP INDEX IF EXISTS idx_iam_refresh_tokens_session;
ALTER TABLE iam_refresh_tokens DROP COLUMN session_id;
DROP TABLE iam_login_sessions;
