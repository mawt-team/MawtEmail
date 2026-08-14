-- 邮件级备注字段
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS note TEXT;

COMMENT ON COLUMN mail_messages.note IS '邮件级备注(用户自定义)';
