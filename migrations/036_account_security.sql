-- 036_account_security.sql:会话管理、2FA 恢复码、过滤规则扩展。

-- 1) user_sessions:已登录会话(刷新令牌落库,支持设备列表与远程登出)
CREATE TABLE IF NOT EXISTS user_sessions (
    id           BIGSERIAL PRIMARY KEY,
    user_id      BIGINT  NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash   TEXT    NOT NULL,               -- SHA-256(刷新令牌),不存明文
    ip           TEXT    NOT NULL DEFAULT '',
    user_agent   TEXT    NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at   TIMESTAMPTZ,
    created_by   BIGINT  NOT NULL DEFAULT 0,
    updated_by   BIGINT  NOT NULL DEFAULT 0,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted   BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by   BIGINT  NOT NULL DEFAULT 0,
    deleted_at   TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_user_sessions_token ON user_sessions(token_hash);
CREATE INDEX IF NOT EXISTS idx_user_sessions_user ON user_sessions(user_id) WHERE NOT is_deleted;

COMMENT ON TABLE user_sessions IS '已登录会话记录(刷新令牌哈希,供设备列表/远程登出)';
COMMENT ON COLUMN user_sessions.token_hash IS '刷新令牌的 SHA-256 哈希';
COMMENT ON COLUMN user_sessions.ip IS '登录来源 IP';
COMMENT ON COLUMN user_sessions.user_agent IS '登录设备 UA(设备列表展示)';
COMMENT ON COLUMN user_sessions.last_seen_at IS '最近活动时间';
COMMENT ON COLUMN user_sessions.revoked_at IS '登出/撤销时间(NULL=活跃)';

-- 2) users:2FA 恢复码(存哈希,一次性使用)
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS recovery_codes TEXT[] NOT NULL DEFAULT '{}';

COMMENT ON COLUMN users.recovery_codes IS '2FA 恢复码哈希列表(一次性使用,生成后仅展示一次)';

-- 3) mail_filters:过滤条件与动作扩展
ALTER TABLE mail_filters
    ADD COLUMN IF NOT EXISTS value TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN mail_filters.value IS '扩展动作参数:move=目标文件夹(与 folder 兼容),label=标签 id,snooze=分钟数';
