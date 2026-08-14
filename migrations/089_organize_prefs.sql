-- 整理偏好:收到新邮件时自动筛选重要邮件 / 自动分类打标(列表顶栏「整理」菜单开关)
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS organize_auto_filter_important BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS organize_auto_classify_label BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN user_prefs.organize_auto_filter_important IS '整理:收到新邮件时自动筛选重要邮件(星标联系人或发件方高优先级自动标红旗)';
COMMENT ON COLUMN user_prefs.organize_auto_classify_label IS '整理:收到新邮件时自动分类打标(来信 label 规则总开关)';
