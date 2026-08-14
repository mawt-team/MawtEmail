-- 030_saved_searches.sql:保存的搜索(V7 路线图)。
-- 存储搜索关键字与筛选条件(JSON),账户树快捷入口一键复现。

CREATE TABLE IF NOT EXISTS saved_searches (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT      NOT NULL,
    name        TEXT        NOT NULL,
    query       TEXT        NOT NULL, -- 搜索条件 JSON:{"q":...,"from":...,"to":...,"since":...,"before":...,"has_attach":...,"folder":...}
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT      NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_saved_searches_user ON saved_searches (user_id) WHERE NOT is_deleted;
CREATE UNIQUE INDEX IF NOT EXISTS uq_saved_searches_user_name ON saved_searches (user_id, name) WHERE NOT is_deleted;

COMMENT ON TABLE saved_searches IS '用户保存的搜索(关键字+筛选条件)';
COMMENT ON COLUMN saved_searches.user_id IS '所属用户(users.id)';
COMMENT ON COLUMN saved_searches.name IS '保存名称';
COMMENT ON COLUMN saved_searches.query IS '搜索条件 JSON(与 /search 查询参数一致)';
