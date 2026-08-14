-- 088_mail_list_group_management.sql:邮件群「群管理」:群名修改权限开关(仅群主/群管理员可改名)。

ALTER TABLE mail_lists
    ADD COLUMN IF NOT EXISTS rename_by_manager_only BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN mail_lists.rename_by_manager_only IS '仅群主/群管理员可修改群聊名称(TRUE=开启,FALSE=全体成员可改;群公告仍仅群主/群管理员可改)';
