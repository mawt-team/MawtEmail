-- 012_outbox_ext.sql:外发队列扩展(定时发送与状态机)。
-- status: pending / delivered / failed / cancelled;send_at 为空表示立即发送。

ALTER TABLE outbox ADD COLUMN IF NOT EXISTS send_at TIMESTAMPTZ;
ALTER TABLE outbox ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'pending';

CREATE INDEX IF NOT EXISTS idx_outbox_status ON outbox(status, next_attempt_at);
