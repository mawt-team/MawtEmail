package domain

import "encoding/json"

// 注册设置与人机验证(管理端「注册设置/人机验证」页,存 system_settings 表)。
const (
	SettingKeyRegistration = "registration"
	SettingKeyCaptcha      = "captcha"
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
