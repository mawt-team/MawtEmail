-- 037_external_share.sql:外部邮箱聚合代收与日历共享。

-- 1) external_accounts:外部邮箱账号(POP3/IMAP 代收,密码 AES-GCM 加密存储)
CREATE TABLE IF NOT EXISTS external_accounts (
    id            BIGSERIAL PRIMARY KEY,
    user_id       BIGINT  NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider      TEXT    NOT NULL DEFAULT 'other',   -- pop3 / imap / other
    host          TEXT    NOT NULL,
    port          INT     NOT NULL DEFAULT 110,
    use_tls       BOOLEAN NOT NULL DEFAULT TRUE,      -- POP3S/IMAPS 或 STARTTLS(由实现选择)
    username      TEXT    NOT NULL,
    password_enc  TEXT    NOT NULL,                   -- AES-GCM 密文(base64),密钥派生自 JWT secret
    enabled       BOOLEAN NOT NULL DEFAULT TRUE,
    folder        TEXT    NOT NULL DEFAULT 'inbox',   -- 代收邮件落入的本地文件夹
    last_fetch_at TIMESTAMPTZ,
    last_error    TEXT    NOT NULL DEFAULT '',
    created_by    BIGINT  NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by    BIGINT  NOT NULL DEFAULT 0,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted    BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by    BIGINT  NOT NULL DEFAULT 0,
    deleted_at    TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_external_accounts_user
    ON external_accounts(user_id) WHERE NOT is_deleted;

COMMENT ON TABLE external_accounts IS '外部邮箱账号(POP3/IMAP 代收聚合,密码加密存储)';
COMMENT ON COLUMN external_accounts.provider IS '协议类型:pop3/imap/other';
COMMENT ON COLUMN external_accounts.password_enc IS '密码 AES-GCM 密文(base64),密钥由服务端 JWT secret 派生';
COMMENT ON COLUMN external_accounts.enabled IS '是否启用自动代收(手动拉取不受此限制)';
COMMENT ON COLUMN external_accounts.folder IS '代收邮件落入的本地文件夹(默认收件箱)';
COMMENT ON COLUMN external_accounts.last_fetch_at IS '最近一次拉取时间';
COMMENT ON COLUMN external_accounts.last_error IS '最近一次拉取失败原因';

-- 2) calendar_shares:日历共享(共享日历为个人日历,按用户维度共享)
CREATE TABLE IF NOT EXISTS calendar_shares (
    id          BIGSERIAL PRIMARY KEY,
    owner_id    BIGINT  NOT NULL REFERENCES users(id) ON DELETE CASCADE, -- 日历属主
    sharee_id   BIGINT  NOT NULL REFERENCES users(id) ON DELETE CASCADE, -- 被共享用户
    perm        TEXT    NOT NULL DEFAULT 'read',   -- read / write
    created_by  BIGINT  NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT  NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT  NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_calendar_shares_pair
    ON calendar_shares(owner_id, sharee_id) WHERE NOT is_deleted;

COMMENT ON TABLE calendar_shares IS '日历共享关系(属主把个人日历共享给其他用户)';
COMMENT ON COLUMN calendar_shares.perm IS '权限:read=只读,write=可编辑';
