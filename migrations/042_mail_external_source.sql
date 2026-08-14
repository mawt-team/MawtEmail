-- 042: 邮件外部来源标记(多账户聚合)
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS external_account_id BIGINT NULL REFERENCES external_accounts(id);

CREATE INDEX IF NOT EXISTS idx_mail_external
    ON mail_messages(user_id, external_account_id)
    WHERE external_account_id IS NOT NULL AND NOT is_deleted;

COMMENT ON COLUMN mail_messages.external_account_id IS '外部账号来源(POP3/IMAP 代收标记,NULL=本地邮件)';
