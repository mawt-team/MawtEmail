-- 014_dmarc_reports.sql:接收的 DMARC 聚合报告(rua 邮件解析后入库)。

CREATE TABLE IF NOT EXISTS dmarc_reports (
    id           BIGSERIAL PRIMARY KEY,
    from_domain  TEXT NOT NULL,               -- 报告组织域(发件域)
    subject      TEXT NOT NULL DEFAULT '',
    report_xml   BYTEA NOT NULL,              -- 原始 XML(gzip 解压后)
    org_name     TEXT NOT NULL DEFAULT '',
    report_id    TEXT NOT NULL DEFAULT '',
    records      INTEGER NOT NULL DEFAULT 0,  -- 记录数
    pass_count   INTEGER NOT NULL DEFAULT 0,  -- DMARC 通过记录数
    received_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_dmarc_reports_time ON dmarc_reports(received_at DESC);
