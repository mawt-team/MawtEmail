-- 040_appearance_prefs.sql:外观偏好服务端持久化(V9 优化)。
-- 外观(主题模式/配色/字体/圆角)原本只存浏览器 localStorage,现加列随 /prefs 同步,多端一致。
-- 空串=该端从未保存过外观,前端以其本地设置继续工作。

ALTER TABLE user_prefs
    ADD COLUMN IF NOT EXISTS appearance_mode   TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS appearance_accent TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS appearance_font   TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS appearance_radius TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN user_prefs.appearance_mode IS '外观:主题模式(light/dark/system;空=未保存过)';
COMMENT ON COLUMN user_prefs.appearance_accent IS '外观:配色主题(空=未保存过)';
COMMENT ON COLUMN user_prefs.appearance_font IS '外观:界面字体(空=未保存过)';
COMMENT ON COLUMN user_prefs.appearance_radius IS '外观:圆角样式(none/small/large;空=未保存过)';
