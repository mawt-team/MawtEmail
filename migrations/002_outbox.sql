-- 002_outbox.sql:外发邮件队列

CREATE TABLE outbox (
    id              BIGSERIAL PRIMARY KEY,
    from_address    TEXT NOT NULL,
    rcpt_address    TEXT NOT NULL,
    data            BYTEA NOT NULL,
    attempts        INT NOT NULL DEFAULT 0,
    max_attempts    INT NOT NULL DEFAULT 6,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_error      TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    delivered_at    TIMESTAMPTZ
);

CREATE INDEX idx_outbox_next ON outbox(next_attempt_at)
    WHERE delivered_at IS NULL AND attempts < max_attempts;
