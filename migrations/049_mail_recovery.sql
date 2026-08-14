-- 049_mail_recovery.sql:邮件误删恢复(对标网易付费项「邮件误删恢复」,本项目免费)。
-- 垃圾箱「彻底删除」不再立即物理删除:邮件文件移入用户 Maildir 的 Recovery 目录,
-- 索引行软删并记录 purged_at;在 limits.mail_recovery_days 天内可一键恢复,过期后由后台任务物理清除。

ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS purged_at TIMESTAMPTZ;

COMMENT ON COLUMN mail_messages.purged_at IS '进入可恢复区的时间(彻底删除时写入;NULL=非误删恢复来源,不可恢复)';

-- 可恢复列表与到期清理都按 purged_at 扫描
CREATE INDEX IF NOT EXISTS idx_mail_messages_purged
    ON mail_messages (user_id, purged_at DESC) WHERE is_deleted AND purged_at IS NOT NULL;

