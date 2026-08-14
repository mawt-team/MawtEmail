-- 028_contact_groups.sql:个人联系人组(V6 路线图)。
-- 区别于管理端邮件组(mailing list):仅个人维度的联系人分组,写信收件人可直接选组展开。

CREATE TABLE IF NOT EXISTS contact_groups (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT      NOT NULL,
    name        TEXT        NOT NULL,
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT      NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_contact_groups_user_name ON contact_groups (user_id, name) WHERE NOT is_deleted;

CREATE TABLE IF NOT EXISTS contact_group_members (
    id          BIGSERIAL PRIMARY KEY,
    group_id    BIGINT      NOT NULL REFERENCES contact_groups(id) ON DELETE CASCADE,
    contact_id  BIGINT      NOT NULL REFERENCES contacts(id) ON DELETE CASCADE,
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT      NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_contact_group_members ON contact_group_members (group_id, contact_id) WHERE NOT is_deleted;
CREATE INDEX IF NOT EXISTS idx_contact_group_members_contact ON contact_group_members (contact_id) WHERE NOT is_deleted;

COMMENT ON TABLE contact_groups IS '个人联系人组(仅组织联系人,非邮件组)';
COMMENT ON COLUMN contact_groups.user_id IS '所属用户(users.id)';
COMMENT ON COLUMN contact_groups.name IS '分组名称';
COMMENT ON TABLE contact_group_members IS '联系人组成员关联';
COMMENT ON COLUMN contact_group_members.group_id IS '分组 id(contact_groups.id)';
COMMENT ON COLUMN contact_group_members.contact_id IS '联系人 id(contacts.id)';
