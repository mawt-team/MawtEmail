-- 038_delegation.sql:委托访问(被授权人以只读视角访问授权人的邮箱)。

CREATE TABLE IF NOT EXISTS delegations (
    id          BIGSERIAL PRIMARY KEY,
    grantor_id  BIGINT  NOT NULL REFERENCES users(id) ON DELETE CASCADE, -- 授权人(邮箱属主)
    grantee_id  BIGINT  NOT NULL REFERENCES users(id) ON DELETE CASCADE, -- 被授权人
    perm        TEXT    NOT NULL DEFAULT 'read',   -- read(当前仅只读)
    expires_at  TIMESTAMPTZ,
    created_by  BIGINT  NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT  NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT  NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_delegations_pair
    ON delegations(grantor_id, grantee_id) WHERE NOT is_deleted;

COMMENT ON TABLE delegations IS '委托访问关系(被授权人可只读查看授权人的邮件)';
COMMENT ON COLUMN delegations.grantor_id IS '授权人(邮箱属主)';
COMMENT ON COLUMN delegations.grantee_id IS '被授权人';
COMMENT ON COLUMN delegations.perm IS '权限:read=只读查看邮件';
COMMENT ON COLUMN delegations.expires_at IS '过期时间(NULL=长期有效)';
