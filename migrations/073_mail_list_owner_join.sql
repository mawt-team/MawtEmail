-- 073_mail_list_owner_join.sql:客户端通讯录「创建/加入邮件群」(对标网易邮箱大师)。
-- 普通用户可在通讯录创建邮件群(本人所在域),成为群主并自动入群;
-- 其他用户(可含外部邮箱)提交加入申请,群主审批通过后成为成员。
-- mail_lists 增列 owner_id(群主)、name(群显示名);新增 mail_list_join_requests 申请审批表。

ALTER TABLE mail_lists
    ADD COLUMN IF NOT EXISTS owner_id BIGINT NOT NULL DEFAULT 0,   -- 群主(users.id;0=管理员创建)
    ADD COLUMN IF NOT EXISTS name     TEXT   NOT NULL DEFAULT '';  -- 群显示名(缺省取地址 local part)

-- 加入申请表:同一邮件组同一邮箱仅允许一条待审申请(驳回后可重新申请)
CREATE TABLE IF NOT EXISTS mail_list_join_requests (
    id          BIGSERIAL   PRIMARY KEY,
    list_id     BIGINT      NOT NULL REFERENCES mail_lists(id) ON DELETE CASCADE,
    user_id     BIGINT      NOT NULL DEFAULT 0, -- 申请人(users.id;0=外部邮箱)
    email       TEXT        NOT NULL,           -- 申请人邮箱(可为外部地址)
    name        TEXT        NOT NULL DEFAULT '',-- 申请人姓名(自报)
    reason      TEXT        NOT NULL DEFAULT '',-- 加入理由
    status      TEXT        NOT NULL DEFAULT 'pending', -- pending / approved / rejected
    reviewed_by BIGINT      NOT NULL DEFAULT 0, -- 审批人(群主 users.id;0=未审批)
    reviewed_at TIMESTAMPTZ NULL,               -- 审批时间(未审批为 NULL)
    -- 标准软删除字段(AGENTS.md §3.1)
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT      NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ NULL
);

-- 同一邮件组同一邮箱的待审申请唯一(软删后可重新申请)
CREATE UNIQUE INDEX IF NOT EXISTS idx_list_join_req_unique
    ON mail_list_join_requests (list_id, lower(email)) WHERE status = 'pending' AND NOT is_deleted;

-- 群主按组查申请
CREATE INDEX IF NOT EXISTS idx_list_join_req_list_status
    ON mail_list_join_requests (list_id, status, created_at) WHERE NOT is_deleted;

-- 用户查询自己的申请状态
CREATE INDEX IF NOT EXISTS idx_list_join_req_user
    ON mail_list_join_requests (user_id, status) WHERE NOT is_deleted;

COMMENT ON COLUMN mail_lists.owner_id IS '群主用户 ID(users.id;0=管理员创建的系统邮件组)';
COMMENT ON COLUMN mail_lists.name IS '群显示名(缺省取地址 local part)';

COMMENT ON TABLE mail_list_join_requests IS '邮件群加入申请表(对标网易邮箱大师);用户提交申请,群主审批通过后成为成员';
COMMENT ON COLUMN mail_list_join_requests.id IS '自增主键';
COMMENT ON COLUMN mail_list_join_requests.list_id IS '邮件组 ID(mail_lists.id)';
COMMENT ON COLUMN mail_list_join_requests.user_id IS '申请人用户 ID(users.id;0=外部邮箱地址)';
COMMENT ON COLUMN mail_list_join_requests.email IS '申请人邮箱(可为外部地址,批准后作为成员地址)';
COMMENT ON COLUMN mail_list_join_requests.name IS '申请人自报姓名';
COMMENT ON COLUMN mail_list_join_requests.reason IS '加入理由(用户填写)';
COMMENT ON COLUMN mail_list_join_requests.status IS '审批状态:pending(待审)/approved(通过)/rejected(驳回)';
COMMENT ON COLUMN mail_list_join_requests.reviewed_by IS '审批人用户 ID(群主 users.id;0=未审批)';
COMMENT ON COLUMN mail_list_join_requests.reviewed_at IS '审批时间(未审批为 NULL)';
COMMENT ON COLUMN mail_list_join_requests.created_by IS '创建人(users.id;0=系统)';
COMMENT ON COLUMN mail_list_join_requests.created_at IS '创建时间';
COMMENT ON COLUMN mail_list_join_requests.updated_by IS '修改人(users.id;0=系统)';
COMMENT ON COLUMN mail_list_join_requests.updated_at IS '修改时间';
COMMENT ON COLUMN mail_list_join_requests.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除';
COMMENT ON COLUMN mail_list_join_requests.deleted_by IS '删除人(users.id;0=系统/未删除)';
COMMENT ON COLUMN mail_list_join_requests.deleted_at IS '删除时间(未删除为 NULL)';

