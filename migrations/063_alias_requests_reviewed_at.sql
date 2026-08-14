-- 063_alias_requests_reviewed_at.sql: 靓号别名申请新增审批时间字段。
-- 用于前端展示每条申请的审核时间。

ALTER TABLE alias_requests ADD COLUMN IF NOT EXISTS reviewed_at TIMESTAMPTZ NULL;

COMMENT ON COLUMN alias_requests.reviewed_at IS '审批时间(approved/rejected 时写入;pending 为 NULL)';
