-- 043_list_enhancements.sql:列表增强(V8 G–J 组规划):标签分组、附件名索引、待办置顶。

-- 1) 标签分组(J37):mail_labels 分组字段(空串=未分组)
ALTER TABLE mail_labels ADD COLUMN IF NOT EXISTS label_group TEXT NOT NULL DEFAULT '';
COMMENT ON COLUMN mail_labels.label_group IS '标签分组名(空=未分组;侧栏按 类型/项目/进度/优先级 等分组展示)';

-- 2) 附件名索引(H25):支持按附件名关键词搜索
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS attachment_names TEXT NOT NULL DEFAULT '';
COMMENT ON COLUMN mail_messages.attachment_names IS '附件文件名列表(| 分隔,入库时写入,供附件关键词搜索)';

-- 3) 待办置顶(I30):置顶待办在待办视图排最前
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS pinned BOOLEAN NOT NULL DEFAULT FALSE;
COMMENT ON COLUMN tasks.pinned IS '置顶待办(邮件上下文标为待办后自动置顶)';
