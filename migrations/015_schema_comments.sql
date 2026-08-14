-- 015_schema_comments.sql:补全全部表注释与字段注释。

-- ---------------------------------------------------------------------------
-- 域 / 用户 / 别名
-- ---------------------------------------------------------------------------

COMMENT ON TABLE domains IS '邮件域:本服务器托管的域名及其 DKIM 密钥';
COMMENT ON COLUMN domains.id IS '主键';
COMMENT ON COLUMN domains.name IS '域名,全局唯一';
COMMENT ON COLUMN domains.is_primary IS '是否主域(系统初始化时创建的第一个域)';
COMMENT ON COLUMN domains.dkim_private_key IS 'DKIM 私钥 PEM,用于外发邮件签名';
COMMENT ON COLUMN domains.dkim_public_key IS 'DKIM 公钥 PEM,供 DNS TXT 记录发布';
COMMENT ON COLUMN domains.created_at IS '创建时间';

COMMENT ON TABLE users IS '邮箱用户账号';
COMMENT ON COLUMN users.id IS '主键';
COMMENT ON COLUMN users.domain_id IS '所属域 ID,外键 domains.id';
COMMENT ON COLUMN users.local_part IS '邮箱本地部分(@ 前),与 domain_id 联合唯一';
COMMENT ON COLUMN users.password_hash IS '密码 argon2id 哈希';
COMMENT ON COLUMN users.display_name IS '显示名称';
COMMENT ON COLUMN users.quota_bytes IS '邮箱容量配额(字节)';
COMMENT ON COLUMN users.used_bytes IS '已使用容量(字节)';
COMMENT ON COLUMN users.is_admin IS '是否管理员';
COMMENT ON COLUMN users.is_active IS '是否启用(停用后禁止登录与投递)';
COMMENT ON COLUMN users.created_at IS '创建时间';
COMMENT ON COLUMN users.totp_secret IS 'TOTP 双因素认证密钥(Base32)';
COMMENT ON COLUMN users.totp_enabled IS '是否启用 TOTP 双因素认证';

COMMENT ON TABLE aliases IS '邮件别名:将某地址的来信转发到目标地址';
COMMENT ON COLUMN aliases.id IS '主键';
COMMENT ON COLUMN aliases.domain_id IS '所属域 ID,外键 domains.id';
COMMENT ON COLUMN aliases.local_part IS '别名本地部分(@ 前),与 domain_id 联合唯一';
COMMENT ON COLUMN aliases.target_address IS '转发目标邮箱地址';
COMMENT ON COLUMN aliases.is_active IS '是否启用';
COMMENT ON COLUMN aliases.created_at IS '创建时间';

-- ---------------------------------------------------------------------------
-- 外发队列
-- ---------------------------------------------------------------------------

COMMENT ON TABLE outbox IS '外发邮件队列:待投递/定时投递的外发邮件';
COMMENT ON COLUMN outbox.id IS '主键';
COMMENT ON COLUMN outbox.from_address IS '发件人地址';
COMMENT ON COLUMN outbox.rcpt_address IS '收件人地址(每个收件人一条记录)';
COMMENT ON COLUMN outbox.data IS '邮件原始内容(RFC 5322)';
COMMENT ON COLUMN outbox.attempts IS '已尝试投递次数';
COMMENT ON COLUMN outbox.max_attempts IS '最大尝试次数';
COMMENT ON COLUMN outbox.next_attempt_at IS '下次尝试投递时间';
COMMENT ON COLUMN outbox.last_error IS '最近一次投递失败的错误信息';
COMMENT ON COLUMN outbox.created_at IS '入队时间';
COMMENT ON COLUMN outbox.delivered_at IS '投递成功时间,NULL 表示未投递';
COMMENT ON COLUMN outbox.send_at IS '定时发送时间,NULL 表示立即发送';
COMMENT ON COLUMN outbox.status IS '投递状态:pending / delivered / failed / cancelled';

-- ---------------------------------------------------------------------------
-- 邮件索引
-- ---------------------------------------------------------------------------

COMMENT ON TABLE mail_messages IS '邮件元数据索引:Maildir 存原始文件,本表存元数据用于列表/搜索/未读数';
COMMENT ON COLUMN mail_messages.id IS '主键';
COMMENT ON COLUMN mail_messages.user_id IS '所属用户 ID,外键 users.id';
COMMENT ON COLUMN mail_messages.folder IS '所在文件夹:inbox / sent / trash / drafts / 自定义';
COMMENT ON COLUMN mail_messages.maildir_rel IS 'Maildir 相对路径,如 new/<name> 或 Sent/<name>';
COMMENT ON COLUMN mail_messages.message_id IS '邮件 Message-ID 头';
COMMENT ON COLUMN mail_messages.subject IS '邮件主题';
COMMENT ON COLUMN mail_messages.from_address IS '发件人地址';
COMMENT ON COLUMN mail_messages.from_name IS '发件人显示名称';
COMMENT ON COLUMN mail_messages.to_addresses IS '收件人地址列表,逗号分隔';
COMMENT ON COLUMN mail_messages.date IS '邮件 Date 头时间';
COMMENT ON COLUMN mail_messages.size_bytes IS '邮件原始文件大小(字节)';
COMMENT ON COLUMN mail_messages.is_read IS '是否已读';
COMMENT ON COLUMN mail_messages.body_text IS '纯文本正文(用于搜索与列表摘要)';
COMMENT ON COLUMN mail_messages.html_body IS 'HTML 正文(用于详情展示)';
COMMENT ON COLUMN mail_messages.created_at IS '入库时间';
COMMENT ON COLUMN mail_messages.search_tsv IS '全文搜索 tsvector,由触发器自动维护';
COMMENT ON COLUMN mail_messages.starred IS '是否星标';
COMMENT ON COLUMN mail_messages.pinned IS '是否置顶';
COMMENT ON COLUMN mail_messages.in_reply_to IS 'In-Reply-To 头,用于会话线程关联';
COMMENT ON COLUMN mail_messages."references" IS 'References 头,用于会话线程与回复链构造';

COMMENT ON FUNCTION mail_search_update() IS '触发器函数:自动维护 mail_messages.search_tsv 全文搜索向量';

-- ---------------------------------------------------------------------------
-- 自动化 / 过滤规则
-- ---------------------------------------------------------------------------

COMMENT ON TABLE user_prefs IS '用户自动化偏好:自动回复与自动转发';
COMMENT ON COLUMN user_prefs.user_id IS '所属用户 ID(主键),外键 users.id';
COMMENT ON COLUMN user_prefs.auto_reply_enabled IS '是否启用自动回复';
COMMENT ON COLUMN user_prefs.auto_reply_subject IS '自动回复主题';
COMMENT ON COLUMN user_prefs.auto_reply_body IS '自动回复正文';
COMMENT ON COLUMN user_prefs.forward_enabled IS '是否启用自动转发';
COMMENT ON COLUMN user_prefs.forward_address IS '自动转发目标地址';

COMMENT ON TABLE mail_filters IS '邮件过滤规则';
COMMENT ON COLUMN mail_filters.id IS '主键';
COMMENT ON COLUMN mail_filters.user_id IS '所属用户 ID,外键 users.id';
COMMENT ON COLUMN mail_filters.field IS '匹配字段:from / subject / to';
COMMENT ON COLUMN mail_filters.pattern IS '匹配子串(大小写不敏感)';
COMMENT ON COLUMN mail_filters.action IS '命中动作:read / star / trash';
COMMENT ON COLUMN mail_filters.active IS '是否启用';

-- ---------------------------------------------------------------------------
-- IMAP
-- ---------------------------------------------------------------------------

COMMENT ON TABLE imap_state IS 'IMAP 文件夹注册与 UIDVALIDITY;INBOX 与内置文件夹 sent/trash/drafts 无需注册,仅 IMAP CREATE 创建的自定义文件夹在此登记';
COMMENT ON COLUMN imap_state.user_id IS '所属用户 ID,外键 users.id';
COMMENT ON COLUMN imap_state.folder IS '小写文件夹名,如 inbox / sent / 自定义名';
COMMENT ON COLUMN imap_state.uid_validity IS '该文件夹的 IMAP UIDVALIDITY';

-- ---------------------------------------------------------------------------
-- 安全
-- ---------------------------------------------------------------------------

COMMENT ON TABLE login_audit IS '登录审计日志';
COMMENT ON COLUMN login_audit.id IS '主键';
COMMENT ON COLUMN login_audit.user_id IS '用户 ID,外键 users.id;登录失败时可能为空';
COMMENT ON COLUMN login_audit.ip IS '客户端 IP';
COMMENT ON COLUMN login_audit.user_agent IS '客户端 User-Agent';
COMMENT ON COLUMN login_audit.success IS '登录是否成功';
COMMENT ON COLUMN login_audit.failure_reason IS '失败原因(成功时为空)';
COMMENT ON COLUMN login_audit.created_at IS '记录时间';

COMMENT ON TABLE password_reset_tokens IS '密码重置令牌';
COMMENT ON COLUMN password_reset_tokens.token_hash IS 'SHA-256(token) 哈希(主键),不存明文令牌';
COMMENT ON COLUMN password_reset_tokens.user_id IS '所属用户 ID,外键 users.id';
COMMENT ON COLUMN password_reset_tokens.expires_at IS '令牌过期时间';
COMMENT ON COLUMN password_reset_tokens.used_at IS '令牌使用时间,NULL 表示未使用';

-- ---------------------------------------------------------------------------
-- 邮件组
-- ---------------------------------------------------------------------------

COMMENT ON TABLE mail_lists IS '邮件组:把发往组地址的邮件投递给多个成员';
COMMENT ON COLUMN mail_lists.id IS '主键';
COMMENT ON COLUMN mail_lists.domain_id IS '所属域 ID,外键 domains.id';
COMMENT ON COLUMN mail_lists.address IS '邮件组完整地址,如 team@example.com';
COMMENT ON COLUMN mail_lists.is_active IS '是否启用';
COMMENT ON COLUMN mail_lists.created_at IS '创建时间';

COMMENT ON TABLE mail_list_members IS '邮件组成员:成员可以是用户/别名/其他邮件组';
COMMENT ON COLUMN mail_list_members.id IS '主键';
COMMENT ON COLUMN mail_list_members.list_id IS '所属邮件组 ID,外键 mail_lists.id';
COMMENT ON COLUMN mail_list_members.address IS '成员邮箱地址';

-- ---------------------------------------------------------------------------
-- 通讯录
-- ---------------------------------------------------------------------------

COMMENT ON TABLE contacts IS '用户通讯录,用于写信收件人自动补全';
COMMENT ON COLUMN contacts.id IS '主键';
COMMENT ON COLUMN contacts.user_id IS '所属用户 ID,外键 users.id';
COMMENT ON COLUMN contacts.email IS '联系人邮箱地址,与 user_id 联合唯一';
COMMENT ON COLUMN contacts.name IS '联系人显示名称';
COMMENT ON COLUMN contacts.created_at IS '创建时间';
COMMENT ON COLUMN contacts.updated_at IS '最近更新时间';

-- ---------------------------------------------------------------------------
-- 日历
-- ---------------------------------------------------------------------------

COMMENT ON TABLE calendar_events IS '应用内日历事件(CalDAV 预留)';
COMMENT ON COLUMN calendar_events.id IS '主键';
COMMENT ON COLUMN calendar_events.user_id IS '所属用户 ID,外键 users.id';
COMMENT ON COLUMN calendar_events.title IS '事件标题';
COMMENT ON COLUMN calendar_events.description IS '事件描述';
COMMENT ON COLUMN calendar_events.start_at IS '开始时间';
COMMENT ON COLUMN calendar_events.end_at IS '结束时间';
COMMENT ON COLUMN calendar_events.all_day IS '是否全天事件';
COMMENT ON COLUMN calendar_events.created_at IS '创建时间';

-- ---------------------------------------------------------------------------
-- DMARC 报告
-- ---------------------------------------------------------------------------

COMMENT ON TABLE dmarc_reports IS '接收的 DMARC 聚合报告(rua 邮件解析后入库)';
COMMENT ON COLUMN dmarc_reports.id IS '主键';
COMMENT ON COLUMN dmarc_reports.from_domain IS '报告组织域(发件域)';
COMMENT ON COLUMN dmarc_reports.subject IS '报告邮件主题';
COMMENT ON COLUMN dmarc_reports.report_xml IS '原始 XML 报告内容(gzip 解压后)';
COMMENT ON COLUMN dmarc_reports.org_name IS '报告组织名称';
COMMENT ON COLUMN dmarc_reports.report_id IS '报告 ID';
COMMENT ON COLUMN dmarc_reports.records IS '报告中的记录条数';
COMMENT ON COLUMN dmarc_reports.pass_count IS 'DMARC 校验通过的记录数';
COMMENT ON COLUMN dmarc_reports.received_at IS '报告接收时间';
