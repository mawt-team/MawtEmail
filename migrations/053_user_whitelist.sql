-- 053_user_whitelist.sql:用户级收信白名单(阶段四「黑白名单在投递前生效」补全)。
-- 命中白名单的发件人(精确地址或 @域名)在 SMTP 投递时跳过反垃圾与黑名单判定,直接进收件箱。
-- 与 blacklist 同规则匹配:完整地址或 @域名(含子域,点边界)。

ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS whitelist TEXT;

COMMENT ON COLUMN user_prefs.whitelist IS '收信白名单 JSON 数组(如 ["alice@example.com","@trusted.com"];空=不限);命中者跳过反垃圾/黑名单直接进收件箱';
