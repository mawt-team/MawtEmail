-- 046_label_groups.sql:标签分组实体化(对标网易邮箱大师「标签管理」三栏弹窗)。
-- 原 mail_labels.label_group 为自由文本,无法排序/隐藏/重命名;此处升级为独立实体表,
-- 并给标签本身补排序与可见性,支持拖拽排序与「眼睛」显隐。

-- 1) 标签组表
CREATE TABLE IF NOT EXISTS label_groups (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT      NOT NULL,
    name        TEXT        NOT NULL,
    sort_order  INT         NOT NULL DEFAULT 0,
    is_visible  BOOLEAN     NOT NULL DEFAULT TRUE,
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT      NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

-- 同用户同名分组唯一(软删后可重建同名)
CREATE UNIQUE INDEX IF NOT EXISTS uq_label_groups_user_name
    ON label_groups (user_id, lower(name)) WHERE NOT is_deleted;
CREATE INDEX IF NOT EXISTS idx_label_groups_user_order
    ON label_groups (user_id, sort_order) WHERE NOT is_deleted;

COMMENT ON TABLE label_groups IS '邮件标签分组(标签管理中栏「标签组」,如 类型/项目/进度/优先级)';
COMMENT ON COLUMN label_groups.id IS '自增主键';
COMMENT ON COLUMN label_groups.user_id IS '所属用户(users.id)';
COMMENT ON COLUMN label_groups.name IS '分组名';
COMMENT ON COLUMN label_groups.sort_order IS '展示顺序(拖拽排序,越小越前)';
COMMENT ON COLUMN label_groups.is_visible IS '是否在侧栏展示:TRUE=展示,FALSE=隐藏';
COMMENT ON COLUMN label_groups.created_by IS '创建人(users.id;0 表示系统自动)';
COMMENT ON COLUMN label_groups.created_at IS '创建时间';
COMMENT ON COLUMN label_groups.updated_by IS '修改人(users.id;0 表示系统自动)';
COMMENT ON COLUMN label_groups.updated_at IS '修改时间';
COMMENT ON COLUMN label_groups.is_deleted IS '是否删除:TRUE=已删除,FALSE=未删除';
COMMENT ON COLUMN label_groups.deleted_by IS '删除人(users.id;0 表示系统自动/未删除)';
COMMENT ON COLUMN label_groups.deleted_at IS '删除时间(未删除为 NULL)';

-- 2) mail_labels:分组外键 + 排序 + 可见性
ALTER TABLE mail_labels ADD COLUMN IF NOT EXISTS group_id   BIGINT  NOT NULL DEFAULT 0;
ALTER TABLE mail_labels ADD COLUMN IF NOT EXISTS sort_order INT     NOT NULL DEFAULT 0;
ALTER TABLE mail_labels ADD COLUMN IF NOT EXISTS is_visible BOOLEAN NOT NULL DEFAULT TRUE;

COMMENT ON COLUMN mail_labels.group_id IS '所属标签组(label_groups.id;0=未分组)';
COMMENT ON COLUMN mail_labels.sort_order IS '组内展示顺序(拖拽排序,越小越前)';
COMMENT ON COLUMN mail_labels.is_visible IS '是否在侧栏展示:TRUE=展示,FALSE=隐藏';

CREATE INDEX IF NOT EXISTS idx_mail_labels_group
    ON mail_labels (user_id, group_id, sort_order) WHERE NOT is_deleted;

-- 3) 存量数据迁移:把旧的自由文本分组名转成 label_groups 记录并回填 group_id
INSERT INTO label_groups (user_id, name, sort_order, created_by, updated_by)
SELECT DISTINCT l.user_id, l.label_group, 0, 0, 0
FROM mail_labels l
WHERE NOT l.is_deleted AND l.label_group <> ''
ON CONFLICT DO NOTHING;

UPDATE mail_labels l
SET group_id = g.id
FROM label_groups g
WHERE g.user_id = l.user_id AND lower(g.name) = lower(l.label_group)
  AND NOT l.is_deleted AND NOT g.is_deleted AND l.label_group <> '' AND l.group_id = 0;

