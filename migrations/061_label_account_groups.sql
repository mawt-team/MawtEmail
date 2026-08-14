-- 061_label_account_groups.sql:标签组与标签按邮箱账号隔离(对标网易邮箱大师「标签管理」)。
-- 每个邮箱账号(本地账号 + 每个外部代收账号)拥有独立的标签组与标签体系,
-- 解决「标签未按账号分组管理」以及「未分组无法删除/重命名」的问题。

-- 1) label_groups 增加账号归属
ALTER TABLE label_groups
    ADD COLUMN IF NOT EXISTS account_id BIGINT NOT NULL DEFAULT 0;

COMMENT ON COLUMN label_groups.account_id IS '所属邮箱账号:0=本地账号,>0=外部代收账号(external_accounts.id)';

-- 原唯一索引改为包含 account_id,允许不同账号拥有同名分组
DROP INDEX IF EXISTS uq_label_groups_user_name;
CREATE UNIQUE INDEX IF NOT EXISTS uq_label_groups_user_account_name
    ON label_groups (user_id, account_id, lower(name)) WHERE NOT is_deleted;

DROP INDEX IF EXISTS idx_label_groups_user_order;
CREATE INDEX IF NOT EXISTS idx_label_groups_user_account_order
    ON label_groups (user_id, account_id, sort_order) WHERE NOT is_deleted;

-- 2) mail_labels 增加账号归属
ALTER TABLE mail_labels
    ADD COLUMN IF NOT EXISTS account_id BIGINT NOT NULL DEFAULT 0;

COMMENT ON COLUMN mail_labels.account_id IS '所属邮箱账号:0=本地账号,>0=外部代收账号(external_accounts.id);标签只能打在同账号邮件上';

-- 原唯一索引改为包含 account_id,允许不同账号拥有同名标签
DROP INDEX IF EXISTS uq_mail_labels_user_name;
CREATE UNIQUE INDEX IF NOT EXISTS uq_mail_labels_user_account_name
    ON mail_labels (user_id, account_id, lower(name)) WHERE NOT is_deleted;

DROP INDEX IF EXISTS idx_mail_labels_group;
CREATE INDEX IF NOT EXISTS idx_mail_labels_account_group
    ON mail_labels (user_id, account_id, group_id, sort_order) WHERE NOT is_deleted;

-- 3) 为每个已有账号创建默认「未分组」标签组
-- 本地账号(account_id=0) + 该用户下所有未删除的外部账号
INSERT INTO label_groups (user_id, account_id, name, sort_order, created_by, updated_by)
SELECT DISTINCT u.user_id, u.account_id, '未分组', 0, 0, 0
FROM (
    SELECT user_id, 0::BIGINT AS account_id FROM mail_labels WHERE NOT is_deleted
    UNION
    SELECT user_id, 0::BIGINT AS account_id FROM label_groups WHERE NOT is_deleted
    UNION
    SELECT user_id, id AS account_id FROM external_accounts WHERE NOT is_deleted
) u
ON CONFLICT (user_id, account_id, lower(name)) WHERE NOT is_deleted DO NOTHING;

-- 4) 将 group_id=0 的标签迁移到对应账号的「未分组」组
-- 标签的 account_id 已经由步骤 2 的 DEFAULT 0 填充,外部账号标签需要后续手动归属或新建时指定
UPDATE mail_labels l
SET group_id = g.id
FROM label_groups g
WHERE g.user_id = l.user_id
  AND g.account_id = l.account_id
  AND lower(g.name) = '未分组'
  AND l.group_id = 0
  AND NOT l.is_deleted
  AND NOT g.is_deleted;
