-- 043: 自动回复/转发多规则引擎(对标网易邮箱大师)
-- mail_auto_rules:每用户多条 reply/forward 规则,带生效时间窗
CREATE TABLE IF NOT EXISTS mail_auto_rules (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind       TEXT        NOT NULL DEFAULT 'reply',   -- reply / forward
    enabled    BOOLEAN     NOT NULL DEFAULT TRUE,
    target     TEXT        NOT NULL DEFAULT '',        -- forward 目标地址
    subject    TEXT        NOT NULL DEFAULT '',        -- reply 主题(空=Re: 原主题)
    body       TEXT        NOT NULL DEFAULT '',        -- reply 正文
    start_at   TIMESTAMPTZ NULL,                       -- 生效开始(NULL=不限)
    end_at     TIMESTAMPTZ NULL,                       -- 生效结束(NULL=不限)
    created_by BIGINT      NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by BIGINT      NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by BIGINT      NOT NULL DEFAULT 0,
    deleted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_mail_auto_rules_user
    ON mail_auto_rules(user_id) WHERE NOT is_deleted;

COMMENT ON TABLE  mail_auto_rules IS '自动回复/转发多规则(时间窗+启用开关,收信入库挂钩)';
COMMENT ON COLUMN mail_auto_rules.kind IS '规则类型:reply=自动回复,forward=自动转发';
COMMENT ON COLUMN mail_auto_rules.target IS 'forward 目标地址';
COMMENT ON COLUMN mail_auto_rules.start_at IS '生效开始时间(NULL=不限)';
COMMENT ON COLUMN mail_auto_rules.end_at IS '生效结束时间(NULL=不限)';

-- mail_auto_rule_log:去重日志(每规则每发件人每日一次);纯追加型日志表,
-- 按 §3.1 例外豁免软删除八字段(仅保留 created_at),唯一索引实现去重。
CREATE TABLE IF NOT EXISTS mail_auto_rule_log (
    id         BIGSERIAL PRIMARY KEY,
    rule_id    BIGINT      NOT NULL REFERENCES mail_auto_rules(id) ON DELETE CASCADE,
    sender     TEXT        NOT NULL,
    day        DATE        NOT NULL DEFAULT CURRENT_DATE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_auto_rule_log_dedup
    ON mail_auto_rule_log(rule_id, lower(sender), day);

COMMENT ON TABLE mail_auto_rule_log IS '自动规则去重日志(每规则每发件人每日仅触发一次)';
