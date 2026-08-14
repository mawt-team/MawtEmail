-- 016_soft_delete.sql:软删除与标准审计字段(见 AGENTS.md §3.1 数据库表结构标准)。
-- 标准字段:id / created_by / created_at / updated_by / updated_at / is_deleted / deleted_by / deleted_at。
-- 追加型表(outbox / login_audit / dmarc_reports / password_reset_tokens)补齐字段但豁免软删过滤,
-- 其生命周期由 status / used_at / expires_at 驱动。

-- ---------------------------------------------------------------------------
-- 1. 核心业务表补标准字段(已有 id 与 created_at,复用)
-- ---------------------------------------------------------------------------

ALTER TABLE domains
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

ALTER TABLE aliases
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

ALTER TABLE mail_messages
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

ALTER TABLE mail_filters
    ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

ALTER TABLE mail_lists
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

ALTER TABLE mail_list_members
    ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

ALTER TABLE contacts
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

ALTER TABLE calendar_events
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

-- ---------------------------------------------------------------------------
-- 2. 无自增主键的表重构主键(id BIGSERIAL 取代复合/自然主键)
-- ---------------------------------------------------------------------------

-- user_prefs:PK user_id → id,user_id 保留普通唯一(偏好行不会被软删,无需部分索引)。
ALTER TABLE user_prefs DROP CONSTRAINT IF EXISTS user_prefs_pkey;
ALTER TABLE user_prefs
    ADD COLUMN IF NOT EXISTS id         BIGSERIAL PRIMARY KEY,
    ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;
CREATE UNIQUE INDEX IF NOT EXISTS uq_user_prefs_user ON user_prefs(user_id);

-- imap_state:PK (user_id,folder) → id,原键改部分唯一索引(软删后可重建同名文件夹)。
ALTER TABLE imap_state DROP CONSTRAINT IF EXISTS imap_state_pkey;
ALTER TABLE imap_state
    ADD COLUMN IF NOT EXISTS id         BIGSERIAL PRIMARY KEY,
    ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;
CREATE UNIQUE INDEX IF NOT EXISTS uq_imap_state_user_folder
    ON imap_state(user_id, folder) WHERE NOT is_deleted;

-- password_reset_tokens:PK token_hash → id,token_hash 保留普通唯一(追加型,豁免软删过滤)。
ALTER TABLE password_reset_tokens DROP CONSTRAINT IF EXISTS password_reset_tokens_pkey;
ALTER TABLE password_reset_tokens
    ADD COLUMN IF NOT EXISTS id         BIGSERIAL PRIMARY KEY,
    ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;
CREATE UNIQUE INDEX IF NOT EXISTS uq_reset_tokens_hash ON password_reset_tokens(token_hash);

-- ---------------------------------------------------------------------------
-- 3. 业务唯一约束改部分唯一索引(WHERE NOT is_deleted,软删后可重建同名记录)
-- ---------------------------------------------------------------------------

ALTER TABLE domains DROP CONSTRAINT IF EXISTS domains_name_key;
CREATE UNIQUE INDEX IF NOT EXISTS uq_domains_name
    ON domains(name) WHERE NOT is_deleted;

ALTER TABLE users DROP CONSTRAINT IF EXISTS users_domain_id_local_part_key;
CREATE UNIQUE INDEX IF NOT EXISTS uq_users_domain_local
    ON users(domain_id, local_part) WHERE NOT is_deleted;

ALTER TABLE aliases DROP CONSTRAINT IF EXISTS aliases_domain_id_local_part_key;
CREATE UNIQUE INDEX IF NOT EXISTS uq_aliases_domain_local
    ON aliases(domain_id, local_part) WHERE NOT is_deleted;

ALTER TABLE mail_messages DROP CONSTRAINT IF EXISTS mail_messages_user_id_maildir_rel_key;
CREATE UNIQUE INDEX IF NOT EXISTS uq_mail_messages_user_rel
    ON mail_messages(user_id, maildir_rel) WHERE NOT is_deleted;

ALTER TABLE contacts DROP CONSTRAINT IF EXISTS contacts_user_id_email_key;
CREATE UNIQUE INDEX IF NOT EXISTS uq_contacts_user_email
    ON contacts(user_id, email) WHERE NOT is_deleted;

ALTER TABLE mail_lists DROP CONSTRAINT IF EXISTS mail_lists_address_key;
CREATE UNIQUE INDEX IF NOT EXISTS uq_mail_lists_address
    ON mail_lists(address) WHERE NOT is_deleted;

ALTER TABLE mail_list_members DROP CONSTRAINT IF EXISTS mail_list_members_list_id_address_key;
CREATE UNIQUE INDEX IF NOT EXISTS uq_mail_list_members_list_addr
    ON mail_list_members(list_id, address) WHERE NOT is_deleted;

-- 热路径索引重建为部分索引
DROP INDEX IF EXISTS idx_mail_user_folder;
CREATE INDEX IF NOT EXISTS idx_mail_user_folder
    ON mail_messages(user_id, folder, created_at DESC) WHERE NOT is_deleted;
DROP INDEX IF EXISTS idx_mail_user_read;
CREATE INDEX IF NOT EXISTS idx_mail_user_read
    ON mail_messages(user_id, is_read) WHERE folder = 'inbox' AND NOT is_deleted;
DROP INDEX IF EXISTS idx_contacts_user;
CREATE INDEX IF NOT EXISTS idx_contacts_user
    ON contacts(user_id, email) WHERE NOT is_deleted;

-- ---------------------------------------------------------------------------
-- 4. 追加型表补标准字段(豁免软删过滤:生命周期由 status/used_at 驱动)
-- ---------------------------------------------------------------------------

ALTER TABLE outbox
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

ALTER TABLE login_audit
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

ALTER TABLE dmarc_reports
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

-- ---------------------------------------------------------------------------
-- 5. 新字段注释(沿用 015 样式)
-- ---------------------------------------------------------------------------

COMMENT ON COLUMN domains.created_by IS '创建人(users.id;0=系统自动)';
COMMENT ON COLUMN domains.updated_by IS '修改人(users.id;0=系统自动)';
COMMENT ON COLUMN domains.updated_at IS '修改时间';
COMMENT ON COLUMN domains.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除';
COMMENT ON COLUMN domains.deleted_by IS '删除人(users.id;0=系统自动)';
COMMENT ON COLUMN domains.deleted_at IS '删除时间(NULL=未删除)';

COMMENT ON COLUMN users.created_by IS '创建人(users.id;0=系统自动)';
COMMENT ON COLUMN users.updated_by IS '修改人(users.id;0=系统自动)';
COMMENT ON COLUMN users.updated_at IS '修改时间';
COMMENT ON COLUMN users.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除';
COMMENT ON COLUMN users.deleted_by IS '删除人(users.id;0=系统自动)';
COMMENT ON COLUMN users.deleted_at IS '删除时间(NULL=未删除)';

COMMENT ON COLUMN aliases.created_by IS '创建人(users.id;0=系统自动)';
COMMENT ON COLUMN aliases.updated_by IS '修改人(users.id;0=系统自动)';
COMMENT ON COLUMN aliases.updated_at IS '修改时间';
COMMENT ON COLUMN aliases.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除';
COMMENT ON COLUMN aliases.deleted_by IS '删除人(users.id;0=系统自动)';
COMMENT ON COLUMN aliases.deleted_at IS '删除时间(NULL=未删除)';

COMMENT ON COLUMN mail_messages.created_by IS '创建人(users.id;0=系统自动)';
COMMENT ON COLUMN mail_messages.updated_by IS '修改人(users.id;0=系统自动)';
COMMENT ON COLUMN mail_messages.updated_at IS '修改时间';
COMMENT ON COLUMN mail_messages.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除(软删除)';
COMMENT ON COLUMN mail_messages.deleted_by IS '删除人(users.id;0=系统自动)';
COMMENT ON COLUMN mail_messages.deleted_at IS '删除时间(NULL=未删除)';

COMMENT ON COLUMN mail_filters.created_at IS '创建时间';
COMMENT ON COLUMN mail_filters.created_by IS '创建人(users.id;0=系统自动)';
COMMENT ON COLUMN mail_filters.updated_by IS '修改人(users.id;0=系统自动)';
COMMENT ON COLUMN mail_filters.updated_at IS '修改时间';
COMMENT ON COLUMN mail_filters.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除';
COMMENT ON COLUMN mail_filters.deleted_by IS '删除人(users.id;0=系统自动)';
COMMENT ON COLUMN mail_filters.deleted_at IS '删除时间(NULL=未删除)';

COMMENT ON COLUMN user_prefs.id IS '主键';
COMMENT ON COLUMN user_prefs.created_at IS '创建时间';
COMMENT ON COLUMN user_prefs.created_by IS '创建人(users.id;0=系统自动)';
COMMENT ON COLUMN user_prefs.updated_by IS '修改人(users.id;0=系统自动)';
COMMENT ON COLUMN user_prefs.updated_at IS '修改时间';
COMMENT ON COLUMN user_prefs.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除';
COMMENT ON COLUMN user_prefs.deleted_by IS '删除人(users.id;0=系统自动)';
COMMENT ON COLUMN user_prefs.deleted_at IS '删除时间(NULL=未删除)';

COMMENT ON COLUMN imap_state.id IS '主键';
COMMENT ON COLUMN imap_state.created_at IS '创建时间';
COMMENT ON COLUMN imap_state.created_by IS '创建人(users.id;0=系统自动)';
COMMENT ON COLUMN imap_state.updated_by IS '修改人(users.id;0=系统自动)';
COMMENT ON COLUMN imap_state.updated_at IS '修改时间';
COMMENT ON COLUMN imap_state.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除(文件夹注销为软删除)';
COMMENT ON COLUMN imap_state.deleted_by IS '删除人(users.id;0=系统自动)';
COMMENT ON COLUMN imap_state.deleted_at IS '删除时间(NULL=未删除)';

COMMENT ON COLUMN mail_lists.created_by IS '创建人(users.id;0=系统自动)';
COMMENT ON COLUMN mail_lists.updated_by IS '修改人(users.id;0=系统自动)';
COMMENT ON COLUMN mail_lists.updated_at IS '修改时间';
COMMENT ON COLUMN mail_lists.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除';
COMMENT ON COLUMN mail_lists.deleted_by IS '删除人(users.id;0=系统自动)';
COMMENT ON COLUMN mail_lists.deleted_at IS '删除时间(NULL=未删除)';

COMMENT ON COLUMN mail_list_members.created_at IS '创建时间';
COMMENT ON COLUMN mail_list_members.created_by IS '创建人(users.id;0=系统自动)';
COMMENT ON COLUMN mail_list_members.updated_by IS '修改人(users.id;0=系统自动)';
COMMENT ON COLUMN mail_list_members.updated_at IS '修改时间';
COMMENT ON COLUMN mail_list_members.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除';
COMMENT ON COLUMN mail_list_members.deleted_by IS '删除人(users.id;0=系统自动)';
COMMENT ON COLUMN mail_list_members.deleted_at IS '删除时间(NULL=未删除)';

COMMENT ON COLUMN contacts.created_by IS '创建人(users.id;0=系统自动)';
COMMENT ON COLUMN contacts.updated_by IS '修改人(users.id;0=系统自动)';
COMMENT ON COLUMN contacts.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除';
COMMENT ON COLUMN contacts.deleted_by IS '删除人(users.id;0=系统自动)';
COMMENT ON COLUMN contacts.deleted_at IS '删除时间(NULL=未删除)';

COMMENT ON COLUMN calendar_events.created_by IS '创建人(users.id;0=系统自动)';
COMMENT ON COLUMN calendar_events.updated_by IS '修改人(users.id;0=系统自动)';
COMMENT ON COLUMN calendar_events.updated_at IS '修改时间';
COMMENT ON COLUMN calendar_events.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除';
COMMENT ON COLUMN calendar_events.deleted_by IS '删除人(users.id;0=系统自动)';
COMMENT ON COLUMN calendar_events.deleted_at IS '删除时间(NULL=未删除)';

COMMENT ON COLUMN outbox.created_by IS '创建人(users.id;0=系统自动)';
COMMENT ON COLUMN outbox.updated_by IS '修改人(users.id;0=系统自动;追加型表,豁免软删过滤)';
COMMENT ON COLUMN outbox.updated_at IS '修改时间';
COMMENT ON COLUMN outbox.is_deleted IS '是否删除(保留字段;队列生命周期由 status 驱动,不做软删过滤)';
COMMENT ON COLUMN outbox.deleted_by IS '删除人(users.id;0=系统自动)';
COMMENT ON COLUMN outbox.deleted_at IS '删除时间(NULL=未删除)';

COMMENT ON COLUMN login_audit.created_by IS '创建人(users.id;0=系统自动;审计日志恒为系统写入)';
COMMENT ON COLUMN login_audit.updated_by IS '修改人(users.id;0=系统自动;追加型表,豁免软删过滤)';
COMMENT ON COLUMN login_audit.updated_at IS '修改时间';
COMMENT ON COLUMN login_audit.is_deleted IS '是否删除(保留字段;审计日志只追加,不做软删过滤)';
COMMENT ON COLUMN login_audit.deleted_by IS '删除人(users.id;0=系统自动)';
COMMENT ON COLUMN login_audit.deleted_at IS '删除时间(NULL=未删除)';

COMMENT ON COLUMN password_reset_tokens.id IS '主键';
COMMENT ON COLUMN password_reset_tokens.created_at IS '创建时间';
COMMENT ON COLUMN password_reset_tokens.created_by IS '创建人(users.id;0=系统自动)';
COMMENT ON COLUMN password_reset_tokens.updated_by IS '修改人(users.id;0=系统自动;追加型表,豁免软删过滤)';
COMMENT ON COLUMN password_reset_tokens.updated_at IS '修改时间';
COMMENT ON COLUMN password_reset_tokens.is_deleted IS '是否删除(保留字段;令牌生命周期由 used_at/expires_at 驱动)';
COMMENT ON COLUMN password_reset_tokens.deleted_by IS '删除人(users.id;0=系统自动)';
COMMENT ON COLUMN password_reset_tokens.deleted_at IS '删除时间(NULL=未删除)';

COMMENT ON COLUMN dmarc_reports.created_by IS '创建人(users.id;0=系统自动;报告恒为系统写入)';
COMMENT ON COLUMN dmarc_reports.updated_by IS '修改人(users.id;0=系统自动;追加型表,豁免软删过滤)';
COMMENT ON COLUMN dmarc_reports.updated_at IS '修改时间';
COMMENT ON COLUMN dmarc_reports.is_deleted IS '是否删除(保留字段;报告只追加,不做软删过滤)';
COMMENT ON COLUMN dmarc_reports.deleted_by IS '删除人(users.id;0=系统自动)';
COMMENT ON COLUMN dmarc_reports.deleted_at IS '删除时间(NULL=未删除)';

