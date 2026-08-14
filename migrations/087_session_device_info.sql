-- 087_session_device_info.sql:登录设备增强(设备指纹 + 客户端解析 + 地理位置)。(历史编号 067,重命名以消除重复编号)

-- 1) 新增列:设备指纹、自动设备名、客户端解析、地理位置
ALTER TABLE user_sessions
    ADD COLUMN IF NOT EXISTS device_id   TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS device_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS client_type TEXT NOT NULL DEFAULT 'web',
    ADD COLUMN IF NOT EXISTS client_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS os_name     TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS location    TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN user_sessions.device_id   IS '前端生成的设备 UUID(Web 端);非 Web 端为空';
COMMENT ON COLUMN user_sessions.device_name IS '自动生成的设备名,如 Chrome on Windows';
COMMENT ON COLUMN user_sessions.client_type IS '客户端类型: web / desktop / mobile / tablet';
COMMENT ON COLUMN user_sessions.client_name IS '浏览器或客户端名称,如 Chrome 131';
COMMENT ON COLUMN user_sessions.os_name     IS '操作系统,如 Windows 11';
COMMENT ON COLUMN user_sessions.location    IS 'IP 地理位置,如 中国, 江苏, 无锡';

-- 2) 删除旧的 IP+UA 唯一索引(已被 device_id 取代)
DROP INDEX IF EXISTS uq_sessions_user_device_active;

-- 3) 新的 device_id 唯一索引:同一用户 + 同一 device_id 最多一条活跃会话
--    仅约束 device_id != '' 的行(非 Web 端 device_id 为空,不受此约束)
CREATE UNIQUE INDEX IF NOT EXISTS uq_sessions_device_id_active
    ON user_sessions (user_id, device_id)
    WHERE device_id != '' AND revoked_at IS NULL AND NOT is_deleted;

COMMENT ON INDEX uq_sessions_device_id_active IS '同一用户同一设备(Web端)最多一条活跃会话';
