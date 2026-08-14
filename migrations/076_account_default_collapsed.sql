-- 侧栏：邮箱账户默认折叠(本地账号 + 外部账号节点进入时默认折叠)
ALTER TABLE user_prefs
    ADD COLUMN IF NOT EXISTS account_default_collapsed BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN user_prefs.account_default_collapsed IS '侧栏：邮箱账户默认折叠(FALSE=默认展开)';
