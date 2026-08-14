-- 054_user_prefs_null_fix.sql:存量 user_prefs 行 NULL 归一(GetUserPrefs 扫描 string 需要非 NULL)。
-- 背景:050/052/053 迁移以无 DEFAULT 的 ADD COLUMN 新增 TEXT 列,迁移前已存在的
-- 用户偏好行在这些列上为 NULL,导致 SELECT 扫描 *string 报错(can't scan NULL into *string),
-- /prefs 接口 500,设置中心全链路读偏好失败。此处一次性归一为空串;
-- 此后 UpsertUserPrefs 总是写入全列(空串),不会再产生 NULL。

UPDATE user_prefs
SET appearance_custom_accent = COALESCE(appearance_custom_accent, ''),
    appearance_custom_bg = COALESCE(appearance_custom_bg, ''),
    login_geo_fence = COALESCE(login_geo_fence, ''),
    whitelist = COALESCE(whitelist, ''),
    updated_at = now()
WHERE appearance_custom_accent IS NULL OR appearance_custom_bg IS NULL
   OR login_geo_fence IS NULL OR whitelist IS NULL;
