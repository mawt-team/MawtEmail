-- 001_init.sql:初始表结构(域、用户、别名)

CREATE TABLE domains (
    id               BIGSERIAL PRIMARY KEY,
    name             TEXT NOT NULL UNIQUE,
    is_primary       BOOLEAN NOT NULL DEFAULT FALSE,
    dkim_private_key TEXT NOT NULL DEFAULT '',
    dkim_public_key  TEXT NOT NULL DEFAULT '',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE users (
    id            BIGSERIAL PRIMARY KEY,
    domain_id     BIGINT NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    local_part    TEXT NOT NULL,
    password_hash BYTEA NOT NULL,
    display_name  TEXT NOT NULL DEFAULT '',
    quota_bytes   BIGINT NOT NULL DEFAULT 1073741824,
    used_bytes    BIGINT NOT NULL DEFAULT 0,
    is_admin      BOOLEAN NOT NULL DEFAULT FALSE,
    is_active     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (domain_id, local_part)
);

CREATE TABLE aliases (
    id             BIGSERIAL PRIMARY KEY,
    domain_id      BIGINT NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    local_part     TEXT NOT NULL,
    target_address TEXT NOT NULL,
    is_active      BOOLEAN NOT NULL DEFAULT TRUE,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (domain_id, local_part)
);

CREATE INDEX idx_users_domain_id ON users(domain_id);
CREATE INDEX idx_aliases_domain_id ON aliases(domain_id);
