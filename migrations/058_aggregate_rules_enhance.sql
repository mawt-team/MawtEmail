-- 聚合规则增强：支持排序、系统生成标识、按账号归属。
-- 规则由系统根据历史邮件发件人地址自动汇总生成，用户只能排序和删除。

ALTER TABLE mail_aggregate_rules
    ADD COLUMN IF NOT EXISTS sort_order INT     NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS is_system  BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS account_id BIGINT  NOT NULL DEFAULT 0;

COMMENT ON COLUMN mail_aggregate_rules.sort_order IS '同账号内规则执行顺序(小在前)';
COMMENT ON COLUMN mail_aggregate_rules.is_system  IS '是否系统根据历史邮件自动生成(用户不可新增)';
COMMENT ON COLUMN mail_aggregate_rules.account_id IS '规则归属账号:0=本地账号,>0=外部代收账号(external_accounts.id)';
