-- 056_outbox_message_id.sql:outbox 表新增 message_id 列(关联 mail_messages.message_id 用)。
-- 入队时从邮件头解析 Message-ID 写入,供邮件审查列表 LEFT JOIN 关联发送状态。

ALTER TABLE outbox ADD COLUMN IF NOT EXISTS message_id TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_outbox_message_id ON outbox(message_id) WHERE message_id != '';

COMMENT ON COLUMN outbox.message_id IS '原始邮件 Message-ID 头(关联 mail_messages.message_id 用;入队时从邮件头解析)';
