-- 081_search_filters.sql:高级搜索过滤条件(V5 路线图)。(历史编号 021,重命名以消除重复编号)
-- 1) mail_messages 增加 has_attachment(是否含附件),供搜索按「有无附件」过滤;
--    虚拟视图(未读/星标)查询补部分索引。

ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS has_attachment BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN mail_messages.has_attachment IS '是否含附件(入库时由 MIME 解析判定,供搜索过滤)';

-- 虚拟视图查询索引:未读视图按用户 + 未读过滤
CREATE INDEX IF NOT EXISTS idx_mail_user_unread ON mail_messages (user_id, date DESC) WHERE NOT is_read AND NOT is_deleted;
-- 星标视图按用户 + 星标过滤
CREATE INDEX IF NOT EXISTS idx_mail_user_starred ON mail_messages (user_id, date DESC) WHERE starred AND NOT is_deleted;
