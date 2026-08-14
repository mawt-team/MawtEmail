-- 006_auto.sql:用户自动化偏好(自动回复/自动转发)与邮件过滤规则。
CREATE TABLE IF NOT EXISTS user_prefs (
    user_id            BIGINT  PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    auto_reply_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    auto_reply_subject TEXT    NOT NULL DEFAULT '',
    auto_reply_body    TEXT    NOT NULL DEFAULT '',
    forward_enabled    BOOLEAN NOT NULL DEFAULT FALSE,
    forward_address    TEXT    NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS mail_filters (
    id      BIGSERIAL PRIMARY KEY,
    user_id BIGINT  NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    field   TEXT    NOT NULL,               -- from / subject / to
    pattern TEXT    NOT NULL,               -- 匹配子串(大小写不敏感)
    action  TEXT    NOT NULL,               -- read / star / trash
    active  BOOLEAN NOT NULL DEFAULT TRUE
);
CREATE INDEX IF NOT EXISTS idx_mail_filters_user ON mail_filters(user_id);
