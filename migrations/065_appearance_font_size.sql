-- 065_appearance_font_size.sql:外观-界面字体大小服务端持久化(V9 增强)。
-- 档位:small/medium/large/xlarge;空串=该端从未保存过,前端以其本地设置继续工作。

ALTER TABLE user_prefs
    ADD COLUMN IF NOT EXISTS appearance_font_size TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN user_prefs.appearance_font_size IS '外观:界面字体大小(small/medium/large/xlarge;空=未保存过)';
