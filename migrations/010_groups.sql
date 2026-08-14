-- 010_groups.sql:邮件组(aliases 一对多扩展)。
-- 邮件组把地址投递给多个成员,成员可以是用户/别名/其他邮件组。

CREATE TABLE IF NOT EXISTS mail_lists (
    id         BIGSERIAL PRIMARY KEY,
    domain_id  BIGINT NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    address    TEXT NOT NULL UNIQUE,      -- 完整地址,如 team@example.com
    is_active  BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS mail_list_members (
    id      BIGSERIAL PRIMARY KEY,
    list_id BIGINT NOT NULL REFERENCES mail_lists(id) ON DELETE CASCADE,
    address TEXT NOT NULL,
    UNIQUE (list_id, address)
);
