-- 033_cloud_files.sql:云附件(V7 路线图)。
-- 突破 SMTP 25MB 附件限制:大文件存独立目录,邮件正文插入带令牌的过期下载链接。

CREATE TABLE IF NOT EXISTS cloud_files (
    id             BIGSERIAL PRIMARY KEY,
    user_id        BIGINT      NOT NULL,
    filename       TEXT        NOT NULL,
    content_type   TEXT        NOT NULL DEFAULT 'application/octet-stream',
    size_bytes     BIGINT      NOT NULL DEFAULT 0,
    storage_rel    TEXT        NOT NULL, -- cloud/<name>,相对存储根
    token_hash     TEXT        NOT NULL, -- 下载令牌 sha256(十六进制)
    expires_at     TIMESTAMPTZ NOT NULL, -- 过期时间(默认 30 天)
    download_count BIGINT      NOT NULL DEFAULT 0,
    created_by     BIGINT      NOT NULL DEFAULT 0,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by     BIGINT      NOT NULL DEFAULT 0,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted     BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by     BIGINT      NOT NULL DEFAULT 0,
    deleted_at     TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_cloud_files_token ON cloud_files (token_hash);
CREATE INDEX IF NOT EXISTS idx_cloud_files_expire ON cloud_files (expires_at) WHERE NOT is_deleted;

COMMENT ON TABLE cloud_files IS '云附件(大文件独立存储,过期链接下载)';
COMMENT ON COLUMN cloud_files.user_id IS '上传者(users.id)';
COMMENT ON COLUMN cloud_files.filename IS '原始文件名';
COMMENT ON COLUMN cloud_files.content_type IS 'MIME 类型';
COMMENT ON COLUMN cloud_files.size_bytes IS '文件大小(字节)';
COMMENT ON COLUMN cloud_files.storage_rel IS '存储相对路径(cloud/<name>)';
COMMENT ON COLUMN cloud_files.token_hash IS '下载令牌 sha256(十六进制),链接含明文令牌';
COMMENT ON COLUMN cloud_files.expires_at IS '过期时间(过期后链接失效并由定时任务清理)';
COMMENT ON COLUMN cloud_files.download_count IS '下载次数统计';
