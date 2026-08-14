-- 022_mail_review.sql:邮件审查审计(管理员查看用户邮件时强制留痕)。
-- 追加型审计表:只入不删,豁免 is_deleted 过滤(AGENTS.md §3.1 豁免,同 login_audit)。

CREATE TABLE IF NOT EXISTS mail_review_audit (
    id             BIGSERIAL PRIMARY KEY,
    admin_user_id  BIGINT      NOT NULL REFERENCES users(id), -- 审查管理员
    target_user_id BIGINT      NOT NULL REFERENCES users(id), -- 被审查用户
    mail_id        BIGINT      NOT NULL DEFAULT 0,            -- 目标邮件(列表动作为 0)
    action         TEXT        NOT NULL,                      -- list(列表) / read(读内容)
    reason         TEXT        NOT NULL DEFAULT '',           -- 审查原因(可选)
    created_by     BIGINT      NOT NULL DEFAULT 0,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by     BIGINT      NOT NULL DEFAULT 0,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted     BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by     BIGINT      NOT NULL DEFAULT 0,
    deleted_at     TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_mail_review_created ON mail_review_audit(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_mail_review_target ON mail_review_audit(target_user_id, created_at DESC);

COMMENT ON TABLE mail_review_audit IS '邮件审查审计:管理员查看用户邮件的全部行为留痕(追加型,只入不删)';
COMMENT ON COLUMN mail_review_audit.admin_user_id IS '审查管理员(users.id)';
COMMENT ON COLUMN mail_review_audit.target_user_id IS '被审查用户(users.id)';
COMMENT ON COLUMN mail_review_audit.mail_id IS '目标邮件(mail_messages.id;列表动作为 0)';
COMMENT ON COLUMN mail_review_audit.action IS '审查动作:list=查看邮件列表,read=读取邮件内容';
COMMENT ON COLUMN mail_review_audit.reason IS '审查原因(管理员可选填写)';
COMMENT ON COLUMN mail_review_audit.created_by IS '创建人(users.id;审计恒为系统写入)';
COMMENT ON COLUMN mail_review_audit.created_at IS '创建时间';
COMMENT ON COLUMN mail_review_audit.updated_by IS '修改人(users.id;追加型表,豁免软删过滤)';
COMMENT ON COLUMN mail_review_audit.updated_at IS '修改时间';
COMMENT ON COLUMN mail_review_audit.is_deleted IS '是否删除(保留字段;审计日志只追加,不做软删过滤)';
COMMENT ON COLUMN mail_review_audit.deleted_by IS '删除人(users.id;0=系统自动)';
COMMENT ON COLUMN mail_review_audit.deleted_at IS '删除时间(NULL=未删除)';
