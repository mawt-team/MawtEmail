-- 邮件读写设置项持久化(会话聚合/发件人头像/推广聚合/读后标已读/快捷文件夹)
ALTER TABLE user_prefs
    ADD COLUMN IF NOT EXISTS thread_aggregate_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS show_sender_avatar       BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS promo_aggregate_enabled  BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS mark_read_after_open     BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS show_quick_folders       BOOLEAN NOT NULL DEFAULT TRUE;

COMMENT ON COLUMN user_prefs.thread_aggregate_enabled IS '邮件列表：会话聚合';
COMMENT ON COLUMN user_prefs.show_sender_avatar       IS '邮件列表：显示发件人头像';
COMMENT ON COLUMN user_prefs.promo_aggregate_enabled  IS '邮件列表：推广邮件聚合';
COMMENT ON COLUMN user_prefs.mark_read_after_open     IS '阅读邮件后立即标为已读';
COMMENT ON COLUMN user_prefs.show_quick_folders       IS '文件夹列表：显示快捷文件夹';
