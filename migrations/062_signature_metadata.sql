-- 062_signature_metadata.sql: 签名预设样式与结构化信息元数据
-- 为支持网易邮箱大师式签名设置(样式选择/头像/职位公司电话等)。

ALTER TABLE signatures ADD COLUMN IF NOT EXISTS metadata TEXT NOT NULL DEFAULT '{}';

COMMENT ON COLUMN signatures.metadata IS '签名元数据 JSON:样式(style1/style2/style3/custom)、头像 data URL、结构化信息(姓名/职位/公司/电话/邮箱/地址/网站等)';
