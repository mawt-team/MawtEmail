-- 051_alias_requests.sql:靓号别名申请(对标网易付费项「VIP 尊贵邮箱」,本项目免费)。
-- 用户可在设置中心申请短地址别名(3–5 位 local part),管理端审批或直接按规则放行。
-- 审批通过后系统自动创建 aliases 记录,将别名指向用户主邮箱地址。

CREATE TABLE IF NOT EXISTS alias_requests (
    id          BIGSERIAL    PRIMARY KEY,
    user_id     BIGINT       NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    local_part  TEXT         NOT NULL,
    domain_id   BIGINT       NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    status      TEXT         NOT NULL DEFAULT 'pending', -- pending / approved / rejected
    reason      TEXT         NOT NULL DEFAULT '',  -- 申请理由(用户填写)
    review_note TEXT         NOT NULL DEFAULT '',  -- 审批备注(管理员填写)
    -- 标准软删除字段(AGENTS.md §3.1)
    created_by  BIGINT       NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_by  BIGINT       NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN      NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT       NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ  NULL
);

-- 同一用户对同一 local_part 的未处理申请唯一(软删除后可重新申请)
CREATE UNIQUE INDEX IF NOT EXISTS idx_alias_requests_user_local
    ON alias_requests (user_id, local_part, domain_id) WHERE NOT is_deleted;

-- 按状态查询(管理端审批列表)
CREATE INDEX IF NOT EXISTS idx_alias_requests_status
    ON alias_requests (status, created_at) WHERE NOT is_deleted;

COMMENT ON TABLE alias_requests IS '靓号别名申请表(对标网易 VIP 邮箱,本项目免费);用户申请短地址别名,管理端审批';
COMMENT ON COLUMN alias_requests.id IS '自增主键';
COMMENT ON COLUMN alias_requests.user_id IS '申请用户 ID(users.id)';
COMMENT ON COLUMN alias_requests.local_part IS '申请的别名 local part(3–5 位短地址)';
COMMENT ON COLUMN alias_requests.domain_id IS '申请的域 ID(domains.id)';
COMMENT ON COLUMN alias_requests.status IS '审批状态:pending(待审)/approved(通过)/rejected(驳回)';
COMMENT ON COLUMN alias_requests.reason IS '申请理由(用户填写)';
COMMENT ON COLUMN alias_requests.review_note IS '审批备注(管理员填写)';
COMMENT ON COLUMN alias_requests.created_by IS '创建人(users.id;0=系统)';
COMMENT ON COLUMN alias_requests.created_at IS '创建时间';
COMMENT ON COLUMN alias_requests.updated_by IS '修改人(users.id;0=系统)';
COMMENT ON COLUMN alias_requests.updated_at IS '修改时间';
COMMENT ON COLUMN alias_requests.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除';
COMMENT ON COLUMN alias_requests.deleted_by IS '删除人(users.id;0=系统/未删除)';
COMMENT ON COLUMN alias_requests.deleted_at IS '删除时间(未删除为 NULL)';

