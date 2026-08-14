-- 079_mail_list_member_limit.sql:账户级单个邮件群成员上限。
-- NULL=系统默认 100，0=不限，>0=具体人数。

ALTER TABLE users ADD COLUMN IF NOT EXISTS max_mail_list_members INT NULL;

COMMENT ON COLUMN users.max_mail_list_members IS '单个邮件群成员上限(NULL=系统默认100,0=不限)';
