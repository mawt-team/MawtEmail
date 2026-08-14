ALTER TABLE users
    ADD COLUMN IF NOT EXISTS backup_trusted_email TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN users.backup_trusted_email IS '备用信任邮箱，用于验证码登录与密码找回';
COMMENT ON COLUMN email_verify_codes.purpose IS '验证码用途：register、login 或按用户与槽位隔离的 trusted_email';
