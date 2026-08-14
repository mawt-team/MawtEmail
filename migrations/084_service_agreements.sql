-- 084_service_agreements.sql:服务协议(服务条款/隐私政策等)管理。(历史编号 055,重命名以消除重复编号)
-- 管理端自定义维护协议名称、内容、显示顺序、启用状态;客户端「关于我们」页按
-- 顺序展示启用中的协议,点击跳转公开 HTML 页面 /agreements/{id}。

CREATE TABLE IF NOT EXISTS service_agreements (
    id          BIGSERIAL PRIMARY KEY,
    name        TEXT NOT NULL,               -- 协议名称(如「服务条款」「隐私政策」)
    content     TEXT NOT NULL DEFAULT '',    -- 协议内容(纯文本,公开页按段落渲染)
    sort_order  INT NOT NULL DEFAULT 0,      -- 显示顺序(小在前)
    is_enabled  BOOLEAN NOT NULL DEFAULT TRUE, -- 是否启用(关闭后客户端与公开页不展示)
    created_by  BIGINT NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

-- 软删除约定:业务唯一约束改为部分索引,软删后可重建同名协议
CREATE UNIQUE INDEX IF NOT EXISTS uq_service_agreements_name
    ON service_agreements(name) WHERE NOT is_deleted;

CREATE INDEX IF NOT EXISTS idx_service_agreements_order
    ON service_agreements(is_enabled, sort_order, id) WHERE NOT is_deleted;

COMMENT ON TABLE service_agreements IS '服务协议:管理端维护的条款/政策,客户端关于页展示并跳转公开 HTML 页面';
COMMENT ON COLUMN service_agreements.id IS '主键';
COMMENT ON COLUMN service_agreements.name IS '协议名称(如「服务条款」「隐私政策」),展示与唯一约束用';
COMMENT ON COLUMN service_agreements.content IS '协议内容(纯文本多行,公开页转义后按段落渲染)';
COMMENT ON COLUMN service_agreements.sort_order IS '显示顺序(小在前)';
COMMENT ON COLUMN service_agreements.is_enabled IS '是否启用:TRUE=客户端与公开页展示,FALSE=隐藏';
COMMENT ON COLUMN service_agreements.created_by IS '创建人(users.id;0 表示系统自动)';
COMMENT ON COLUMN service_agreements.created_at IS '创建时间';
COMMENT ON COLUMN service_agreements.updated_by IS '修改人(users.id;0 表示系统自动)';
COMMENT ON COLUMN service_agreements.updated_at IS '修改时间';
COMMENT ON COLUMN service_agreements.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除';
COMMENT ON COLUMN service_agreements.deleted_by IS '删除人(users.id;0 表示系统自动/未删除)';
COMMENT ON COLUMN service_agreements.deleted_at IS '删除时间(未删除为 NULL)';

