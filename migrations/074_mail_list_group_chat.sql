-- 074_mail_list_group_chat.sql:邮件群「微信群化」升级(对标微信群聊体验)。
-- 1) mail_lists 增列 announcement(群公告,群主可改);
-- 2) 新增 mail_list_settings(每用户每群设置:备注/本群昵称/免打扰/置顶/显示成员昵称/删除群聊本地隐藏);
-- 3) 新增 mail_list_mentions(@成员提醒:群邮件中 @ 某成员时写入,客户端铃铛展示)。

-- 群公告(群主权限维护,成员可见)
ALTER TABLE mail_lists
    ADD COLUMN IF NOT EXISTS announcement TEXT NOT NULL DEFAULT '';  -- 群公告(空=无公告)

COMMENT ON COLUMN mail_lists.announcement IS '群公告(群主维护,成员可见;空串=无公告)';

-- 每用户每群的个性化设置(对标微信群聊设置:备注/昵称/免打扰/置顶/显示昵称/删除群聊)
CREATE TABLE IF NOT EXISTS mail_list_settings (
    id             BIGSERIAL   PRIMARY KEY,
    list_id        BIGINT      NOT NULL REFERENCES mail_lists(id) ON DELETE CASCADE, -- 邮件群 ID
    user_id        BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,     -- 设置归属用户
    note           TEXT        NOT NULL DEFAULT '', -- 群聊备注(仅自己可见)
    nickname       TEXT        NOT NULL DEFAULT '', -- 我在本群的昵称(空=显示地址)
    mute           BOOLEAN     NOT NULL DEFAULT FALSE, -- 消息免打扰(新群邮件不再产生铃铛提醒)
    pinned         BOOLEAN     NOT NULL DEFAULT FALSE, -- 置顶聊天(群列表置顶展示)
    show_nickname  BOOLEAN     NOT NULL DEFAULT FALSE, -- 显示群成员昵称(成员列表展示昵称优先于地址)
    hidden         BOOLEAN     NOT NULL DEFAULT FALSE, -- 删除群聊(本地隐藏,群仍存在)
    -- 标准软删除字段(AGENTS.md §3.1)
    created_by     BIGINT      NOT NULL DEFAULT 0,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by     BIGINT      NOT NULL DEFAULT 0,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted     BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by     BIGINT      NOT NULL DEFAULT 0,
    deleted_at     TIMESTAMPTZ NULL
);

-- 每用户每群唯一一行设置(软删后可重建)
CREATE UNIQUE INDEX IF NOT EXISTS idx_list_settings_unique
    ON mail_list_settings (list_id, user_id) WHERE NOT is_deleted;

-- 按用户查询其全部群的设置(群列表渲染)
CREATE INDEX IF NOT EXISTS idx_list_settings_user
    ON mail_list_settings (user_id, pinned DESC, updated_at DESC) WHERE NOT is_deleted;

-- @成员提醒:群邮件命中 X-Mawt-Mentions 头时,为被 @ 的本地成员写入一条提醒
CREATE TABLE IF NOT EXISTS mail_list_mentions (
    id           BIGSERIAL   PRIMARY KEY,
    list_id      BIGINT      NOT NULL REFERENCES mail_lists(id) ON DELETE CASCADE, -- 邮件群 ID
    user_id      BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,     -- 被 @ 的用户
    from_address TEXT        NOT NULL, -- 发件人完整地址
    subject      TEXT        NOT NULL DEFAULT '', -- 邮件主题
    read_at      TIMESTAMPTZ NULL,     -- 已读时间(未读为 NULL)
    -- 标准软删除字段(AGENTS.md §3.1)
    created_by   BIGINT      NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by   BIGINT      NOT NULL DEFAULT 0,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted   BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by   BIGINT      NOT NULL DEFAULT 0,
    deleted_at   TIMESTAMPTZ NULL
);

-- 铃铛未读角标:按用户查未读提醒
CREATE INDEX IF NOT EXISTS idx_list_mentions_user_unread
    ON mail_list_mentions (user_id, read_at) WHERE NOT is_deleted AND read_at IS NULL;

-- 群维度倒序浏览(清空/调试用)
CREATE INDEX IF NOT EXISTS idx_list_mentions_list
    ON mail_list_mentions (list_id, created_at DESC) WHERE NOT is_deleted;

COMMENT ON TABLE mail_list_settings IS '邮件群个性化设置(每用户每群一行;对标微信群聊设置)';
COMMENT ON COLUMN mail_list_settings.id IS '自增主键';
COMMENT ON COLUMN mail_list_settings.list_id IS '邮件群 ID(mail_lists.id)';
COMMENT ON COLUMN mail_list_settings.user_id IS '设置归属用户(users.id)';
COMMENT ON COLUMN mail_list_settings.note IS '群聊备注(仅自己可见,如:项目A群)';
COMMENT ON COLUMN mail_list_settings.nickname IS '我在本群的昵称(空=显示邮箱地址)';
COMMENT ON COLUMN mail_list_settings.mute IS '消息免打扰(开启后该群新邮件不再产生铃铛提醒)';
COMMENT ON COLUMN mail_list_settings.pinned IS '置顶聊天(群列表置顶展示)';
COMMENT ON COLUMN mail_list_settings.show_nickname IS '显示群成员昵称(成员列表昵称优先于地址)';
COMMENT ON COLUMN mail_list_settings.hidden IS '删除群聊(本地隐藏,群仍存在,重新搜索可加入)';
COMMENT ON COLUMN mail_list_settings.created_by IS '创建人(users.id;0=系统)';
COMMENT ON COLUMN mail_list_settings.created_at IS '创建时间';
COMMENT ON COLUMN mail_list_settings.updated_by IS '修改人(users.id;0=系统)';
COMMENT ON COLUMN mail_list_settings.updated_at IS '修改时间';
COMMENT ON COLUMN mail_list_settings.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除';
COMMENT ON COLUMN mail_list_settings.deleted_by IS '删除人(users.id;0=系统/未删除)';
COMMENT ON COLUMN mail_list_settings.deleted_at IS '删除时间(未删除为 NULL)';

COMMENT ON TABLE mail_list_mentions IS '@成员提醒:群邮件中 @ 某成员时写入一条,客户端铃铛展示';
COMMENT ON COLUMN mail_list_mentions.id IS '自增主键';
COMMENT ON COLUMN mail_list_mentions.list_id IS '邮件群 ID(mail_lists.id)';
COMMENT ON COLUMN mail_list_mentions.user_id IS '被 @ 的用户(users.id)';
COMMENT ON COLUMN mail_list_mentions.from_address IS '发件人完整地址';
COMMENT ON COLUMN mail_list_mentions.subject IS '邮件主题(铃铛展示用)';
COMMENT ON COLUMN mail_list_mentions.read_at IS '已读时间(未读为 NULL)';
COMMENT ON COLUMN mail_list_mentions.created_by IS '创建人(users.id;0=系统)';
COMMENT ON COLUMN mail_list_mentions.created_at IS '创建时间';
COMMENT ON COLUMN mail_list_mentions.updated_by IS '修改人(users.id;0=系统)';
COMMENT ON COLUMN mail_list_mentions.updated_at IS '修改时间';
COMMENT ON COLUMN mail_list_mentions.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除';
COMMENT ON COLUMN mail_list_mentions.deleted_by IS '删除人(users.id;0=系统/未删除)';
COMMENT ON COLUMN mail_list_mentions.deleted_at IS '删除时间(未删除为 NULL)';

