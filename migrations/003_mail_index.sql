-- 邮件元数据索引:Maildir 存原始文件,PG 存元数据用于列表/搜索/未读数。

CREATE TABLE IF NOT EXISTS mail_messages (
    id            BIGSERIAL PRIMARY KEY,
    user_id       BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    folder        TEXT   NOT NULL DEFAULT 'inbox',   -- inbox/sent/trash/草稿等
    maildir_rel   TEXT   NOT NULL,                   -- 如 new/<name> 或 Sent/<name>
    message_id    TEXT   NOT NULL DEFAULT '',
    subject       TEXT   NOT NULL DEFAULT '',
    from_address  TEXT   NOT NULL DEFAULT '',
    from_name     TEXT   NOT NULL DEFAULT '',
    to_addresses  TEXT   NOT NULL DEFAULT '',        -- 逗号分隔
    date          TIMESTAMPTZ,
    size_bytes    BIGINT NOT NULL DEFAULT 0,
    is_read       BOOLEAN NOT NULL DEFAULT FALSE,
    body_text     TEXT   NOT NULL DEFAULT '',        -- 纯文本正文(搜索/摘要)
    html_body     TEXT   NOT NULL DEFAULT '',        -- HTML 正文(详情展示)
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, maildir_rel)
);

-- 列表查询
CREATE INDEX IF NOT EXISTS idx_mail_user_folder ON mail_messages (user_id, folder, created_at DESC);
-- 收件箱未读数
CREATE INDEX IF NOT EXISTS idx_mail_user_read ON mail_messages (user_id, is_read) WHERE folder = 'inbox';

-- 全文搜索:subject/发件人/收件人/正文
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS search_tsv tsvector;

CREATE OR REPLACE FUNCTION mail_search_update() RETURNS trigger AS $$
BEGIN
    NEW.search_tsv := to_tsvector('simple',
        coalesce(NEW.subject, '') || ' ' ||
        coalesce(NEW.from_address, '') || ' ' ||
        coalesce(NEW.to_addresses, '') || ' ' ||
        coalesce(NEW.body_text, ''));
    RETURN NEW;
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_mail_search ON mail_messages;
CREATE TRIGGER trg_mail_search
    BEFORE INSERT OR UPDATE OF subject, from_address, to_addresses, body_text
    ON mail_messages
    FOR EACH ROW EXECUTE FUNCTION mail_search_update();

CREATE INDEX IF NOT EXISTS idx_mail_search ON mail_messages USING GIN (search_tsv);
