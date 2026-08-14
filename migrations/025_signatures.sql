-- 025_signatures.sql:邮件签名管理(V6 路线图)。
-- 多签名 CRUD;分别指定新邮件/回复转发的默认签名。

CREATE TABLE IF NOT EXISTS signatures (
    id              BIGSERIAL PRIMARY KEY,
    user_id         BIGINT      NOT NULL,
    name            TEXT        NOT NULL DEFAULT '默认签名',
    html            TEXT        NOT NULL DEFAULT '',   -- 富文本签名(纯文本从 HTML 派生)
    is_default_new  BOOLEAN     NOT NULL DEFAULT FALSE, -- 新邮件默认
    is_default_reply BOOLEAN    NOT NULL DEFAULT FALSE, -- 回复/转发默认
    created_by      BIGINT      NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by      BIGINT      NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted      BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by      BIGINT      NOT NULL DEFAULT 0,
    deleted_at      TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_signatures_user ON signatures (user_id) WHERE NOT is_deleted;

COMMENT ON TABLE signatures IS '用户邮件签名(多签名,按场景选择默认)';
COMMENT ON COLUMN signatures.user_id IS '所属用户(users.id)';
COMMENT ON COLUMN signatures.name IS '签名名称';
COMMENT ON COLUMN signatures.html IS '签名 HTML 内容(发送时追加到正文;纯文本由 mailparse 派生)';
COMMENT ON COLUMN signatures.is_default_new IS '是否为新邮件默认签名';
COMMENT ON COLUMN signatures.is_default_reply IS '是否为回复/转发默认签名';
COMMENT ON COLUMN signatures.created_by IS '创建人(users.id;0=系统自动)';
COMMENT ON COLUMN signatures.created_at IS '创建时间';
COMMENT ON COLUMN signatures.updated_by IS '修改人(users.id;0=系统自动)';
COMMENT ON COLUMN signatures.updated_at IS '修改时间';
COMMENT ON COLUMN signatures.is_deleted IS '是否删除';
COMMENT ON COLUMN signatures.deleted_by IS '删除人(users.id;0=系统自动/未删除)';
COMMENT ON COLUMN signatures.deleted_at IS '删除时间(未删除为 NULL)';
