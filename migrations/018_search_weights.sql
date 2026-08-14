-- 018_search_weights.sql:全文检索升级——加权 tsvector(主题 A / 发件人+收件人 B / 正文 C),
-- 搜索结果按 ts_rank_cd 相关度加权排序(V4 路线图:全文检索升级)。

CREATE OR REPLACE FUNCTION mail_search_update() RETURNS trigger AS $$
BEGIN
    NEW.search_tsv :=
        setweight(to_tsvector('simple', coalesce(NEW.subject, '')), 'A') ||
        setweight(to_tsvector('simple', coalesce(NEW.from_address, '') || ' ' || coalesce(NEW.to_addresses, '')), 'B') ||
        setweight(to_tsvector('simple', coalesce(NEW.body_text, '')), 'C');
    RETURN NEW;
END $$ LANGUAGE plpgsql;

-- 存量回填:触发器为 BEFORE UPDATE OF subject,重写 subject 即触发 search_tsv 重建
UPDATE mail_messages SET subject = subject;
