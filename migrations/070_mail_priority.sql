-- 070_mail_priority.sql:紧急邮件标记(收信端解析优先级头后入库,列表/阅读页展示)。
-- 发信端已写入 X-Priority/X-MSMail-Priority;此处补齐收信端解析与展示链路。

ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS priority BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN mail_messages.priority IS '紧急邮件(发件方携带 X-Priority ≤2 / Importance / X-MSMail-Priority 头)';
