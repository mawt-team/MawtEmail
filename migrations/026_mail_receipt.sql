-- 026_mail_receipt.sql:已读回执(V6 路线图)。
-- receipt_requested:收件侧标记(原邮件请求已读回执);receipt_received:发件侧标记(已收到回执)。

ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS receipt_requested BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS receipt_received BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN mail_messages.receipt_requested IS '发件方请求已读回执(携带 Disposition-Notification-To 头)';
COMMENT ON COLUMN mail_messages.receipt_received IS '已收到该邮件的已读回执(本系统回执经 X-Mawt-Receipt 识别)';
