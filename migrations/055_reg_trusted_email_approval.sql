-- 055_reg_trusted_email_approval.sql:注册信任邮箱与注册审核
-- 修复注册时验证码发到尚未创建的本域邮箱的死循环缺陷:
--   1. 新增 trusted_email 列,注册时填写的可达外部邮箱,用于接收注册验证码;
--   2. 新增 status 列,区分待审核(pending_review)与正常(active)账号。

ALTER TABLE users ADD COLUMN IF NOT EXISTS trusted_email TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS status      TEXT NOT NULL DEFAULT 'active';

COMMENT ON COLUMN users.trusted_email IS '注册时填写的信任邮箱(用于接收注册验证码,验证邮箱可达性)';
COMMENT ON COLUMN users.status IS '账号状态:active(正常,含管理员禁用的)/pending_review(待审核)';

-- 待审核用户索引(管理端审核列表查询)
CREATE INDEX IF NOT EXISTS idx_users_status_pending
    ON users(status, created_at)
    WHERE status = 'pending_review' AND NOT is_deleted;
