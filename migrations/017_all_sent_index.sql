-- 017_all_sent_index.sql:「所有已发送」虚拟视图的部分索引。
-- 查询形态:user_id + lower(from_address) 等值 + folder <> 'trash' + NOT is_deleted,按 date 倒序分页。

CREATE INDEX IF NOT EXISTS idx_mail_user_allsent
    ON mail_messages (user_id, lower(from_address), date DESC)
    WHERE folder <> 'trash' AND NOT is_deleted;
