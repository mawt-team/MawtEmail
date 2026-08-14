-- 034_mail_invites.sql:会议邀请(V7 路线图)。
-- mail_messages 记录邀请标识,阅读页展示「接受/暂定/拒绝」操作条。

ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS invite_uid TEXT NOT NULL DEFAULT '';
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS invite_organizer TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN mail_messages.invite_uid IS '会议邀请 UID(text/calendar METHOD:REQUEST 解析,空=非邀请)';
COMMENT ON COLUMN mail_messages.invite_organizer IS '邀请发起人邮箱(供回复回执)';
