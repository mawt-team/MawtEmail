-- 029_tasks.sql:待办任务(V6 路线图)。

CREATE TABLE IF NOT EXISTS tasks (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT      NOT NULL,
    title       TEXT        NOT NULL,
    due_at      TIMESTAMPTZ,
    done        BOOLEAN     NOT NULL DEFAULT FALSE,
    mail_ref    BIGINT      NOT NULL DEFAULT 0, -- 关联邮件 id(邮件详情「设为待办」时记录,0=无)
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT      NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_tasks_user_due ON tasks (user_id, due_at) WHERE NOT is_deleted AND NOT done;

COMMENT ON TABLE tasks IS '用户待办任务(邮件详情可一键设为待办)';
COMMENT ON COLUMN tasks.user_id IS '所属用户(users.id)';
COMMENT ON COLUMN tasks.title IS '任务内容';
COMMENT ON COLUMN tasks.due_at IS '截止时间(可为空)';
COMMENT ON COLUMN tasks.done IS '是否已完成';
COMMENT ON COLUMN tasks.mail_ref IS '关联邮件 id(0=无关联)';
