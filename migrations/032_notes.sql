-- 032_notes.sql:笔记(V7 路线图)。

CREATE TABLE IF NOT EXISTS notes (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT      NOT NULL,
    title       TEXT        NOT NULL DEFAULT '',
    body        TEXT        NOT NULL DEFAULT '',
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT      NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_notes_user ON notes (user_id, updated_at DESC) WHERE NOT is_deleted;

COMMENT ON TABLE notes IS '用户笔记(轻量便签)';
COMMENT ON COLUMN notes.user_id IS '所属用户(users.id)';
COMMENT ON COLUMN notes.title IS '笔记标题(可为空,取正文首行)';
COMMENT ON COLUMN notes.body IS '笔记内容(纯文本/轻量 HTML)';
