-- 031_contacts_birthday.sql:联系人生日(V7 路线图)。
-- 日历页叠加只读生日事件层(年度重复)。

ALTER TABLE contacts ADD COLUMN IF NOT EXISTS birthday DATE;

COMMENT ON COLUMN contacts.birthday IS '生日(日期,日历叠加年度重复事件)';
