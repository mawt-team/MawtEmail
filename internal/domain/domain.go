// Package domain 定义 mawtemail 的核心领域模型:域、用户、别名。
package domain

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Domain 是一个邮件域,如 example.com。
type Domain struct {
	ID             int64     `json:"id"`
	Name           string    `json:"name"`
	IsPrimary      bool      `json:"is_primary"`
	DKIMPrivateKey string    `json:"-"`
	DKIMPublicKey  string    `json:"dkim_public_key,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

// User 是一个邮箱用户。
type User struct {
	ID           int64     `json:"id"`
	DomainID     int64     `json:"domain_id"`
	LocalPart    string    `json:"local_part"`
	PasswordHash []byte    `json:"-"`
	DisplayName  string    `json:"display_name"`
	QuotaBytes   int64     `json:"quota_bytes"`
	UsedBytes    int64     `json:"used_bytes"`
	IsAdmin      bool      `json:"is_admin"`
	IsActive     bool      `json:"is_active"`
	TrustedEmail string    `json:"trusted_email"` // 注册时填写的信任邮箱(接收注册验证码)
	Status       string    `json:"status"`        // active / pending_review
	TotpSecret   string    `json:"-"`             // TOTP base32 密钥,不对外暴露
	TotpEnabled  bool      `json:"totp_enabled"`  // 是否启用双因素认证
	CreatedAt    time.Time `json:"created_at"`

	// 账户级额度(NULL=跟随系统默认,0=不限,>0=具体值)
	MaxMails            *int   `json:"max_mails,omitempty"`
	CloudMaxFileBytes   *int64 `json:"cloud_max_file_bytes,omitempty"`
	MaxGroupRecipients  *int   `json:"max_group_recipients,omitempty"`
	CloudRetainDays     *int   `json:"cloud_retain_days,omitempty"`
	CloudQuotaBytes     *int64 `json:"cloud_quota_bytes,omitempty"`
	CloudTTLDays        *int   `json:"cloud_ttl_days,omitempty"`
	MaxFilterRules      *int   `json:"max_filter_rules,omitempty"`
	MaxAggregateRules   *int   `json:"max_aggregate_rules,omitempty"`
	MaxContactGroups    *int   `json:"max_contact_groups,omitempty"`
	MaxMailListMembers  *int   `json:"max_mail_list_members,omitempty"`
	MaxMailTemplates    *int   `json:"max_mail_templates,omitempty"`
	MaxDevices          *int   `json:"max_devices,omitempty"`
	MaxExternalAccounts *int   `json:"max_external_accounts,omitempty"`
	MaxNotes            *int   `json:"max_notes,omitempty"`
	MailRecoveryDays    *int   `json:"mail_recovery_days,omitempty"`
	TrashRetentionDays  *int   `json:"trash_retention_days,omitempty"`
}

// Alias 是一个邮箱别名,把别名地址转发到目标地址。
type Alias struct {
	ID            int64     `json:"id"`
	DomainID      int64     `json:"domain_id"`
	LocalPart     string    `json:"local_part"`
	TargetAddress string    `json:"target_address"`
	IsActive      bool      `json:"is_active"`
	CreatedAt     time.Time `json:"created_at"`
}

// AliasRequest 是靓号别名申请(对标网易 VIP 邮箱,本项目免费)。
type AliasRequest struct {
	ID         int64      `json:"id"`
	UserID     int64      `json:"user_id"`
	LocalPart  string     `json:"local_part"`
	DomainID   int64      `json:"domain_id"`
	Status     string     `json:"status"`      // pending / approved / rejected
	Reason     string     `json:"reason"`      // 申请理由
	ReviewNote string     `json:"review_note"` // 审批备注
	ReviewedAt *time.Time `json:"reviewed_at"` // 审批时间(仅 approved/rejected)
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// UserPrefs 是用户偏好(自动回复/自动转发/自动归档/通知/发送撤销等)。
type UserPrefs struct {
	UserID                  int64  `json:"-"`
	AutoReplyEnabled        bool   `json:"auto_reply_enabled"`
	AutoReplySubject        string `json:"auto_reply_subject"`
	AutoReplyBody           string `json:"auto_reply_body"`
	ForwardEnabled          bool   `json:"forward_enabled"`
	ForwardAddress          string `json:"forward_address"`
	ArchiveEnabled          bool   `json:"archive_enabled"`           // 自动归档开关
	ArchiveDays             int    `json:"archive_days"`              // 归档天数阈值(收件箱中早于该天数的邮件被归档)
	NotifyEnabled           bool   `json:"notify_enabled"`            // 新邮件桌面通知开关
	NotifySound             bool   `json:"notify_sound"`              // 新邮件提示音开关
	UndoSendSeconds         int    `json:"undo_send_seconds"`         // 发送撤销窗口(秒),0=禁用
	LoadRemoteImages        bool   `json:"load_remote_images"`        // 自动加载远程图片
	ListDensity             string `json:"list_density"`              // 列表密度 compact/comfortable
	ReplyPrefix             string `json:"reply_prefix"`              // 回复前缀 language/text/code
	TrashAutoPurgeDays      int    `json:"trash_auto_purge_days"`     // 垃圾箱自动清理天数(0=禁用)
	QuotaWarnPercent        int    `json:"quota_warn_percent"`        // 容量预警阈值百分比
	ComposeFontSize         int    `json:"compose_font_size"`         // 写信编辑器默认字号(px)
	Avatar                  string `json:"avatar"`                    // 用户头像 data URL(客户端缩图后,空=未设置)
	AppearanceMode          string `json:"appearance_mode"`           // 外观:主题模式 light/dark/system(空=未保存过)
	AppearanceAccent        string `json:"appearance_accent"`         // 外观:配色主题(空=未保存过;custom=自定义)
	AppearanceFont          string `json:"appearance_font"`           // 外观:界面字体(空=未保存过)
	AppearanceFontSize      string `json:"appearance_font_size"`      // 外观:界面字体大小 small/medium/large/xlarge(空=未保存过)
	AppearanceRadius        string `json:"appearance_radius"`         // 外观:圆角样式 none/small/large(空=未保存过)
	AppearanceCustomAccent  string `json:"appearance_custom_accent"`  // 外观:自定义主色 hex(accent=custom 时生效)
	AppearanceCustomBg      string `json:"appearance_custom_bg"`      // 外观:自定义背景色 hex(accent=custom 时生效)
	HideSenderDetail        bool   `json:"hide_sender_detail"`        // 读信默认隐藏发件人地址(反转存储)
	ReadShowForward         bool   `json:"read_show_forward_detail"`  // 读信默认展示代发信息详情
	NoAutoLoadAttach        bool   `json:"no_auto_load_attach"`       // 不自动加载附件列表(反转存储)
	QuickViewsHidden        bool   `json:"quick_views_hidden"`        // 快捷视图整体隐藏
	QuickViews              string `json:"quick_views"`               // 快捷视图显示项 JSON 数组(空=全部)
	TaskRemindMinutes       int    `json:"task_remind_minutes"`       // 待办默认提醒分钟(0=不提醒)
	TaskDurationMinutes     int    `json:"task_duration_minutes"`     // 待办默认时长分钟
	TaskShowWeeks           bool   `json:"task_show_weeks"`           // 显示周数
	TaskWeekStart           string `json:"task_week_start"`           // 一周开始日 mon/sun
	DelaySendMinutes        int    `json:"delay_send_minutes"`        // 写信默认延迟发送分钟(0=关闭)
	AlwaysReceipt           bool   `json:"always_receipt"`            // 写信默认请求已读回执(「始终已读回执」)
	AccountNotes            string `json:"account_notes"`             // 账户备注名 JSON
	AccountOrder            string `json:"account_order"`             // 外部账户排序 JSON
	AccountCalendar         string `json:"account_calendar"`          // 每账户日历服务开关 JSON
	Blacklist               string `json:"blacklist"`                 // 黑名单 JSON 数组(兼容旧数据,本地账号默认值)
	Whitelist               string `json:"whitelist"`                 // 收信白名单 JSON 数组(兼容旧数据,本地账号默认值)
	AccountDelaySend        string `json:"account_delay_send"`        // 按账号延迟发送分钟数 JSON
	AccountBlacklist        string `json:"account_blacklist"`         // 按账号黑名单 JSON
	AccountWhitelist        string `json:"account_whitelist"`         // 按账号白名单 JSON
	AccountAutoReply        string `json:"account_auto_reply"`        // 按账号自动回复 JSON
	AccountForward          string `json:"account_forward"`           // 按账号自动转发 JSON
	LockHash                string `json:"-"`                         // 安全锁 argon2id 哈希(不对外返回)
	LoginGeoFence           string `json:"login_geo_fence"`           // 地理围栏:允许的 IP CIDR 段 JSON 数组(空=不限)
	MfaPolicy               string `json:"mfa_policy"`                // MFA 策略:off/new_device/always
	MfaTrustDays            int    `json:"mfa_trust_days"`            // 信任设备天数(new_device 策略用)
	ThreadAggregateEnabled  bool   `json:"thread_aggregate_enabled"`  // 邮件列表：会话聚合
	ThreadDefaultExpanded   bool   `json:"thread_default_expanded"`   // 邮件列表：会话默认展开(进入列表时展开全部)
	ShowSenderAvatar        bool   `json:"show_sender_avatar"`        // 邮件列表：显示发件人头像
	PromoAggregateEnabled   bool   `json:"promo_aggregate_enabled"`   // 邮件列表：推广邮件聚合
	MarkReadAfterOpen       bool   `json:"mark_read_after_open"`      // 阅读邮件后立即标为已读
	ShowQuickFolders        bool   `json:"show_quick_folders"`        // 文件夹列表：显示快捷文件夹
	AccountDefaultCollapsed bool   `json:"account_default_collapsed"` // 侧栏：邮箱账户默认折叠(本地+外部账号节点)
	FolderVisibility        string `json:"folder_visibility"`         // 文件夹显隐/折叠状态 JSON
	ShowLargeAttachments    bool   `json:"show_large_attachments"`    // 是否显示超大附件入口
	ImapEnabled             bool   `json:"imap_enabled"`              // 是否允许 IMAP 客户端访问(默认 true)
	Pop3Enabled             bool   `json:"pop3_enabled"`              // 是否允许 POP3 客户端下载(默认 true)
	OrganizeAutoFilterImportant bool `json:"organize_auto_filter_important"` // 整理:收到新邮件时自动筛选重要邮件(星标联系人/发件方高优先级自动标红旗)
	OrganizeAutoClassifyLabel   bool `json:"organize_auto_classify_label"`   // 整理:收到新邮件时自动分类打标(来信 label 规则总开关)
}

// accountJSONMap 辅助解析 user_prefs 中的账号级 JSON 字段。
func accountJSONMap(raw string) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	if raw == "" {
		return out
	}
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}

func setAccountJSONValue(raw, account string, v any) string {
	m := accountJSONMap(raw)
	b, err := json.Marshal(v)
	if err != nil {
		return raw
	}
	m[account] = b
	out, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return string(out)
}

// DelaySendMinutesFor 返回指定账号的延迟发送分钟数,未设置时回退到本地账号旧字段,仍无则返回 0。
func (p *UserPrefs) DelaySendMinutesFor(account string) int {
	m := accountJSONMap(p.AccountDelaySend)
	if v, ok := m[account]; ok {
		var n int
		if json.Unmarshal(v, &n) == nil {
			return n
		}
	}
	if account != "local" {
		return p.DelaySendMinutesFor("local")
	}
	return p.DelaySendMinutes
}

// SetDelaySendMinutesFor 设置指定账号的延迟发送分钟数,同时同步本地账号旧字段以保持兼容。
func (p *UserPrefs) SetDelaySendMinutesFor(account string, n int) {
	p.AccountDelaySend = setAccountJSONValue(p.AccountDelaySend, account, n)
	if account == "local" {
		p.DelaySendMinutes = n
	}
}

// BlacklistFor 返回指定账号的黑名单数组,未设置时回退到本地账号旧字段。
func (p *UserPrefs) BlacklistFor(account string) []string {
	m := accountJSONMap(p.AccountBlacklist)
	if v, ok := m[account]; ok {
		var arr []string
		if json.Unmarshal(v, &arr) == nil {
			return arr
		}
	}
	if account != "local" {
		return p.BlacklistFor("local")
	}
	var arr []string
	_ = json.Unmarshal([]byte(p.Blacklist), &arr)
	return arr
}

// SetBlacklistFor 设置指定账号的黑名单数组,同时同步本地账号旧字段以保持兼容。
func (p *UserPrefs) SetBlacklistFor(account string, arr []string) {
	p.AccountBlacklist = setAccountJSONValue(p.AccountBlacklist, account, arr)
	if account == "local" {
		b, _ := json.Marshal(arr)
		p.Blacklist = string(b)
	}
}

// WhitelistFor 返回指定账号的白名单数组,未设置时回退到本地账号旧字段。
func (p *UserPrefs) WhitelistFor(account string) []string {
	m := accountJSONMap(p.AccountWhitelist)
	if v, ok := m[account]; ok {
		var arr []string
		if json.Unmarshal(v, &arr) == nil {
			return arr
		}
	}
	if account != "local" {
		return p.WhitelistFor("local")
	}
	var arr []string
	_ = json.Unmarshal([]byte(p.Whitelist), &arr)
	return arr
}

// SetWhitelistFor 设置指定账号的白名单数组,同时同步本地账号旧字段以保持兼容。
func (p *UserPrefs) SetWhitelistFor(account string, arr []string) {
	p.AccountWhitelist = setAccountJSONValue(p.AccountWhitelist, account, arr)
	if account == "local" {
		b, _ := json.Marshal(arr)
		p.Whitelist = string(b)
	}
}

type accountAutoReply struct {
	Enabled bool   `json:"enabled"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

// AutoReplyFor 返回指定账号的自动回复设置,未设置时回退到本地账号旧字段。
func (p *UserPrefs) AutoReplyFor(account string) (enabled bool, subject, body string) {
	m := accountJSONMap(p.AccountAutoReply)
	if v, ok := m[account]; ok {
		var r accountAutoReply
		if json.Unmarshal(v, &r) == nil {
			return r.Enabled, r.Subject, r.Body
		}
	}
	if account != "local" {
		return p.AutoReplyFor("local")
	}
	return p.AutoReplyEnabled, p.AutoReplySubject, p.AutoReplyBody
}

// SetAutoReplyFor 设置指定账号的自动回复,同时同步本地账号旧字段以保持兼容。
func (p *UserPrefs) SetAutoReplyFor(account string, enabled bool, subject, body string) {
	p.AccountAutoReply = setAccountJSONValue(p.AccountAutoReply, account, accountAutoReply{Enabled: enabled, Subject: subject, Body: body})
	if account == "local" {
		p.AutoReplyEnabled, p.AutoReplySubject, p.AutoReplyBody = enabled, subject, body
	}
}

type accountForward struct {
	Enabled bool   `json:"enabled"`
	Address string `json:"address"`
}

// ForwardFor 返回指定账号的自动转发设置,未设置时回退到本地账号旧字段。
func (p *UserPrefs) ForwardFor(account string) (enabled bool, address string) {
	m := accountJSONMap(p.AccountForward)
	if v, ok := m[account]; ok {
		var r accountForward
		if json.Unmarshal(v, &r) == nil {
			return r.Enabled, r.Address
		}
	}
	if account != "local" {
		return p.ForwardFor("local")
	}
	return p.ForwardEnabled, p.ForwardAddress
}

// SetForwardFor 设置指定账号的自动转发,同时同步本地账号旧字段以保持兼容。
func (p *UserPrefs) SetForwardFor(account string, enabled bool, address string) {
	p.AccountForward = setAccountJSONValue(p.AccountForward, account, accountForward{Enabled: enabled, Address: address})
	if account == "local" {
		p.ForwardEnabled, p.ForwardAddress = enabled, address
	}
}

// MailLockRule 是敏感邮件加锁规则(安全管家),命中规则的邮件在阅读前要求安全锁二次验证。
type MailLockRule struct {
	ID         int64     `json:"id"`
	UserID     int64     `json:"-"`
	MatchType  string    `json:"match_type"`  // sender(发件人地址)/subject(主题关键词)/label(标签 ID)
	MatchValue string    `json:"match_value"` // 匹配值
	CreatedAt  time.Time `json:"created_at"`
}

// ArchiveUser 是一个启用自动归档的用户及其策略(定时归档任务用)。
type ArchiveUser struct {
	UserID      int64
	LocalPart   string
	DomainName  string
	ArchiveDays int
}

// MailFilter 是一条邮件过滤规则。
type MailFilter struct {
	ID        int64  `json:"id"`
	UserID    int64  `json:"-"`
	AccountID int64  `json:"account_id"` // 所属邮箱账号:0=本地账号,>0=外部代收账号
	Field     string `json:"field"`      // from / subject / to / cc / bcc / size_larger
	Pattern   string `json:"pattern"`    // 匹配子串(大小写不敏感);size_larger 为字节数
	Action    string `json:"action"`     // read / star / trash / move / label / snooze
	Folder    string `json:"folder"`     // move 动作的目标文件夹
	Value     string `json:"value"`      // label=标签 id;snooze=分钟数
	Active    bool   `json:"active"`
}

// MailIndex 是投递邮件时写入的元数据索引。
type MailIndex struct {
	UserID            int64
	Folder            string // inbox / sent / trash 等
	MaildirRel        string // 存储相对路径,如 new/<name>
	MessageID         string
	InReplyTo         string // In-Reply-To 头(会话线程链)
	References        string // References 头(会话线程链)
	Subject           string
	FromAddress       string
	FromName          string
	ToAddresses       string // 逗号分隔
	CcAddresses       string // 抄送地址列表(逗号分隔,IMAP SEARCH CC 检索用)
	Date              time.Time
	SizeBytes         int64
	BodyText          string
	HTMLBody          string
	HasAttachment     bool   // 是否含附件(入库时由 MIME 解析判定,供搜索过滤)
	AttachmentNames   string // 附件文件名列表(| 分隔,供附件关键词搜索)
	ReceiptRequested  bool   // 发件方请求已读回执(Disposition-Notification-To 头)
	Priority          bool   // 紧急邮件(发件方标记高优先级头)
	ExternalAccountID int64  // 外部账号来源(0=本地邮件)
}

var (
	localPartRe      = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]{2,17}$`) // 3-18 字符,字母开头,仅字母/数字/下划线
	aliasLocalPartRe = regexp.MustCompile(`^[a-zA-Z0-9._%+-]{3,5}$`)      // 3-5 位短地址别名
	domainRe         = regexp.MustCompile(`^(?i)[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)
	emailRe          = regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)+$`)
)

// ValidateDomainName 校验域名格式,如 example.com。
func ValidateDomainName(name string) error {
	name = strings.TrimSpace(strings.ToLower(name))
	if !domainRe.MatchString(name) {
		return fmt.Errorf("无效的域名: %q", name)
	}
	return nil
}

// ValidateLocalPart 校验邮箱本地部分(用户名),如 alice。
func ValidateLocalPart(local string) error {
	local = strings.TrimSpace(local)
	if len(local) < 3 || len(local) > 18 {
		return fmt.Errorf("账号长度必须在 3-18 个字符之间")
	}
	if !localPartRe.MatchString(local) {
		return fmt.Errorf("账号须以字母开头,仅含字母、数字、下划线")
	}
	return nil
}

// ValidateAliasLocalPart 校验靓号别名本地部分:3-5 位,仅含字母、数字、._%+-。
func ValidateAliasLocalPart(local string) error {
	local = strings.TrimSpace(local)
	if len(local) < 3 || len(local) > 5 {
		return fmt.Errorf("靓号别名长度必须在 3-5 个字符之间")
	}
	if !aliasLocalPartRe.MatchString(local) {
		return fmt.Errorf("靓号别名仅含字母、数字、._%%+-")
	}
	return nil
}

// ValidateAddress 校验完整邮箱地址,如 alice@example.com。
func ValidateAddress(addr string) error {
	addr = strings.TrimSpace(addr)
	if !emailRe.MatchString(addr) {
		return fmt.Errorf("无效的邮箱地址: %q", addr)
	}
	return nil
}

// MinPasswordLen 是新建/重置密码的最小长度。
const MinPasswordLen = 8

// ValidatePassword 校验密码强度(长度下限),创建用户与重置密码共用。
func ValidatePassword(pass string) error {
	if len(pass) < MinPasswordLen {
		return fmt.Errorf("密码长度至少 %d 位", MinPasswordLen)
	}
	return nil
}

// Email 返回用户的完整邮箱地址。
func (u *User) Email(domainName string) string {
	return u.LocalPart + "@" + domainName
}
