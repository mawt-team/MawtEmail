-- 048_tasks_contacts_ext.sql:待办与通讯录字段补全(对标网易「待办」提醒/优先级与通讯录常用联系人)。

-- 1) tasks:提醒时间、优先级、备注描述
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS remind_at   TIMESTAMPTZ;
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS remind_sent BOOLEAN  NOT NULL DEFAULT FALSE;
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS priority    SMALLINT NOT NULL DEFAULT 0;
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS description TEXT     NOT NULL DEFAULT '';

COMMENT ON COLUMN tasks.remind_at IS '提醒时间(NULL=不提醒;到点经事件总线推送前端)';
COMMENT ON COLUMN tasks.remind_sent IS '提醒是否已推送(防重复推送)';
COMMENT ON COLUMN tasks.priority IS '优先级:0=普通,1=重要,2=紧急';
COMMENT ON COLUMN tasks.description IS '任务备注描述';

-- 提醒扫描索引:仅未完成、未推送、有提醒时间的任务
CREATE INDEX IF NOT EXISTS idx_tasks_remind ON tasks (remind_at)
    WHERE NOT is_deleted AND NOT done AND NOT remind_sent AND remind_at IS NOT NULL;

-- 2) contacts:星标(常用联系人)
ALTER TABLE contacts ADD COLUMN IF NOT EXISTS starred BOOLEAN NOT NULL DEFAULT FALSE;
COMMENT ON COLUMN contacts.starred IS '星标联系人(常用联系人置顶展示)';

CREATE INDEX IF NOT EXISTS idx_contacts_starred ON contacts (user_id) WHERE NOT is_deleted AND starred;
