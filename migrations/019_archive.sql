-- 019_archive.sql:自动归档策略(V4 路线图:归档文件夹与自动归档策略)。
-- 归档文件夹 archive 为标准文件夹(与 inbox/sent 同级),策略存于 user_prefs。

ALTER TABLE user_prefs
    ADD COLUMN IF NOT EXISTS archive_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS archive_days    INT     NOT NULL DEFAULT 30;

COMMENT ON COLUMN user_prefs.archive_enabled IS '是否启用自动归档:TRUE=收件箱中超过 archive_days 天的邮件自动移入归档文件夹';
COMMENT ON COLUMN user_prefs.archive_days IS '自动归档天数阈值(收件箱中早于该天数的邮件被归档)';
