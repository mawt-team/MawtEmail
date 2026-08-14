-- 050_appearance_custom.sql:自定义皮肤(对标网易付费项「个性皮肤」,本项目免费)。
-- 用户在预设配色之外可自定义主色与背景色;前端存 hex 值,选中 accent="custom" 时生效。
-- 空值表示未设置(回退到默认 snow 配色)。

ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS appearance_custom_accent TEXT;
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS appearance_custom_bg TEXT;

COMMENT ON COLUMN user_prefs.appearance_custom_accent IS '自定义主色 hex(如 #4f46e5);accent=custom 时生效,空=未设置';
COMMENT ON COLUMN user_prefs.appearance_custom_bg IS '自定义背景色 hex(如 #1a1a2e);accent=custom 时生效,空=未设置';
