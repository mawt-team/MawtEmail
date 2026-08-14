-- 041: V8 一期/二期偏好扩展 + 签名转发默认 + 模板场景默认
-- user_prefs 新增列(强类型偏好,前端经 /prefs 合并保存)
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS hide_sender_detail   BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS read_show_forward_detail BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS no_auto_load_attach  BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS quick_views_hidden   BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS quick_views          TEXT    NOT NULL DEFAULT '';
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS task_remind_minutes  INT     NOT NULL DEFAULT 10;
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS task_duration_minutes INT    NOT NULL DEFAULT 60;
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS task_show_weeks      BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS task_week_start      TEXT    NOT NULL DEFAULT 'mon';
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS delay_send_minutes   INT     NOT NULL DEFAULT 0;
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS account_notes        TEXT    NOT NULL DEFAULT '';
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS account_order        TEXT    NOT NULL DEFAULT '';
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS account_calendar     TEXT    NOT NULL DEFAULT '';
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS blacklist            TEXT    NOT NULL DEFAULT '';
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS lock_hash            TEXT    NOT NULL DEFAULT '';

COMMENT ON COLUMN user_prefs.hide_sender_detail IS '读信默认隐藏发件人地址(反转存储,FALSE=展示)';
COMMENT ON COLUMN user_prefs.read_show_forward_detail IS '读信默认展示代发(Sender)信息详情';
COMMENT ON COLUMN user_prefs.no_auto_load_attach IS '不自动加载附件列表(反转存储,FALSE=自动加载)';
COMMENT ON COLUMN user_prefs.quick_views_hidden IS '快捷视图分组整体隐藏';
COMMENT ON COLUMN user_prefs.quick_views IS '快捷视图显示项 JSON 数组(空=全部)';
COMMENT ON COLUMN user_prefs.task_remind_minutes IS '待办默认提醒时间(分钟,0=不提醒)';
COMMENT ON COLUMN user_prefs.task_duration_minutes IS '待办默认时长(分钟)';
COMMENT ON COLUMN user_prefs.task_show_weeks IS '待办/日历显示周数';
COMMENT ON COLUMN user_prefs.task_week_start IS '一周开始日 mon/sun';
COMMENT ON COLUMN user_prefs.delay_send_minutes IS '写信默认延迟发送分钟数(0=关闭)';
COMMENT ON COLUMN user_prefs.account_notes IS '账户备注名 JSON {key:name}';
COMMENT ON COLUMN user_prefs.account_order IS '外部账户排序 JSON 数组(id 字符串)';
COMMENT ON COLUMN user_prefs.account_calendar IS '每账户日历服务开关 JSON {key:bool}';
COMMENT ON COLUMN user_prefs.blacklist IS '黑名单 JSON 数组(地址/域名)';
COMMENT ON COLUMN user_prefs.lock_hash IS '应用安全锁 argon2id 哈希(空=未设锁,不对外返回)';

-- 签名三场景默认:新增转发默认
ALTER TABLE signatures ADD COLUMN IF NOT EXISTS is_default_forward BOOLEAN NOT NULL DEFAULT FALSE;
COMMENT ON COLUMN signatures.is_default_forward IS '转发邮件默认签名';

-- 模板三场景默认
ALTER TABLE mail_templates ADD COLUMN IF NOT EXISTS default_new     BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE mail_templates ADD COLUMN IF NOT EXISTS default_reply   BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE mail_templates ADD COLUMN IF NOT EXISTS default_forward BOOLEAN NOT NULL DEFAULT FALSE;
COMMENT ON COLUMN mail_templates.default_new IS '写新邮件默认模板';
COMMENT ON COLUMN mail_templates.default_reply IS '回复邮件默认模板';
COMMENT ON COLUMN mail_templates.default_forward IS '转发邮件默认模板';
