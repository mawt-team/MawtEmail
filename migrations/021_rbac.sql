-- 021_rbac.sql:RBAC 权限基座(角色 / 角色权限点 / 用户-角色绑定)。
-- 完全动态角色模型:角色与绑定全部可配;权限点清单为代码注册表(internal/auth/rbac.go),
-- 新增功能只加代码常量无需迁移。内置角色权限由代码在启动时同步(幂等,见 store.SyncBuiltinRoles)。

CREATE TABLE IF NOT EXISTS roles (
    id          BIGSERIAL PRIMARY KEY,
    code        TEXT        NOT NULL,
    name        TEXT        NOT NULL,
    description TEXT        NOT NULL DEFAULT '',
    is_builtin  BOOLEAN     NOT NULL DEFAULT FALSE,
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT      NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_roles_code ON roles(code) WHERE NOT is_deleted;

CREATE TABLE IF NOT EXISTS role_permissions (
    id          BIGSERIAL PRIMARY KEY,
    role_id     BIGINT      NOT NULL REFERENCES roles(id),
    permission  TEXT        NOT NULL,
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT      NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_role_permissions_role_perm
    ON role_permissions(role_id, permission) WHERE NOT is_deleted;

CREATE TABLE IF NOT EXISTS user_roles (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT      NOT NULL REFERENCES users(id),
    role_id     BIGINT      NOT NULL REFERENCES roles(id),
    domain_id   BIGINT      NOT NULL DEFAULT 0, -- 0=全局生效;非 0=仅对该域生效
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT      NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_user_roles_user_role_domain
    ON user_roles(user_id, role_id, domain_id) WHERE NOT is_deleted;

-- 内置角色播种(幂等;名称/描述与 auth.BuiltinRoles 模板保持一致)
INSERT INTO roles (code, name, description, is_builtin, created_by, updated_by) VALUES
    ('super_admin',  '超级管理员', '全局全部权限,由旧 is_admin 管理员自动迁移', TRUE, 0, 0),
    ('domain_admin', '域管理员',   '仅管理绑定域的用户/别名/邮件组',           TRUE, 0, 0),
    ('auditor',      '审计员',     '全局只读与审计权限',                       TRUE, 0, 0)
ON CONFLICT (code) WHERE NOT is_deleted DO NOTHING;

-- 兼容迁移:现有 is_admin 用户自动获得 super_admin 全局绑定,旧语义等价保留
INSERT INTO user_roles (user_id, role_id, domain_id, created_by, updated_by)
SELECT u.id, r.id, 0, 0, 0
FROM users u
JOIN roles r ON r.code = 'super_admin' AND NOT r.is_deleted
WHERE u.is_admin AND NOT u.is_deleted
ON CONFLICT (user_id, role_id, domain_id) WHERE NOT is_deleted DO NOTHING;

COMMENT ON TABLE roles IS 'RBAC 角色定义(内置角色禁删)';
COMMENT ON COLUMN roles.code IS '角色编码,全局唯一(部分索引,软删后可重建)';
COMMENT ON COLUMN roles.name IS '角色显示名称';
COMMENT ON COLUMN roles.description IS '角色用途说明';
COMMENT ON COLUMN roles.is_builtin IS '是否内置角色:TRUE=仅可改权限不可删除';
COMMENT ON COLUMN roles.created_by IS '创建人(users.id;0=系统自动)';
COMMENT ON COLUMN roles.created_at IS '创建时间';
COMMENT ON COLUMN roles.updated_by IS '修改人(users.id;0=系统自动)';
COMMENT ON COLUMN roles.updated_at IS '修改时间';
COMMENT ON COLUMN roles.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除';
COMMENT ON COLUMN roles.deleted_by IS '删除人(users.id;0=系统自动/未删除)';
COMMENT ON COLUMN roles.deleted_at IS '删除时间(未删除为 NULL)';

COMMENT ON TABLE role_permissions IS '角色与权限点的授予关系(权限码注册表在代码内)';
COMMENT ON COLUMN role_permissions.role_id IS '角色 ID(roles.id)';
COMMENT ON COLUMN role_permissions.permission IS '权限码,如 users.write(见 internal/auth/rbac.go)';
COMMENT ON COLUMN role_permissions.created_by IS '创建人(users.id;0=系统自动)';
COMMENT ON COLUMN role_permissions.created_at IS '创建时间';
COMMENT ON COLUMN role_permissions.updated_by IS '修改人(users.id;0=系统自动)';
COMMENT ON COLUMN role_permissions.updated_at IS '修改时间';
COMMENT ON COLUMN role_permissions.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除';
COMMENT ON COLUMN role_permissions.deleted_by IS '删除人(users.id;0=系统自动/未删除)';
COMMENT ON COLUMN role_permissions.deleted_at IS '删除时间(未删除为 NULL)';

COMMENT ON TABLE user_roles IS '用户与角色的绑定关系(域级绑定实现数据范围隔离)';
COMMENT ON COLUMN user_roles.user_id IS '用户 ID(users.id)';
COMMENT ON COLUMN user_roles.role_id IS '角色 ID(roles.id)';
COMMENT ON COLUMN user_roles.domain_id IS '作用域:0=全局生效,非 0=仅对该域生效';
COMMENT ON COLUMN user_roles.created_by IS '创建人(users.id;0=系统自动)';
COMMENT ON COLUMN user_roles.created_at IS '创建时间';
COMMENT ON COLUMN user_roles.updated_by IS '修改人(users.id;0=系统自动)';
COMMENT ON COLUMN user_roles.updated_at IS '修改时间';
COMMENT ON COLUMN user_roles.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除';
COMMENT ON COLUMN user_roles.deleted_by IS '删除人(users.id;0=系统自动/未删除)';
COMMENT ON COLUMN user_roles.deleted_at IS '删除时间(未删除为 NULL)';

