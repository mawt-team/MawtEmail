-- 086_user_protocol_prefs.sql:用户级协议访问开关(对标网易邮箱「POP3/SMTP/IMAP」设置页)。(历史编号 061,重命名以消除重复编号)
-- imap_enabled:是否允许该用户通过 IMAP 客户端访问邮箱(默认 TRUE=允许)。
-- pop3_enabled:是否允许该用户通过 POP3 客户端下载邮件(默认 TRUE=允许)。
-- 注:SMTP 提交端不做用户级禁用(Webmail 发信同样走 SMTP,禁用会导致无法发信)。

ALTER TABLE user_prefs
    ADD COLUMN IF NOT EXISTS imap_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS pop3_enabled BOOLEAN NOT NULL DEFAULT TRUE;

COMMENT ON COLUMN user_prefs.imap_enabled IS '是否允许通过 IMAP 客户端访问邮箱:TRUE=允许(默认),FALSE=禁用';
COMMENT ON COLUMN user_prefs.pop3_enabled IS '是否允许通过 POP3 客户端下载邮件:TRUE=允许(默认),FALSE=禁用';
