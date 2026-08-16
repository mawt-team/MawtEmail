-- 091_external_local_link.sql:同域邮箱本地关联(本服务器受管域内的邮箱直接关联,无需 POP3/IMAP 外网验证)。
-- local_user_id 指向被关联的本地用户;非 NULL 时该账号为本地关联,代收直接读取该用户 Maildir,不走网络。

ALTER TABLE external_accounts
    ADD COLUMN IF NOT EXISTS local_user_id BIGINT NULL REFERENCES users(id) ON DELETE CASCADE;

COMMENT ON COLUMN external_accounts.local_user_id IS '同域本地关联的目标用户 ID(NULL=外部 POP3/IMAP 代收;非 NULL 时 provider 固定为 local,拉取直接读取该用户 Maildir,不修改源邮件)';
