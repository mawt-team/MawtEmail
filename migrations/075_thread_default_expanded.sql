-- 邮件列表：会话聚合默认展开/折叠(进入主页/刷新后保持)
ALTER TABLE user_prefs
    ADD COLUMN IF NOT EXISTS thread_default_expanded BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN user_prefs.thread_default_expanded IS '邮件列表：会话默认展开(FALSE=默认折叠)';
