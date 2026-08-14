-- 052_security_guard.sql:安全管家(对标网易付费项「安全管家」,本项目免费)。
-- 去掉短信与 AI 类功能;保留地理围栏、MFA 策略、敏感邮件加锁规则、安全浏览。
-- 地理围栏用 IP CIDR 段 JSON 存储(不引入外部 IP 地理位置 API)。

-- 用户偏好增加安全管家字段
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS login_geo_fence TEXT;        -- 地理围栏:允许的 IP CIDR 段 JSON 数组(空=不限)
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS mfa_policy TEXT NOT NULL DEFAULT 'off'; -- MFA 策略:off/new_device/always
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS mfa_trust_days INT NOT NULL DEFAULT 30;  -- 信任设备天数(new_device 策略用)

COMMENT ON COLUMN user_prefs.login_geo_fence IS '地理围栏:允许的 IP CIDR 段 JSON 数组(如 ["192.168.0.0/16"]);空=不限';
COMMENT ON COLUMN user_prefs.mfa_policy IS 'MFA 策略:off(默认)/new_device(新设备要求 2FA)/always(每次要求 2FA)';
COMMENT ON COLUMN user_prefs.mfa_trust_days IS '信任设备天数(new_device 策略:该天数内同 IP 不再要求 2FA)';

-- 敏感邮件加锁规则表
CREATE TABLE IF NOT EXISTS mail_lock_rules (
    id          BIGSERIAL    PRIMARY KEY,
    user_id     BIGINT       NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    match_type  TEXT         NOT NULL,         -- sender(发件人地址)/subject(主题关键词)/label(标签 ID)
    match_value TEXT         NOT NULL,         -- 匹配值
    -- 标准软删除字段(AGENTS.md §3.1)
    created_by  BIGINT       NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_by  BIGINT       NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN      NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT       NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ  NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_mail_lock_rules_user_type_value
    ON mail_lock_rules (user_id, match_type, match_value) WHERE NOT is_deleted;

CREATE INDEX IF NOT EXISTS idx_mail_lock_rules_user
    ON mail_lock_rules (user_id) WHERE NOT is_deleted;

COMMENT ON TABLE mail_lock_rules IS '敏感邮件加锁规则(安全管家):命中规则的邮件在阅读前要求应用安全锁二次验证';
COMMENT ON COLUMN mail_lock_rules.id IS '自增主键';
COMMENT ON COLUMN mail_lock_rules.user_id IS '所属用户 ID(users.id)';
COMMENT ON COLUMN mail_lock_rules.match_type IS '匹配类型:sender(发件人地址)/subject(主题关键词)/label(标签 ID)';
COMMENT ON COLUMN mail_lock_rules.match_value IS '匹配值(发件人地址/主题关键词/标签 ID)';
COMMENT ON COLUMN mail_lock_rules.created_by IS '创建人(users.id;0=系统)';
COMMENT ON COLUMN mail_lock_rules.created_at IS '创建时间';
COMMENT ON COLUMN mail_lock_rules.updated_by IS '修改人(users.id;0=系统)';
COMMENT ON COLUMN mail_lock_rules.updated_at IS '修改时间';
COMMENT ON COLUMN mail_lock_rules.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除';
COMMENT ON COLUMN mail_lock_rules.deleted_by IS '删除人(users.id;0=系统/未删除)';
COMMENT ON COLUMN mail_lock_rules.deleted_at IS '删除时间(未删除为 NULL)';

