-- IMAP 合规补齐:邮件 cc 列、Answered 标志、订阅持久化
-- 1) mail_messages 增加 cc_addresses(IMAP SEARCH CC 检索用)与 answered(RFC 3501 \Answered 标志)
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS cc_addresses TEXT NOT NULL DEFAULT '';
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS answered BOOLEAN NOT NULL DEFAULT FALSE;

-- 全文搜索向量补充 cc(与既有 to_tsvector 索引保持一致)
CREATE OR REPLACE FUNCTION mail_search_update() RETURNS trigger AS $$
BEGIN
    NEW.search_tsv := to_tsvector('simple',
        coalesce(NEW.subject, '') || ' ' ||
        coalesce(NEW.from_address, '') || ' ' ||
        coalesce(NEW.to_addresses, '') || ' ' ||
        coalesce(NEW.cc_addresses, '') || ' ' ||
        coalesce(NEW.body_text, ''));
    RETURN NEW;
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_mail_search ON mail_messages;
CREATE TRIGGER trg_mail_search
    BEFORE INSERT OR UPDATE OF subject, from_address, to_addresses, cc_addresses, body_text
    ON mail_messages
    FOR EACH ROW EXECUTE FUNCTION mail_search_update();

-- 2) IMAP 订阅持久化:每用户每文件夹一行(标准字段齐备,查询过滤 NOT is_deleted)
CREATE TABLE IF NOT EXISTS imap_subscriptions (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    folder     TEXT   NOT NULL DEFAULT '',           -- 小写数据库文件夹名
    created_by BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by BIGINT NOT NULL DEFAULT 0,
    deleted_at TIMESTAMPTZ NULL,
    UNIQUE (user_id, folder)
);

COMMENT ON TABLE imap_subscriptions IS 'IMAP 客户端订阅的文件夹列表(RFC 3501 SUBSCRIBE/LSUB 持久化)';
COMMENT ON COLUMN imap_subscriptions.folder IS '订阅的文件夹名(小写,如 inbox)';
COMMENT ON COLUMN mail_messages.cc_addresses IS '抄送地址列表(逗号分隔,IMAP SEARCH CC 检索用)';
COMMENT ON COLUMN mail_messages.answered IS '是否已回复(RFC 3501 \Answered 标志)';
