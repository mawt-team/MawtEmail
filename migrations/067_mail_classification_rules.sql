-- 067_mail_classification_rules.sql
-- 邮件分类规则:订阅/广告/垃圾邮件匹配关键词(管理员可配置,替代硬编码)

CREATE TABLE IF NOT EXISTS mail_classification_rules (
    id           BIGSERIAL PRIMARY KEY,
    category     TEXT NOT NULL,
    match_field  TEXT NOT NULL,
    keyword      TEXT NOT NULL,
    is_enabled   BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order   INTEGER NOT NULL DEFAULT 0,
    created_by   BIGINT NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by   BIGINT NOT NULL DEFAULT 0,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted   BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by   BIGINT NOT NULL DEFAULT 0,
    deleted_at   TIMESTAMPTZ
);

-- 部分唯一索引:同分类+同匹配字段+同关键词在未删除时唯一
CREATE UNIQUE INDEX IF NOT EXISTS uq_classification_rule_active
    ON mail_classification_rules (category, match_field, keyword)
    WHERE NOT is_deleted;

-- 查询索引:按分类加载规则时使用
CREATE INDEX IF NOT EXISTS idx_classification_rules_category
    ON mail_classification_rules (category)
    WHERE NOT is_deleted;

-- 表注释
COMMENT ON TABLE mail_classification_rules IS '邮件分类规则:管理员配置订阅/广告/垃圾邮件的匹配关键词';
COMMENT ON COLUMN mail_classification_rules.id IS '自增主键';
COMMENT ON COLUMN mail_classification_rules.category IS '分类:subscription(订阅)/ads(广告)/spam(垃圾)';
COMMENT ON COLUMN mail_classification_rules.match_field IS '匹配字段:from_address/subject/body/header';
COMMENT ON COLUMN mail_classification_rules.keyword IS 'LIKE 匹配关键词(不含 %%)';
COMMENT ON COLUMN mail_classification_rules.is_enabled IS '是否启用';
COMMENT ON COLUMN mail_classification_rules.sort_order IS '排序权重,数字越小越靠前';
COMMENT ON COLUMN mail_classification_rules.created_by IS '创建人(users.id,0=系统)';
COMMENT ON COLUMN mail_classification_rules.created_at IS '创建时间';
COMMENT ON COLUMN mail_classification_rules.updated_by IS '修改人(users.id,0=系统)';
COMMENT ON COLUMN mail_classification_rules.updated_at IS '修改时间';
COMMENT ON COLUMN mail_classification_rules.is_deleted IS '是否删除';
COMMENT ON COLUMN mail_classification_rules.deleted_by IS '删除人(users.id,0=系统)';
COMMENT ON COLUMN mail_classification_rules.deleted_at IS '删除时间';

-- 播种默认数据:订阅邮件(发件人关键词 9 个 + 主题关键词 7 个)
INSERT INTO mail_classification_rules (category, match_field, keyword, sort_order) VALUES
('subscription', 'from_address', 'noreply', 1),
('subscription', 'from_address', 'no-reply', 2),
('subscription', 'from_address', 'newsletter', 3),
('subscription', 'from_address', 'digest', 4),
('subscription', 'from_address', 'notification', 5),
('subscription', 'from_address', 'update', 6),
('subscription', 'from_address', 'info', 7),
('subscription', 'from_address', 'support', 8),
('subscription', 'from_address', 'mailing', 9),
('subscription', 'subject', '订阅', 10),
('subscription', 'subject', 'newsletter', 11),
('subscription', 'subject', 'digest', 12),
('subscription', 'subject', 'weekly', 13),
('subscription', 'subject', 'monthly', 14),
('subscription', 'subject', 'update', 15),
('subscription', 'subject', '更新', 16)
ON CONFLICT DO NOTHING;

-- 播种默认数据:广告邮件(主题关键词 20 个)
INSERT INTO mail_classification_rules (category, match_field, keyword, sort_order) VALUES
('ads', 'subject', '优惠', 1),
('ads', 'subject', '促销', 2),
('ads', 'subject', '打折', 3),
('ads', 'subject', '折扣', 4),
('ads', 'subject', '限时', 5),
('ads', 'subject', '秒杀', 6),
('ads', 'subject', '优惠券', 7),
('ads', 'subject', '代金券', 8),
('ads', 'subject', '满减', 9),
('ads', 'subject', '特价', 10),
('ads', 'subject', '立减', 11),
('ads', 'subject', '免费', 12),
('ads', 'subject', '抽奖', 13),
('ads', 'subject', '红包', 14),
('ads', 'subject', 'coupon', 15),
('ads', 'subject', 'sale', 16),
('ads', 'subject', 'promo', 17),
('ads', 'subject', 'discount', 18),
('ads', 'subject', 'offer', 19),
('ads', 'subject', 'deal', 20)
ON CONFLICT DO NOTHING;
