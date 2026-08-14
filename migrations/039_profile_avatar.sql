-- 039_profile_avatar.sql:个人中心(V8 完善)。
-- 用户头像以客户端缩图后的 data URL 存于偏好表,随 /prefs 读写,不新增端点。

ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS avatar TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN user_prefs.avatar IS '用户头像(data URL,客户端缩至 128px;空串=未设置)';
