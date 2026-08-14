-- 082_notify_prefs.sql:新邮件通知偏好持久化(V5 路线图)。(历史编号 022,重命名以消除重复编号)
-- 通知开关从 localStorage 迁移到服务端 UserPrefs,多端同步。

ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS notify_enabled BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS notify_sound BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN user_prefs.notify_enabled IS '新邮件桌面通知开关(浏览器后台时弹系统通知)';
COMMENT ON COLUMN user_prefs.notify_sound IS '新邮件提示音开关(Web Audio 短音)';
