-- 044_registration_templates.sql:开放注册/人机验证设置、通知邮件模板、注册邮箱验证码。

-- ---------------------------------------------------------------------------
-- 系统设置(键值,值为 JSONB;注册设置/人机验证等管理端全局开关)
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS system_settings (
    key         TEXT PRIMARY KEY,
    value       JSONB NOT NULL DEFAULT '{}',
    created_by  BIGINT NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

-- ---------------------------------------------------------------------------
-- 通知邮件模板(按 事件×语言 自定义主题与 HTML;未自定义时使用代码内官方默认)
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS email_templates (
    id          BIGSERIAL PRIMARY KEY,
    event       TEXT NOT NULL,               -- 事件码:password_reset / verify_email / welcome
    language    TEXT NOT NULL,               -- 语言码:zh / en
    subject     TEXT NOT NULL DEFAULT '',    -- 主题模板,支持 {{var}} 变量
    html        TEXT NOT NULL DEFAULT '',    -- HTML 模板,支持 {{var}} 变量
    created_by  BIGINT NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

-- 软删除约定:业务唯一约束改为部分索引,软删后可重建同事件同语言模板
CREATE UNIQUE INDEX IF NOT EXISTS uq_email_templates_event_lang
    ON email_templates(event, language) WHERE NOT is_deleted;

-- ---------------------------------------------------------------------------
-- 注册邮箱验证码(追加型短命记录,生命周期由 used_at/expires_at 驱动,
-- 不做 is_deleted 过滤,AGENTS.md §3.1 豁免,同 password_reset_tokens)
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS email_verify_codes (
    id          BIGSERIAL PRIMARY KEY,
    email       TEXT NOT NULL,
    code_hash   TEXT NOT NULL,               -- SHA-256(验证码),不存明文
    purpose     TEXT NOT NULL DEFAULT 'register',
    expires_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ,
    created_by  BIGINT NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_verify_codes_email ON email_verify_codes(email, purpose, expires_at);

-- ---------------------------------------------------------------------------
-- 注释
-- ---------------------------------------------------------------------------
COMMENT ON TABLE system_settings IS '系统设置:管理端全局开关与策略(键值,JSONB)';
COMMENT ON COLUMN system_settings.key IS '设置键,如 registration / captcha';
COMMENT ON COLUMN system_settings.value IS '设置值(JSONB),结构由代码约定';
COMMENT ON COLUMN system_settings.created_by IS '创建人(users.id;0 表示系统自动)';
COMMENT ON COLUMN system_settings.created_at IS '创建时间';
COMMENT ON COLUMN system_settings.updated_by IS '修改人(users.id;0 表示系统自动)';
COMMENT ON COLUMN system_settings.updated_at IS '修改时间';
COMMENT ON COLUMN system_settings.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除';
COMMENT ON COLUMN system_settings.deleted_by IS '删除人(users.id;0 表示系统自动/未删除)';
COMMENT ON COLUMN system_settings.deleted_at IS '删除时间(未删除为 NULL)';

COMMENT ON TABLE email_templates IS '通知邮件模板:按事件与语言自定义通知邮件主题与 HTML 内容';
COMMENT ON COLUMN email_templates.id IS '主键';
COMMENT ON COLUMN email_templates.event IS '事件码:password_reset=密码重置 / verify_email=邮箱验证 / welcome=欢迎信';
COMMENT ON COLUMN email_templates.language IS '语言码:zh=中文 / en=英文';
COMMENT ON COLUMN email_templates.subject IS '主题模板,支持 {{site_name}} 等变量';
COMMENT ON COLUMN email_templates.html IS 'HTML 模板,支持 {{site_name}}/{{reset_link}}/{{code}} 等变量';
COMMENT ON COLUMN email_templates.created_by IS '创建人(users.id;0 表示系统自动)';
COMMENT ON COLUMN email_templates.created_at IS '创建时间';
COMMENT ON COLUMN email_templates.updated_by IS '修改人(users.id;0 表示系统自动)';
COMMENT ON COLUMN email_templates.updated_at IS '修改时间';
COMMENT ON COLUMN email_templates.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除';
COMMENT ON COLUMN email_templates.deleted_by IS '删除人(users.id;0 表示系统自动/未删除)';
COMMENT ON COLUMN email_templates.deleted_at IS '删除时间(未删除为 NULL)';

COMMENT ON TABLE email_verify_codes IS '注册邮箱验证码:短命一次性记录,防机器人批量注册';
COMMENT ON COLUMN email_verify_codes.id IS '主键';
COMMENT ON COLUMN email_verify_codes.email IS '接收验证码的邮箱地址(小写)';
COMMENT ON COLUMN email_verify_codes.code_hash IS 'SHA-256(验证码),不存明文';
COMMENT ON COLUMN email_verify_codes.purpose IS '用途:register=注册验证';
COMMENT ON COLUMN email_verify_codes.expires_at IS '过期时间';
COMMENT ON COLUMN email_verify_codes.used_at IS '使用时间(一次性,使用后写入)';
COMMENT ON COLUMN email_verify_codes.created_by IS '创建人(0 表示系统自动)';
COMMENT ON COLUMN email_verify_codes.created_at IS '创建时间';
COMMENT ON COLUMN email_verify_codes.updated_by IS '修改人(0 表示系统自动)';
COMMENT ON COLUMN email_verify_codes.updated_at IS '修改时间';
COMMENT ON COLUMN email_verify_codes.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除';
COMMENT ON COLUMN email_verify_codes.deleted_by IS '删除人(0 表示系统自动/未删除)';
COMMENT ON COLUMN email_verify_codes.deleted_at IS '删除时间(未删除为 NULL)';

