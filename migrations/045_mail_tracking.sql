-- 045_mail_tracking.sql:邮件追踪(写信页面改版:发件人可查看对方是否已读)。
-- 发件人开启追踪后,每封邮件为每个收件人生成随机令牌,正文 HTML 尾部嵌入 1px 追踪像素,
-- 收件人加载正文时经公开端点 /api/v1/track/{token} 幂等标记已读(以 Message-ID 关联邮件)。

CREATE TABLE mail_tracking (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT       NOT NULL REFERENCES users(id),
    message_id  TEXT         NOT NULL,
    recipient   TEXT         NOT NULL,
    token       TEXT         NOT NULL,
    is_read     BOOLEAN      NOT NULL DEFAULT FALSE,
    read_at     TIMESTAMPTZ,
    created_by  BIGINT       NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_by  BIGINT       NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN      NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT       NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

-- 令牌唯一(公开 URL 不可枚举,随机生成)
CREATE UNIQUE INDEX idx_mail_tracking_token ON mail_tracking (token);
-- 同一发件人同封邮件同收件人仅一条追踪记录(软删后可重建)
CREATE UNIQUE INDEX idx_mail_tracking_mail ON mail_tracking (user_id, message_id, recipient) WHERE NOT is_deleted;

-- 始终请求已读回执(写信「更多」菜单:勾选后默认所有邮件携带回执请求)
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS always_receipt BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON TABLE mail_tracking IS '邮件追踪记录(发件人开启追踪后按收件人记录已读状态)';
COMMENT ON COLUMN mail_tracking.user_id IS '发件人(users.id)';
COMMENT ON COLUMN mail_tracking.message_id IS '被追踪邮件的 Message-ID(与 mail_messages.message_id 对应)';
COMMENT ON COLUMN mail_tracking.recipient IS '收件人地址';
COMMENT ON COLUMN mail_tracking.token IS '追踪像素令牌(随机生成,公开 URL 不可枚举)';
COMMENT ON COLUMN mail_tracking.is_read IS '收件人是否已加载正文(即已读)';
COMMENT ON COLUMN mail_tracking.read_at IS '首次加载(已读)时间,未读为 NULL';
COMMENT ON COLUMN user_prefs.always_receipt IS '写信默认请求已读回执(勾选「始终已读回执」后为 TRUE)';
