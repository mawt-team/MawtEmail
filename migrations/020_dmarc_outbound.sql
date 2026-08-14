-- 020_dmarc_outbound.sql:出站 DMARC 聚合报告(V4 路线图:rua 报告发送)。
-- 入站邮件的 DMARC 认证结果逐条记录,每日按源域聚合生成聚合报告发往其 rua 地址。

CREATE TABLE IF NOT EXISTS dmarc_auth_events (
    id            BIGSERIAL PRIMARY KEY,
    from_domain   TEXT NOT NULL,               -- RFC5322 From 域(报告目标域)
    envelope_from TEXT NOT NULL DEFAULT '',    -- 信封发件地址
    source_ip     TEXT NOT NULL DEFAULT '',    -- 来源 IP
    spf_pass      BOOLEAN NOT NULL DEFAULT FALSE,
    dkim_pass     BOOLEAN NOT NULL DEFAULT FALSE,
    disposition   TEXT NOT NULL DEFAULT 'none',-- 策略处置:none / quarantine / reject
    reported      BOOLEAN NOT NULL DEFAULT FALSE,
    created_by    BIGINT      NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by    BIGINT      NOT NULL DEFAULT 0,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted    BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by    BIGINT      NOT NULL DEFAULT 0,
    deleted_at    TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_dmarc_auth_events_pending ON dmarc_auth_events (from_domain, created_at) WHERE NOT reported;

COMMENT ON TABLE dmarc_auth_events IS '入站邮件 DMARC 认证结果记录(追加型,供出站 rua 聚合报告生成)';
COMMENT ON COLUMN dmarc_auth_events.from_domain IS 'RFC5322 From 头域名,聚合报告的目标域';
COMMENT ON COLUMN dmarc_auth_events.envelope_from IS 'SMTP 信封发件地址(MAIL FROM)';
COMMENT ON COLUMN dmarc_auth_events.source_ip IS '投递来源 IP';
COMMENT ON COLUMN dmarc_auth_events.spf_pass IS 'SPF 校验是否通过';
COMMENT ON COLUMN dmarc_auth_events.dkim_pass IS 'DKIM 校验是否通过';
COMMENT ON COLUMN dmarc_auth_events.disposition IS 'DMARC 策略处置结果:none/quarantine/reject';
COMMENT ON COLUMN dmarc_auth_events.reported IS '是否已纳入出站聚合报告';
COMMENT ON COLUMN dmarc_auth_events.created_by IS '创建人(users.id;0=系统自动)';
COMMENT ON COLUMN dmarc_auth_events.created_at IS '创建时间';
COMMENT ON COLUMN dmarc_auth_events.updated_by IS '修改人(users.id;0=系统自动)';
COMMENT ON COLUMN dmarc_auth_events.updated_at IS '修改时间';
COMMENT ON COLUMN dmarc_auth_events.is_deleted IS '是否删除(追加型表,恒为 FALSE)';
COMMENT ON COLUMN dmarc_auth_events.deleted_by IS '删除人(users.id;0=系统自动/未删除)';
COMMENT ON COLUMN dmarc_auth_events.deleted_at IS '删除时间(未删除为 NULL)';
