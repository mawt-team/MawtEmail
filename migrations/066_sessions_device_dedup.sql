-- 066_sessions_device_dedup.sql:登录设备去重(同一 IP+UA 只保留一条活跃会话)。

-- 1) 撤销重复的活跃会话:同 user_id + ip + user_agent 只保留 last_seen_at 最新的一条,
--    其余标记为已撤销(保留记录但不再计为活跃设备)。
UPDATE user_sessions SET revoked_at = now(), updated_at = now()
WHERE id IN (
    SELECT s.id
    FROM user_sessions s
    JOIN (
        SELECT user_id, ip, user_agent, MAX(last_seen_at) AS keep_at
        FROM user_sessions
        WHERE revoked_at IS NULL AND NOT is_deleted
        GROUP BY user_id, ip, user_agent
        HAVING COUNT(*) > 1
    ) dup ON s.user_id = dup.user_id AND s.ip = dup.ip AND s.user_agent = dup.user_agent
    WHERE s.revoked_at IS NULL AND NOT is_deleted AND s.last_seen_at < dup.keep_at
);

-- 2) 部分唯一索引:同一用户 + 同一设备(IP+UA) 最多只有一条活跃会话。
--    防止并发登录时出现重复行。
CREATE UNIQUE INDEX IF NOT EXISTS uq_sessions_user_device_active
    ON user_sessions (user_id, ip, user_agent)
    WHERE revoked_at IS NULL AND NOT is_deleted;

COMMENT ON INDEX uq_sessions_user_device_active IS '同一用户同一设备(IP+UA)最多一条活跃会话';
