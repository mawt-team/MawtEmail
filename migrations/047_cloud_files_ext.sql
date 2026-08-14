-- 047_cloud_files_ext.sql:云文件增强(对标网易付费项「超大附件过期取回」「大师云空间」,本项目免费)。
-- expires_at 到期后链接失效,但文件在 retain_until 之前仍保留在服务器,可由所有者续期取回;
-- is_permanent 为长期保留标记,永不参与过期清理。

ALTER TABLE cloud_files ADD COLUMN IF NOT EXISTS retain_until  TIMESTAMPTZ;
ALTER TABLE cloud_files ADD COLUMN IF NOT EXISTS is_permanent  BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN cloud_files.retain_until IS '服务器保留截止时间(链接过期后的可取回期限;NULL 视为与 expires_at 相同)';
COMMENT ON COLUMN cloud_files.is_permanent IS '长期保留:TRUE=不参与过期清理,FALSE=按 retain_until 清理';

-- 存量数据:保留期 = 原有效期 + 30 天取回宽限
UPDATE cloud_files SET retain_until = expires_at + INTERVAL '30 days'
WHERE retain_until IS NULL;

-- 清理任务改按 retain_until 扫描
DROP INDEX IF EXISTS idx_cloud_files_expire;
CREATE INDEX IF NOT EXISTS idx_cloud_files_retain
    ON cloud_files (retain_until) WHERE NOT is_deleted AND NOT is_permanent;
CREATE INDEX IF NOT EXISTS idx_cloud_files_user
    ON cloud_files (user_id, created_at DESC) WHERE NOT is_deleted;
