-- 085_cloud_folders.sql:云文件文件夹架构。(历史编号 057,重命名以消除重复编号)
-- 支持用户在云空间中创建文件夹归类文件;文件夹支持嵌套(parent_id),一期前端按一级+面包屑展示。

CREATE TABLE IF NOT EXISTS cloud_folders (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT      NOT NULL,
    parent_id   BIGINT      NULL REFERENCES cloud_folders(id),
    name        TEXT        NOT NULL,
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT      NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

ALTER TABLE cloud_files ADD COLUMN IF NOT EXISTS folder_id BIGINT NULL REFERENCES cloud_folders(id);

CREATE UNIQUE INDEX IF NOT EXISTS uq_cloud_folders_name
    ON cloud_folders (user_id, COALESCE(parent_id, 0), name) WHERE NOT is_deleted;
CREATE INDEX IF NOT EXISTS idx_cloud_folders_user_parent
    ON cloud_folders (user_id, parent_id) WHERE NOT is_deleted;
CREATE INDEX IF NOT EXISTS idx_cloud_files_folder
    ON cloud_files (folder_id) WHERE NOT is_deleted;

COMMENT ON TABLE cloud_folders IS '云文件文件夹(支持一级/嵌套)';
COMMENT ON COLUMN cloud_folders.user_id IS '所有者(users.id)';
COMMENT ON COLUMN cloud_folders.parent_id IS '父文件夹(NULL=根目录)';
COMMENT ON COLUMN cloud_folders.name IS '文件夹名称';
COMMENT ON COLUMN cloud_files.folder_id IS '所属文件夹(cloud_folders.id)';
