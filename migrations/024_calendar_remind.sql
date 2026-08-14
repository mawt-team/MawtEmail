-- 024_calendar_remind.sql:日历事件提醒(V5 路线图)。
-- remind_minutes:提前提醒分钟数(0=不提醒);reminded_at:最近一次提醒时间(防重复推送)。

ALTER TABLE calendar_events ADD COLUMN IF NOT EXISTS remind_minutes INTEGER NOT NULL DEFAULT 0;
ALTER TABLE calendar_events ADD COLUMN IF NOT EXISTS reminded_at TIMESTAMPTZ;

COMMENT ON COLUMN calendar_events.remind_minutes IS '提前提醒分钟数(0=不提醒)';
COMMENT ON COLUMN calendar_events.reminded_at IS '最近一次提醒推送时间(防重复提醒;事件变更后重置为 NULL)';

CREATE INDEX IF NOT EXISTS idx_calendar_remind_due ON calendar_events (start_at) WHERE remind_minutes > 0 AND reminded_at IS NULL AND NOT is_deleted;
