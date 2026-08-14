-- 080_group_invites_notifications.sql:邮件群邀请/管理员/入群审核与持久化客户端通知。

ALTER TABLE mail_lists
    ADD COLUMN IF NOT EXISTS join_approval_required BOOLEAN NOT NULL DEFAULT TRUE;

ALTER TABLE mail_list_members
    ADD COLUMN IF NOT EXISTS role TEXT NOT NULL DEFAULT 'member';

UPDATE mail_list_members m
SET role = 'owner', updated_by = l.owner_id, updated_at = now()
FROM mail_lists l
JOIN users u ON u.id = l.owner_id AND NOT u.is_deleted
JOIN domains d ON d.id = u.domain_id AND NOT d.is_deleted
WHERE m.list_id = l.id
  AND lower(m.address) = lower(u.local_part || '@' || d.name)
  AND m.role <> 'owner'
  AND NOT m.is_deleted
  AND NOT l.is_deleted;

CREATE TABLE IF NOT EXISTS mail_list_invitations (
    id              BIGSERIAL PRIMARY KEY,
    list_id         BIGINT NOT NULL REFERENCES mail_lists(id),
    inviter_id      BIGINT NOT NULL,
    invitee_email   TEXT NOT NULL DEFAULT '',
    token_hash      TEXT NOT NULL,
    bypass_approval BOOLEAN NOT NULL DEFAULT FALSE,
    status          TEXT NOT NULL DEFAULT 'pending',
    accepted_by     BIGINT NOT NULL DEFAULT 0,
    accepted_at     TIMESTAMPTZ NULL,
    expires_at      TIMESTAMPTZ NOT NULL,
    created_by      BIGINT NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by      BIGINT NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted      BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by      BIGINT NOT NULL DEFAULT 0,
    deleted_at      TIMESTAMPTZ NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_mail_list_invitation_token
    ON mail_list_invitations(token_hash) WHERE NOT is_deleted;
CREATE INDEX IF NOT EXISTS idx_mail_list_invitation_list
    ON mail_list_invitations(list_id, status, created_at DESC) WHERE NOT is_deleted;

CREATE TABLE IF NOT EXISTS user_notifications (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users(id),
    kind        TEXT NOT NULL,
    title       TEXT NOT NULL,
    content     TEXT NOT NULL DEFAULT '',
    action_url  TEXT NOT NULL DEFAULT '',
    read_at     TIMESTAMPTZ NULL,
    created_by  BIGINT NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ NULL
);

CREATE INDEX IF NOT EXISTS idx_user_notifications_user
    ON user_notifications(user_id, created_at DESC) WHERE NOT is_deleted;

COMMENT ON COLUMN mail_lists.join_approval_required IS '普通成员邀请或公开邀请加入时是否需要群主/管理员审批';
COMMENT ON COLUMN mail_list_members.role IS '群角色:owner=群主/admin=群管理员/member=普通成员';
COMMENT ON TABLE mail_list_invitations IS '邮件群邀请:仅存邀请令牌哈希,接受后按邀请人角色和群设置决定直接加入或进入审核';
COMMENT ON COLUMN mail_list_invitations.id IS '主键';
COMMENT ON COLUMN mail_list_invitations.list_id IS '邮件群 ID';
COMMENT ON COLUMN mail_list_invitations.inviter_id IS '邀请人用户 ID';
COMMENT ON COLUMN mail_list_invitations.invitee_email IS '指定受邀邮箱;空表示持链接的登录用户可接受';
COMMENT ON COLUMN mail_list_invitations.token_hash IS '邀请令牌 SHA-256 哈希';
COMMENT ON COLUMN mail_list_invitations.bypass_approval IS '邀请由群主/群管理员发起时为 TRUE';
COMMENT ON COLUMN mail_list_invitations.status IS 'pending/accepted/reviewing/expired';
COMMENT ON COLUMN mail_list_invitations.accepted_by IS '接受邀请的用户 ID';
COMMENT ON COLUMN mail_list_invitations.accepted_at IS '接受时间';
COMMENT ON COLUMN mail_list_invitations.expires_at IS '邀请过期时间';
COMMENT ON COLUMN mail_list_invitations.created_by IS '创建人';
COMMENT ON COLUMN mail_list_invitations.created_at IS '创建时间';
COMMENT ON COLUMN mail_list_invitations.updated_by IS '修改人';
COMMENT ON COLUMN mail_list_invitations.updated_at IS '修改时间';
COMMENT ON COLUMN mail_list_invitations.is_deleted IS '软删除标记';
COMMENT ON COLUMN mail_list_invitations.deleted_by IS '删除人';
COMMENT ON COLUMN mail_list_invitations.deleted_at IS '删除时间';
COMMENT ON TABLE user_notifications IS '客户端持久化通知,已读后保留,用户可软删除';
COMMENT ON COLUMN user_notifications.id IS '主键';
COMMENT ON COLUMN user_notifications.user_id IS '接收用户 ID';
COMMENT ON COLUMN user_notifications.kind IS '通知类型:new_mail/login_alert/group_invite/calendar/task/system';
COMMENT ON COLUMN user_notifications.title IS '通知标题';
COMMENT ON COLUMN user_notifications.content IS '通知正文';
COMMENT ON COLUMN user_notifications.action_url IS '客户端操作链接';
COMMENT ON COLUMN user_notifications.read_at IS '已读时间';
COMMENT ON COLUMN user_notifications.created_by IS '创建人';
COMMENT ON COLUMN user_notifications.created_at IS '创建时间';
COMMENT ON COLUMN user_notifications.updated_by IS '修改人';
COMMENT ON COLUMN user_notifications.updated_at IS '修改时间';
COMMENT ON COLUMN user_notifications.is_deleted IS '软删除标记';
COMMENT ON COLUMN user_notifications.deleted_by IS '删除人';
COMMENT ON COLUMN user_notifications.deleted_at IS '删除时间';
