-- 账户级额度:15 个可空列追加到 users 表。
-- 语义:NULL=跟随系统默认(config.yaml)、0=不限、>0=具体值。
-- Go 侧用指针扫描,可空列安全。

ALTER TABLE users ADD COLUMN IF NOT EXISTS max_mails              INT     NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS cloud_max_file_bytes   BIGINT  NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS max_group_recipients   INT     NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS cloud_retain_days      INT     NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS cloud_quota_bytes      BIGINT  NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS cloud_ttl_days         INT     NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS max_filter_rules       INT     NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS max_aggregate_rules    INT     NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS max_contact_groups     INT     NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS max_mail_templates     INT     NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS max_devices            INT     NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS max_external_accounts  INT     NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS max_notes              INT     NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS mail_recovery_days     INT     NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS trash_retention_days   INT     NULL;

COMMENT ON COLUMN users.max_mails             IS '邮件封数上限(NULL=系统默认,0=不限)';
COMMENT ON COLUMN users.cloud_max_file_bytes  IS '云文件单文件上限字节(NULL=系统默认,0=不限)';
COMMENT ON COLUMN users.max_group_recipients  IS '群发收件人上限(NULL=系统默认,0=不限)';
COMMENT ON COLUMN users.cloud_retain_days     IS '云文件失效链接保留天数(NULL=系统默认,0=不限)';
COMMENT ON COLUMN users.cloud_quota_bytes     IS '云空间总配额字节(NULL=系统默认,0=不限)';
COMMENT ON COLUMN users.cloud_ttl_days        IS '云文件分享链接有效天数(NULL=系统默认,0=不限)';
COMMENT ON COLUMN users.max_filter_rules      IS '来信分类规则条数上限(NULL=系统默认,0=不限)';
COMMENT ON COLUMN users.max_aggregate_rules   IS '邮件聚合规则条数上限(NULL=系统默认,0=不限)';
COMMENT ON COLUMN users.max_contact_groups    IS '联系人群组(邮件群)个数上限(NULL=系统默认,0=不限)';
COMMENT ON COLUMN users.max_mail_templates    IS '邮件模板个数上限(NULL=系统默认,0=不限)';
COMMENT ON COLUMN users.max_devices           IS '并发登录设备数上限(NULL=系统默认,0=不限)';
COMMENT ON COLUMN users.max_external_accounts IS '关联外部邮箱数上限(NULL=系统默认,0=不限)';
COMMENT ON COLUMN users.max_notes             IS '邮件备注(笔记)篇数上限(NULL=系统默认,0=不限)';
COMMENT ON COLUMN users.mail_recovery_days    IS '误删恢复区保留天数(NULL=系统默认,0=不保留)';
COMMENT ON COLUMN users.trash_retention_days  IS '垃圾箱保存天数(NULL=系统默认,0=不限,用户自设 trash_auto_purge_days 优先)';

-- 邮件聚合规则表(账户级,用户自设按规则归组邮件)
CREATE TABLE IF NOT EXISTS mail_aggregate_rules (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name        TEXT        NOT NULL DEFAULT '',
    field       TEXT        NOT NULL DEFAULT 'from',   -- from / subject / to
    pattern     TEXT        NOT NULL DEFAULT '',        -- 匹配子串(大小写不敏感)
    active      BOOLEAN     NOT NULL DEFAULT TRUE,
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT      NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_aggregate_rules_user ON mail_aggregate_rules(user_id) WHERE NOT is_deleted;

COMMENT ON TABLE mail_aggregate_rules IS '邮件聚合规则(用户按字段+子串归组邮件为虚拟会话)';
COMMENT ON COLUMN mail_aggregate_rules.user_id IS '所属用户(users.id)';
COMMENT ON COLUMN mail_aggregate_rules.name IS '规则名称(用户可见)';
COMMENT ON COLUMN mail_aggregate_rules.field IS '匹配字段(from/subject/to)';
COMMENT ON COLUMN mail_aggregate_rules.pattern IS '匹配子串(大小写不敏感)';
COMMENT ON COLUMN mail_aggregate_rules.active IS '是否启用';
