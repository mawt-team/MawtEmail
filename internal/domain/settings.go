package domain

import "encoding/json"

// 注册设置与人机验证(管理端「注册设置/人机验证」页,存 system_settings 表)。
const (
	SettingKeyRegistration = "registration"
	SettingKeyCaptcha      = "captcha"
	SettingKeyLoginLimit   = "login_limit" // 登录爆破保护(登录/忘记密码/登录验证码等按 IP 限流)
	SettingKeyBrand        = "brand"       // 站点品牌(标题/图标,客户端与管理端共用)
)

// RegistrationSettings 控制用户注册和验证。
type RegistrationSettings struct {
	OpenRegistration    bool     `json:"open_registration"`    // 开放注册:允许新用户注册
	RequireVerify      bool     `json:"require_verify"`      // (已废弃)邮箱验证:原发到本域邮箱形成死循环,改用 RequireTrustedEmail
	RequireTrustedEmail bool     `json:"require_trusted_email"` // 信任邮箱验证:注册时需填写可达信任邮箱并收码验证
	RequireApproval    bool     `json:"require_approval"`    // 注册审核:开启后新用户待管理员批准
	DomainWhitelist    []string `json:"domain_whitelist"`    // 邮箱域名白名单(如 @qq.com、*.edu.cn;留空不限制)
}

// CaptchaSettings 登录和注册的机器人防护(登录/注册可分别开关)。
type CaptchaSettings struct {
	Enabled         bool `json:"enabled"`          // 兼容旧数据:开启时同时作用于登录与注册
	LoginEnabled    bool `json:"login_enabled"`    // 登录人机验证(登录/忘记密码/登录验证码)
	RegisterEnabled bool `json:"register_enabled"` // 注册人机验证(注册/注册验证码发送)
}

// LoginLimitSettings 登录爆破保护(管理端「登录爆破限制」页,存 system_settings 表)。
// 按客户端 IP 限流:窗口内尝试次数上限 + 连续失败锁定;同时作用于客户端与管理端登录。
// 零值字段表示使用默认值(与后端 defaultLimiterConfig 一致)。
type LoginLimitSettings struct {
	Enabled       bool `json:"enabled"`         // 总开关:关闭后不再限流(不推荐)
	MaxAttempt    int  `json:"max_attempt"`     // 窗口内最大尝试次数(默认 20)
	MaxFails      int  `json:"max_fails"`       // 连续失败锁定阈值(默认 5)
	WindowMinutes int  `json:"window_minutes"`  // 统计窗口分钟数(默认 15)
	LockMinutes   int  `json:"lock_minutes"`    // 锁定时长分钟数(默认 15)
}

// BrandSettings 站点品牌(管理端「站点品牌」页,存 system_settings 表)。
// 站点标题作用于浏览器标签页与登录/注册页品牌名;图标为 data URL(如 data:image/png;base64,...)。
type BrandSettings struct {
	SiteName    string `json:"site_name"`     // 站点标题/品牌名(空表示使用默认 MawtEmail)
	LogoDataURL string `json:"logo_data_url"` // 站点图标 data URL(空表示无自定义图标)
}

// NotifyTemplate 通知邮件模板(按事件×语言自定义主题与 HTML 内容)。
type NotifyTemplate struct {
	Event    string `json:"event"`
	Language string `json:"language"`
	Subject  string `json:"subject"`
	HTML     string `json:"html"`
}

// 通知事件码。
const (
	NotifyPasswordReset = "password_reset"
	NotifyVerifyEmail   = "verify_email"
	NotifyWelcome       = "welcome"
	NotifyLoginCode     = "login_code" // 登录邮箱验证码
)

// SettingJSON 将设置序列化为 JSONB 值。
func SettingJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage("{}")
	}
	return b
}
