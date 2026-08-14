-- 027_mail_filters_ext.sql:过滤规则增强(V6 路线图)。
-- action 新增 move(移动到自定义/内置文件夹),folder 为移动目标。

ALTER TABLE mail_filters ADD COLUMN IF NOT EXISTS folder TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN mail_filters.folder IS 'move 动作的目标文件夹(内置文件夹或用户自定义文件夹)';
