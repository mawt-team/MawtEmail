-- 064_account_level_settings.sql: 邮箱账号级设置隔离
-- 让「邮箱设置」页的写信/收信/其他页签能够按左侧选中的本地账号或外部代收账号分别查询与保存。

-- 1) signatures: 增加账号归属
ALTER TABLE signatures
    ADD COLUMN IF NOT EXISTS account_id BIGINT NOT NULL DEFAULT 0;

COMMENT ON COLUMN signatures.account_id IS '所属邮箱账号:0=本地账号,>0=外部代收账号(external_accounts.id)';

DROP INDEX IF EXISTS idx_signatures_user;
CREATE INDEX IF NOT EXISTS idx_signatures_user_account
    ON signatures (user_id, account_id) WHERE NOT is_deleted;

-- 2) mail_templates: 增加账号归属
ALTER TABLE mail_templates
    ADD COLUMN IF NOT EXISTS account_id BIGINT NOT NULL DEFAULT 0;

COMMENT ON COLUMN mail_templates.account_id IS '所属邮箱账号:0=本地账号,>0=外部代收账号(external_accounts.id)';

DROP INDEX IF EXISTS uq_mail_templates_user_name;
CREATE UNIQUE INDEX IF NOT EXISTS uq_mail_templates_user_account_name
    ON mail_templates (user_id, account_id, lower(name)) WHERE NOT is_deleted;

-- 3) mail_filters: 增加账号归属
ALTER TABLE mail_filters
    ADD COLUMN IF NOT EXISTS account_id BIGINT NOT NULL DEFAULT 0;

COMMENT ON COLUMN mail_filters.account_id IS '所属邮箱账号:0=本地账号,>0=外部代收账号(external_accounts.id);规则只对同账号邮件生效';

DROP INDEX IF EXISTS idx_mail_filters_user;
CREATE INDEX IF NOT EXISTS idx_mail_filters_user_account
    ON mail_filters (user_id, account_id) WHERE NOT is_deleted;

-- 4) user_prefs: 增加账号级 JSON 字段,把原 scalar 字段按账号隔离
-- key 规则与前端一致: "local" 或 "ext:{external_accounts.id}"
ALTER TABLE user_prefs
    ADD COLUMN IF NOT EXISTS account_delay_send  TEXT NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS account_blacklist   TEXT NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS account_whitelist   TEXT NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS account_auto_reply  TEXT NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS account_forward     TEXT NOT NULL DEFAULT '{}';

COMMENT ON COLUMN user_prefs.account_delay_send IS '按账号延迟发送分钟数 JSON:{"local":10,"ext:123":0};0=关闭';
COMMENT ON COLUMN user_prefs.account_blacklist IS '按账号黑名单地址数组 JSON:{"local":["a@example.com"]}';
COMMENT ON COLUMN user_prefs.account_whitelist IS '按账号白名单地址数组 JSON:{"local":["a@example.com"]}';
COMMENT ON COLUMN user_prefs.account_auto_reply IS '按账号自动回复设置 JSON:{"local":{"enabled":true,"subject":"","body":""}}';
COMMENT ON COLUMN user_prefs.account_forward IS '按账号自动转发设置 JSON:{"local":{"enabled":true,"address":""}}';

-- 5) 历史数据迁移:把现有 scalar 值归入本地账号(account key = "local")
UPDATE user_prefs
SET account_delay_send = jsonb_build_object('local', delay_send_minutes)::text,
    account_blacklist  = jsonb_build_object('local', COALESCE(blacklist, '[]'))::text,
    account_whitelist  = jsonb_build_object('local', COALESCE(whitelist, '[]'))::text,
    account_auto_reply = jsonb_build_object('local', jsonb_build_object(
        'enabled', auto_reply_enabled,
        'subject', auto_reply_subject,
        'body',    auto_reply_body
    ))::text,
    account_forward    = jsonb_build_object('local', jsonb_build_object(
        'enabled', forward_enabled,
        'address', forward_address
    ))::text
WHERE account_delay_send = '{}'
  AND account_blacklist  = '{}'
  AND account_whitelist  = '{}'
  AND account_auto_reply = '{}'
  AND account_forward    = '{}';
