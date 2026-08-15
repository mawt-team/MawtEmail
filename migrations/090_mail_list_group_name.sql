-- 邮件群归属分组:客户端创建邮件群时可选择放入某个联系人分组(仅创建者视角的快照,不建外键)。
ALTER TABLE mail_lists
    ADD COLUMN group_name TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN mail_lists.group_name IS '群归属的联系人分组名(创建时选择;空=未分组;分组删除后群回落到未分组)';
