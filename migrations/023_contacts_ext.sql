-- 023_contacts_ext.sql:通讯录扩展字段(V5 路线图)。

ALTER TABLE contacts ADD COLUMN IF NOT EXISTS phone   TEXT NOT NULL DEFAULT '';
ALTER TABLE contacts ADD COLUMN IF NOT EXISTS company TEXT NOT NULL DEFAULT '';
ALTER TABLE contacts ADD COLUMN IF NOT EXISTS note    TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN contacts.phone IS '联系电话';
COMMENT ON COLUMN contacts.company IS '公司/组织';
COMMENT ON COLUMN contacts.note IS '备注';
