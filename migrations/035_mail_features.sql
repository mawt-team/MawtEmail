-- 035_mail_features.sql:邮件功能增强(重要度/稍后提醒/会话静音、标签系统、邮件模板、用户偏好扩展)。

-- 1) mail_messages:重要度、稍后提醒、会话静音
ALTER TABLE mail_messages
    ADD COLUMN IF NOT EXISTS important    BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS snooze_until TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS muted       BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN mail_messages.important IS '重要度标记(用户手动标记的高优先级邮件)';
COMMENT ON COLUMN mail_messages.snooze_until IS '稍后提醒时间(NULL=未设置;到点后邮件重新出现在原文件夹)';
COMMENT ON COLUMN mail_messages.muted IS '会话静音:TRUE=该会话的新邮件不再触发新邮件通知';

-- 2) user_prefs:撤销发送/远程图片/列表密度/回复前缀/垃圾箱清理/容量预警/编辑器字号
ALTER TABLE user_prefs
    ADD COLUMN IF NOT EXISTS undo_send_seconds    INT     NOT NULL DEFAULT 10,
    ADD COLUMN IF NOT EXISTS load_remote_images   BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS list_density         TEXT    NOT NULL DEFAULT 'compact',
    ADD COLUMN IF NOT EXISTS reply_prefix         TEXT    NOT NULL DEFAULT 'language',
    ADD COLUMN IF NOT EXISTS trash_auto_purge_days INT    NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS quota_warn_percent   INT     NOT NULL DEFAULT 90,
    ADD COLUMN IF NOT EXISTS compose_font_size    INT     NOT NULL DEFAULT 14;

COMMENT ON COLUMN user_prefs.undo_send_seconds IS '发送撤销窗口(秒):0=禁用;发送后在该时长内可撤回';
COMMENT ON COLUMN user_prefs.load_remote_images IS '是否自动加载邮件中的远程图片(FALSE=默认拦截,点击后按需加载)';
COMMENT ON COLUMN user_prefs.list_density IS '邮件列表密度:compact=紧凑,comfortable=舒适';
COMMENT ON COLUMN user_prefs.reply_prefix IS '回复/转发主题前缀:language=跟随界面语言,text=回复/转发,code=Re:/Fw:';
COMMENT ON COLUMN user_prefs.trash_auto_purge_days IS '垃圾箱自动清理天数(0=禁用;超过该天数的垃圾箱邮件自动物理删除)';
COMMENT ON COLUMN user_prefs.quota_warn_percent IS '容量预警阈值百分比(用量超过时前端显示警示)';
COMMENT ON COLUMN user_prefs.compose_font_size IS '写信编辑器默认字号(px)';

-- 3) mail_labels:用户标签(左侧栏「标签」分组展示)
CREATE TABLE IF NOT EXISTS mail_labels (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT  NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name        TEXT    NOT NULL,
    color       TEXT    NOT NULL DEFAULT '#3b82f6',
    created_by  BIGINT  NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT  NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT  NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);
-- 软删除兼容:同名标签可重建
CREATE UNIQUE INDEX IF NOT EXISTS uq_mail_labels_user_name
    ON mail_labels(user_id, lower(name)) WHERE NOT is_deleted;

-- 4) mail_label_links:邮件-标签关联
CREATE TABLE IF NOT EXISTS mail_label_links (
    id          BIGSERIAL PRIMARY KEY,
    mail_id     BIGINT  NOT NULL REFERENCES mail_messages(id) ON DELETE CASCADE,
    label_id    BIGINT  NOT NULL REFERENCES mail_labels(id) ON DELETE CASCADE,
    created_by  BIGINT  NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT  NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT  NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_mail_label_links_pair
    ON mail_label_links(mail_id, label_id) WHERE NOT is_deleted;
CREATE INDEX IF NOT EXISTS idx_mail_label_links_label
    ON mail_label_links(label_id) WHERE NOT is_deleted;

-- 5) mail_templates:写信模板(右侧面板「模板」标签页)
CREATE TABLE IF NOT EXISTS mail_templates (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT  NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name        TEXT    NOT NULL,
    subject     TEXT    NOT NULL DEFAULT '',
    body        TEXT    NOT NULL DEFAULT '',
    html        TEXT    NOT NULL DEFAULT '',
    created_by  BIGINT  NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT  NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT  NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_mail_templates_user_name
    ON mail_templates(user_id, lower(name)) WHERE NOT is_deleted;

-- 表注释
COMMENT ON TABLE mail_labels IS '用户邮件标签(可给邮件打多个标签,左侧栏按标签分组展示)';
COMMENT ON TABLE mail_label_links IS '邮件与标签的多对多关联';
COMMENT ON TABLE mail_templates IS '写信模板(主题+正文+HTML 正文)';
