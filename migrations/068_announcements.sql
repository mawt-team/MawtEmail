-- 068_announcements.sql:通知公告(管理员向全体或指定用户发布系统公告)。
-- 管理端维护公告标题、内容、类型、置顶、可见范围(全员/指定用户)、有效期与启用状态;
-- 客户端铃铛下拉展示当前用户可见的未读公告,点击标记已读。已读记录在 announcement_reads。

CREATE TABLE IF NOT EXISTS announcements (
    id              BIGSERIAL PRIMARY KEY,
    title           TEXT NOT NULL,                       -- 公告标题
    content         TEXT NOT NULL DEFAULT '',           -- 公告内容(纯文本,客户端转义后分段渲染)
    type            TEXT NOT NULL DEFAULT 'notice',     -- 类型:notice(通知)/ announcement(公告)/ maintenance(维护)
    is_pinned       BOOLEAN NOT NULL DEFAULT FALSE,     -- 是否置顶(客户端排序时置前)
    scope           TEXT NOT NULL DEFAULT 'all',        -- 可见范围:all(全员)/ specific(指定用户)
    target_user_ids BIGINT[] NOT NULL DEFAULT '{}',     -- scope=specific 时的目标用户ID数组;scope=all 时为空
    publish_at      TIMESTAMPTZ NULL,                   -- 生效时间(NULL=立即生效;客户端查询 publish_at IS NULL OR <= now())
    expire_at       TIMESTAMPTZ NULL,                    -- 过期时间(NULL=永不过期;客户端查询 expire_at IS NULL OR > now())
    is_enabled      BOOLEAN NOT NULL DEFAULT TRUE,       -- 是否启用(FALSE=下线,客户端不展示)
    created_by      BIGINT NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by      BIGINT NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted      BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by      BIGINT NOT NULL DEFAULT 0,
    deleted_at      TIMESTAMPTZ
);

-- 客户端可见性查询索引:启用+未软删,按置顶与创建时间排序
CREATE INDEX IF NOT EXISTS idx_announcements_visible
    ON announcements(is_enabled, is_pinned, created_at DESC) WHERE NOT is_deleted;

CREATE TABLE IF NOT EXISTS announcement_reads (
    id              BIGSERIAL PRIMARY KEY,
    announcement_id BIGINT NOT NULL,                    -- 公告ID
    user_id         BIGINT NOT NULL,                    -- 已读用户ID
    read_at         TIMESTAMPTZ NOT NULL DEFAULT now(), -- 已读时间
    created_by      BIGINT NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by      BIGINT NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted      BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by      BIGINT NOT NULL DEFAULT 0,
    deleted_at      TIMESTAMPTZ
);

-- 每用户对每条公告仅一条已读记录(幂等标记已读)
CREATE UNIQUE INDEX IF NOT EXISTS uq_ann_reads
    ON announcement_reads(announcement_id, user_id) WHERE NOT is_deleted;

CREATE INDEX IF NOT EXISTS idx_ann_reads_user
    ON announcement_reads(user_id) WHERE NOT is_deleted;

COMMENT ON TABLE announcements IS '通知公告:管理员发布的系统公告,客户端铃铛展示未读,支持类型/置顶/可见范围/有效期';
COMMENT ON COLUMN announcements.id IS '主键';
COMMENT ON COLUMN announcements.title IS '公告标题(展示用,无唯一约束,允许同名)';
COMMENT ON COLUMN announcements.content IS '公告内容(纯文本多行,客户端转义后按段落渲染,同 service_agreements)';
COMMENT ON COLUMN announcements.type IS '类型:notice=通知 / announcement=公告 / maintenance=维护';
COMMENT ON COLUMN announcements.is_pinned IS '是否置顶:TRUE=客户端排序时置前';
COMMENT ON COLUMN announcements.scope IS '可见范围:all=全体用户 / specific=仅 target_user_ids 中的用户';
COMMENT ON COLUMN announcements.target_user_ids IS '目标用户ID数组(scope=specific 时生效;scope=all 时为空)';
COMMENT ON COLUMN announcements.publish_at IS '生效时间(NULL=立即生效;客户端查询时 publish_at IS NULL OR publish_at <= now())';
COMMENT ON COLUMN announcements.expire_at IS '过期时间(NULL=永不过期;客户端查询时 expire_at IS NULL OR expire_at > now())';
COMMENT ON COLUMN announcements.is_enabled IS '是否启用:FALSE=下线,客户端不展示';
COMMENT ON COLUMN announcements.created_by IS '创建人(users.id;0 表示系统自动)';
COMMENT ON COLUMN announcements.created_at IS '创建时间';
COMMENT ON COLUMN announcements.updated_by IS '修改人(users.id;0 表示系统自动)';
COMMENT ON COLUMN announcements.updated_at IS '修改时间';
COMMENT ON COLUMN announcements.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除';
COMMENT ON COLUMN announcements.deleted_by IS '删除人(users.id;0 表示系统自动/未删除)';
COMMENT ON COLUMN announcements.deleted_at IS '删除时间(未删除为 NULL)';

COMMENT ON TABLE announcement_reads IS '公告已读记录:每用户对每条公告的已读状态,客户端铃铛未读计数用';
COMMENT ON COLUMN announcement_reads.id IS '主键';
COMMENT ON COLUMN announcement_reads.announcement_id IS '公告ID(announcements.id)';
COMMENT ON COLUMN announcement_reads.user_id IS '已读用户ID(users.id)';
COMMENT ON COLUMN announcement_reads.read_at IS '已读时间';
COMMENT ON COLUMN announcement_reads.created_by IS '创建人(users.id;0 表示系统自动)';
COMMENT ON COLUMN announcement_reads.created_at IS '创建时间';
COMMENT ON COLUMN announcement_reads.updated_by IS '修改人(users.id;0 表示系统自动)';
COMMENT ON COLUMN announcement_reads.updated_at IS '修改时间';
COMMENT ON COLUMN announcement_reads.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除';
COMMENT ON COLUMN announcement_reads.deleted_by IS '删除人(users.id;0 表示系统自动/未删除)';
COMMENT ON COLUMN announcement_reads.deleted_at IS '删除时间(未删除为 NULL)';

