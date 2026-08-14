-- 072: 邮件最近活动时间戳(「最新查看」类型筛选:最近查看/回复/转发/编辑/收藏)
-- 对标网易邮箱大师「最近查看」菜单:recent 虚拟视图在近 7 天基础上,
-- 可按活动类型进一步筛选(查看/回复/转发/编辑/收藏),时间戳由对应操作写入。

ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS viewed_at TIMESTAMPTZ NULL;
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS replied_at TIMESTAMPTZ NULL;
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS forwarded_at TIMESTAMPTZ NULL;
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS edited_at TIMESTAMPTZ NULL;
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS starred_at TIMESTAMPTZ NULL;

-- 最近查看/回复/转发/编辑/收藏都在「近 7 天」窗口内过滤,单列索引意义有限;
-- 加一个 user_id 维度前缀索引,避免全表 user 过滤时扫描过大。
CREATE INDEX IF NOT EXISTS idx_mail_recent_viewed
ON mail_messages (user_id, viewed_at DESC) WHERE NOT is_deleted;
CREATE INDEX IF NOT EXISTS idx_mail_recent_replied
ON mail_messages (user_id, replied_at DESC) WHERE NOT is_deleted;
CREATE INDEX IF NOT EXISTS idx_mail_recent_forwarded
ON mail_messages (user_id, forwarded_at DESC) WHERE NOT is_deleted;
CREATE INDEX IF NOT EXISTS idx_mail_recent_edited
ON mail_messages (user_id, edited_at DESC) WHERE NOT is_deleted;
CREATE INDEX IF NOT EXISTS idx_mail_recent_starred
ON mail_messages (user_id, starred_at DESC) WHERE NOT is_deleted;

COMMENT ON COLUMN mail_messages.viewed_at IS '最近查看时间(打开详情/标记已读时写入;NULL=从未查看)';
COMMENT ON COLUMN mail_messages.replied_at IS '最近回复时间(发送回复/IMAP 置 \Answered 时写入;NULL=从未回复)';
COMMENT ON COLUMN mail_messages.forwarded_at IS '最近转发时间(发送转发时写入;NULL=从未转发)';
COMMENT ON COLUMN mail_messages.edited_at IS '最近编辑时间(草稿保存/重新编辑时写入;NULL=从未编辑)';
COMMENT ON COLUMN mail_messages.starred_at IS '最近收藏时间(打红旗时写入,取消红旗时置 NULL)';
