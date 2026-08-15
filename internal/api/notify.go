package api

import (
	"context"
	"encoding/json"
	htmlpkg "html"
	"strings"

	"github.com/mawt-dev/MawtEmail/internal/domain"
)

// 通知邮件模板引擎:按 事件×语言 自定义主题与 HTML 内容;
// 未自定义时使用代码内官方默认模板。变量用 {{name}} 占位。

// NotifyEventMeta 事件元数据(管理端模板页展示)。
type NotifyEventMeta struct {
	Event   string `json:"event"`
	NameZh  string `json:"name_zh"`
	NameEn  string `json:"name_en"`
	DescZh  string `json:"desc_zh"`
	DescEn  string `json:"desc_en"`
	TagsZh  []string `json:"tags_zh"`
	TagsEn  []string `json:"tags_en"`
}

// NotifyEvents 全部通知事件(顺序即管理端展示顺序)。
var NotifyEvents = []NotifyEventMeta{
	{
		Event:  domain.NotifyPasswordReset,
		NameZh: "密码重置", NameEn: "Password Reset",
		DescZh: "用户请求密码重置链接时发送。", DescEn: "Sent when a user requests a password reset link.",
		TagsZh: []string{"认证安全", "事务邮件"}, TagsEn: []string{"Auth", "Transactional"},
	},
	{
		Event:  domain.NotifyVerifyEmail,
		NameZh: "邮箱验证", NameEn: "Email Verification",
		DescZh: "新用户注册需要邮箱验证时发送验证码。", DescEn: "Sent with a verification code when email verification is required at registration.",
		TagsZh: []string{"认证安全", "事务邮件"}, TagsEn: []string{"Auth", "Transactional"},
	},
	{
		Event:  domain.NotifyWelcome,
		NameZh: "欢迎信", NameEn: "Welcome",
		DescZh: "新用户注册成功后发送。", DescEn: "Sent after a new account is registered.",
		TagsZh: []string{"事务邮件"}, TagsEn: []string{"Transactional"},
	},
	{
		Event:  domain.NotifyLoginCode,
		NameZh: "登录验证码", NameEn: "Login Code",
		DescZh: "用户选择验证码登录时发送验证码。", DescEn: "Sent with a verification code when the user signs in with a one-time code.",
		TagsZh: []string{"认证安全", "事务邮件"}, TagsEn: []string{"Auth", "Transactional"},
	},
	{
		Event:  domain.NotifyMailGroupInvite,
		NameZh: "邮件群邀请", NameEn: "Mail Group Invitation",
		DescZh: "邀请用户加入邮件群时发送邀请卡片邮件。", DescEn: "Sent with an invitation card when a member invites someone to join a mail group.",
		TagsZh: []string{"邮件群", "事务邮件"}, TagsEn: []string{"Mail Group", "Transactional"},
	},
}

// defaultNotifyTemplates 官方默认模板(事件×语言)。
var defaultNotifyTemplates = map[string]map[string]domain.NotifyTemplate{
	domain.NotifyPasswordReset: {
		"zh": {
			Subject: "[{{site_name}}] 密码重置请求",
			HTML: `<!DOCTYPE html>
<html>
<head><meta charset="UTF-8"></head>
<body style="margin:0;padding:24px;background:#f4f4f5;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;color:#18181b;">
  <div style="max-width:640px;margin:0 auto;background:#ffffff;border-radius:12px;overflow:hidden;">
    <div style="background:#5b5bd6;padding:24px 32px;"><h1 style="margin:0;color:#ffffff;font-size:20px;">密码重置</h1></div>
    <div style="padding:32px;">
      <p>{{email}},您好:</p>
      <p>我们收到了您的密码重置请求,请点击下方按钮设置新密码(链接 {{expire}} 内有效,仅可使用一次):</p>
      <p style="text-align:center;margin:28px 0;"><a href="{{reset_link}}" style="display:inline-block;background:#5b5bd6;color:#ffffff;text-decoration:none;padding:12px 28px;border-radius:8px;font-size:14px;">重置密码</a></p>
      <p style="color:#71717a;font-size:12px;">如果按钮无法点击,请复制链接到浏览器打开:{{reset_link}}</p>
      <p style="color:#71717a;font-size:12px;">如果这不是您本人的操作,请忽略此邮件,您的密码不会被修改。</p>
    </div>
    <div style="padding:16px 32px;background:#fafafa;color:#a1a1aa;font-size:12px;">{{site_name}} 系统自动发送,请勿直接回复。</div>
  </div>
</body>
</html>`,
		},
		"en": {
			Subject: "[{{site_name}}] Password Reset Request",
			HTML: `<!DOCTYPE html>
<html>
<head><meta charset="UTF-8"></head>
<body style="margin:0;padding:24px;background:#f4f4f5;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;color:#18181b;">
  <div style="max-width:640px;margin:0 auto;background:#ffffff;border-radius:12px;overflow:hidden;">
    <div style="background:#5b5bd6;padding:24px 32px;"><h1 style="margin:0;color:#ffffff;font-size:20px;">Password Reset</h1></div>
    <div style="padding:32px;">
      <p>Hello {{email}},</p>
      <p>We received a request to reset your password. Click the button below to set a new password (the link is valid for {{expire}} and can be used once):</p>
      <p style="text-align:center;margin:28px 0;"><a href="{{reset_link}}" style="display:inline-block;background:#5b5bd6;color:#ffffff;text-decoration:none;padding:12px 28px;border-radius:8px;font-size:14px;">Reset Password</a></p>
      <p style="color:#71717a;font-size:12px;">If the button does not work, copy this link into your browser: {{reset_link}}</p>
      <p style="color:#71717a;font-size:12px;">If you did not request this, you can safely ignore this email.</p>
    </div>
    <div style="padding:16px 32px;background:#fafafa;color:#a1a1aa;font-size:12px;">This is an automated message from {{site_name}}.</div>
  </div>
</body>
</html>`,
		},
	},
	domain.NotifyVerifyEmail: {
		"zh": {
			Subject: "[{{site_name}}] 注册邮箱验证码",
			HTML: `<!DOCTYPE html>
<html>
<head><meta charset="UTF-8"></head>
<body style="margin:0;padding:24px;background:#f4f4f5;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;color:#18181b;">
  <div style="max-width:640px;margin:0 auto;background:#ffffff;border-radius:12px;overflow:hidden;">
    <div style="background:#5b5bd6;padding:24px 32px;"><h1 style="margin:0;color:#ffffff;font-size:20px;">邮箱验证</h1></div>
    <div style="padding:32px;">
      <p>{{email}},您好:</p>
      <p>您正在注册 {{site_name}} 邮箱,验证码为:</p>
      <p style="text-align:center;margin:28px 0;font-size:32px;font-weight:700;letter-spacing:8px;color:#5b5bd6;">{{code}}</p>
      <p style="color:#71717a;font-size:12px;">验证码 {{expire}} 内有效,请勿泄露给他人。如非本人操作请忽略。</p>
    </div>
    <div style="padding:16px 32px;background:#fafafa;color:#a1a1aa;font-size:12px;">{{site_name}} 系统自动发送,请勿直接回复。</div>
  </div>
</body>
</html>`,
		},
		"en": {
			Subject: "[{{site_name}}] Registration Verification Code",
			HTML: `<!DOCTYPE html>
<html>
<head><meta charset="UTF-8"></head>
<body style="margin:0;padding:24px;background:#f4f4f5;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;color:#18181b;">
  <div style="max-width:640px;margin:0 auto;background:#ffffff;border-radius:12px;overflow:hidden;">
    <div style="background:#5b5bd6;padding:24px 32px;"><h1 style="margin:0;color:#ffffff;font-size:20px;">Email Verification</h1></div>
    <div style="padding:32px;">
      <p>Hello {{email}},</p>
      <p>Your {{site_name}} registration verification code is:</p>
      <p style="text-align:center;margin:28px 0;font-size:32px;font-weight:700;letter-spacing:8px;color:#5b5bd6;">{{code}}</p>
      <p style="color:#71717a;font-size:12px;">The code expires in {{expire}}. Do not share it. If you did not request this, ignore this email.</p>
    </div>
    <div style="padding:16px 32px;background:#fafafa;color:#a1a1aa;font-size:12px;">This is an automated message from {{site_name}}.</div>
  </div>
</body>
</html>`,
		},
	},
	domain.NotifyLoginCode: {
		"zh": {
			Subject: "[{{site_name}}] 登录验证码",
			HTML: `<!DOCTYPE html>
<html>
<head><meta charset="UTF-8"></head>
<body style="margin:0;padding:24px;background:#f4f4f5;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;color:#18181b;">
  <div style="max-width:640px;margin:0 auto;background:#ffffff;border-radius:12px;overflow:hidden;">
    <div style="background:#5b5bd6;padding:24px 32px;"><h1 style="margin:0;color:#ffffff;font-size:20px;">登录验证码</h1></div>
    <div style="padding:32px;">
      <p>{{email}},您好:</p>
      <p>您正在登录 {{site_name}} 邮箱,验证码为:</p>
      <p style="text-align:center;margin:28px 0;font-size:32px;font-weight:700;letter-spacing:8px;color:#5b5bd6;">{{code}}</p>
      <p style="color:#71717a;font-size:12px;">验证码 {{expire}} 内有效,请勿泄露给他人。如非本人操作请忽略。</p>
    </div>
    <div style="padding:16px 32px;background:#fafafa;color:#a1a1aa;font-size:12px;">{{site_name}} 系统自动发送,请勿直接回复。</div>
  </div>
</body>
</html>`,
		},
		"en": {
			Subject: "[{{site_name}}] Login Verification Code",
			HTML: `<!DOCTYPE html>
<html>
<head><meta charset="UTF-8"></head>
<body style="margin:0;padding:24px;background:#f4f4f5;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;color:#18181b;">
  <div style="max-width:640px;margin:0 auto;background:#ffffff;border-radius:12px;overflow:hidden;">
    <div style="background:#5b5bd6;padding:24px 32px;"><h1 style="margin:0;color:#ffffff;font-size:20px;">Login Verification Code</h1></div>
    <div style="padding:32px;">
      <p>Hello {{email}},</p>
      <p>Your {{site_name}} login verification code is:</p>
      <p style="text-align:center;margin:28px 0;font-size:32px;font-weight:700;letter-spacing:8px;color:#5b5bd6;">{{code}}</p>
      <p style="color:#71717a;font-size:12px;">The code expires in {{expire}}. Do not share it. If you did not request this, ignore this email.</p>
    </div>
    <div style="padding:16px 32px;background:#fafafa;color:#a1a1aa;font-size:12px;">This is an automated message from {{site_name}}.</div>
  </div>
</body>
</html>`,
		},
	},
	domain.NotifyWelcome: {
		"zh": {
			Subject: "欢迎使用 {{site_name}}",
			HTML: `<!DOCTYPE html>
<html>
<head><meta charset="UTF-8"></head>
<body style="margin:0;padding:24px;background:#f4f4f5;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;color:#18181b;">
  <div style="max-width:640px;margin:0 auto;background:#ffffff;border-radius:12px;overflow:hidden;">
    <div style="background:#5b5bd6;padding:24px 32px;"><h1 style="margin:0;color:#ffffff;font-size:20px;">欢迎使用 {{site_name}}</h1></div>
    <div style="padding:32px;">
      <p>{{email}},您好:</p>
      <p>您的邮箱已注册成功,现在可以登录并开始使用:</p>
      <p style="text-align:center;margin:28px 0;"><a href="{{login_url}}" style="display:inline-block;background:#5b5bd6;color:#ffffff;text-decoration:none;padding:12px 28px;border-radius:8px;font-size:14px;">登录邮箱</a></p>
    </div>
    <div style="padding:16px 32px;background:#fafafa;color:#a1a1aa;font-size:12px;">{{site_name}} 系统自动发送,请勿直接回复。</div>
  </div>
</body>
</html>`,
		},
		"en": {
			Subject: "Welcome to {{site_name}}",
			HTML: `<!DOCTYPE html>
<html>
<head><meta charset="UTF-8"></head>
<body style="margin:0;padding:24px;background:#f4f4f5;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;color:#18181b;">
  <div style="max-width:640px;margin:0 auto;background:#ffffff;border-radius:12px;overflow:hidden;">
    <div style="background:#5b5bd6;padding:24px 32px;"><h1 style="margin:0;color:#ffffff;font-size:20px;">Welcome to {{site_name}}</h1></div>
    <div style="padding:32px;">
      <p>Hello {{email}},</p>
      <p>Your mailbox has been created. Sign in to get started:</p>
      <p style="text-align:center;margin:28px 0;"><a href="{{login_url}}" style="display:inline-block;background:#5b5bd6;color:#ffffff;text-decoration:none;padding:12px 28px;border-radius:8px;font-size:14px;">Sign In</a></p>
    </div>
    <div style="padding:16px 32px;background:#fafafa;color:#a1a1aa;font-size:12px;">This is an automated message from {{site_name}}.</div>
  </div>
</body>
</html>`,
		},
	},
	domain.NotifyMailGroupInvite: {
		"zh": {
			Subject: "{{inviter}} 邀请你加入邮件群 {{group_name}}",
			HTML: `<!DOCTYPE html>
<html>
<head><meta charset="UTF-8"></head>
<body style="margin:0;padding:24px;background:#f4f4f5;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;color:#18181b;">
  <div style="max-width:640px;margin:0 auto;background:#ffffff;border-radius:12px;overflow:hidden;">
    <div style="background:#5b5bd6;padding:24px 32px;"><h1 style="margin:0;color:#ffffff;font-size:20px;">邮件群邀请</h1></div>
    <div style="padding:32px;">
      <p>{{email}},您好:</p>
      <p>{{inviter}} 邀请你加入邮件群:</p>
      <div style="margin:24px 0;border:1px solid #e4e4e7;border-radius:12px;overflow:hidden;">
        <div style="padding:16px 20px;background:#fafafa;border-bottom:1px solid #e4e4e7;">
          <div style="font-size:16px;font-weight:700;color:#18181b;">{{group_name}}</div>
          <div style="font-size:12px;color:#71717a;margin-top:2px;">{{group_address}}</div>
        </div>
        <div style="padding:16px 20px;background:#ffffff;">
          <p style="text-align:center;margin:0;"><a href="{{invite_url}}" style="display:inline-block;background:#5b5bd6;color:#ffffff;text-decoration:none;padding:12px 28px;border-radius:8px;font-size:14px;">接受邀请</a></p>
          <p style="color:#71717a;font-size:12px;margin-top:12px;">点击按钮即可加入群聊。若按钮无法点击,请复制链接到浏览器打开:{{invite_url}}</p>
        </div>
      </div>
      <p style="color:#71717a;font-size:12px;">如非本人意愿加入,请忽略此邮件。</p>
    </div>
    <div style="padding:16px 32px;background:#fafafa;color:#a1a1aa;font-size:12px;">{{site_name}} 系统自动发送,请勿直接回复。</div>
  </div>
</body>
</html>`,
		},
		"en": {
			Subject: "{{inviter}} invited you to join {{group_name}}",
			HTML: `<!DOCTYPE html>
<html>
<head><meta charset="UTF-8"></head>
<body style="margin:0;padding:24px;background:#f4f4f5;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;color:#18181b;">
  <div style="max-width:640px;margin:0 auto;background:#ffffff;border-radius:12px;overflow:hidden;">
    <div style="background:#5b5bd6;padding:24px 32px;"><h1 style="margin:0;color:#ffffff;font-size:20px;">Mail Group Invitation</h1></div>
    <div style="padding:32px;">
      <p>Hello {{email}},</p>
      <p>{{inviter}} invited you to join the mail group:</p>
      <div style="margin:24px 0;border:1px solid #e4e4e7;border-radius:12px;overflow:hidden;">
        <div style="padding:16px 20px;background:#fafafa;border-bottom:1px solid #e4e4e7;">
          <div style="font-size:16px;font-weight:700;color:#18181b;">{{group_name}}</div>
          <div style="font-size:12px;color:#71717a;margin-top:2px;">{{group_address}}</div>
        </div>
        <div style="padding:16px 20px;background:#ffffff;">
          <p style="text-align:center;margin:0;"><a href="{{invite_url}}" style="display:inline-block;background:#5b5bd6;color:#ffffff;text-decoration:none;padding:12px 28px;border-radius:8px;font-size:14px;">Accept Invitation</a></p>
          <p style="color:#71717a;font-size:12px;margin-top:12px;">Click the button to join the group. If the button does not work, copy this link into your browser: {{invite_url}}</p>
        </div>
      </div>
      <p style="color:#71717a;font-size:12px;">If you do not wish to join, ignore this email.</p>
    </div>
    <div style="padding:16px 32px;background:#fafafa;color:#a1a1aa;font-size:12px;">This is an automated message from {{site_name}}.</div>
  </div>
</body>
</html>`,
		},
	},
}

// DefaultNotifyTemplate 返回官方默认模板(未知事件/语言回退 zh)。
func DefaultNotifyTemplate(event, language string) domain.NotifyTemplate {
	langs, ok := defaultNotifyTemplates[event]
	if !ok {
		return domain.NotifyTemplate{Event: event, Language: language}
	}
	t, ok := langs[language]
	if !ok {
		t = langs["zh"]
	}
	t.Event = event
	t.Language = language
	return t
}

// siteName 站点名(模板变量 {{site_name}};优先管理端品牌设置,缺省回落 "MawtEmail")。
func (s *Server) siteName() string {
	b := s.brandSettings(context.Background())
	if strings.TrimSpace(b.SiteName) != "" {
		return b.SiteName
	}
	return "MawtEmail"
}

// resolveNotifyTemplate 取自定义模板,无则官方默认。
func (s *Server) resolveNotifyTemplate(ctx context.Context, event, language string) domain.NotifyTemplate {
	if language != "en" {
		language = "zh"
	}
	t, err := s.store.GetNotifyTemplate(ctx, event, language)
	if err != nil {
		s.logger.Warn("读取通知模板失败,回退默认", "event", event, "lang", language, "error", err)
	}
	if t == nil {
		def := DefaultNotifyTemplate(event, language)
		return def
	}
	return *t
}

// renderNotify 渲染通知模板(主题+HTML),替换 {{var}} 变量。
// HTML 正文中的变量值一律 HTML 转义,防管理员模板被变量值注入脚本。
func (s *Server) renderNotify(ctx context.Context, event, language string, vars map[string]string) (string, string) {
	t := s.resolveNotifyTemplate(ctx, event, language)
	subject, html := t.Subject, t.HTML
	for k, v := range vars {
		subject = strings.ReplaceAll(subject, "{{"+k+"}}", v)
		html = strings.ReplaceAll(html, "{{"+k+"}}", htmlpkg.EscapeString(v))
	}
	return subject, html
}

// sendNotifyMail 渲染并发送通知邮件(HTML)。
func (s *Server) sendNotifyMail(ctx context.Context, to, event, language string, vars map[string]string) {
	if vars == nil {
		vars = map[string]string{}
	}
	if _, ok := vars["site_name"]; !ok {
		vars["site_name"] = s.siteName()
	}
	if _, ok := vars["email"]; !ok {
		vars["email"] = to
	}
	subject, html := s.renderNotify(ctx, event, language, vars)
	msg := "From: Mail Delivery System <MAILER-DAEMON@" + s.hostname + ">\r\n" +
		"To: " + to + "\r\n" +
		"Subject: =?utf-8?B?" + base64Encode(subject) + "?=\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/html; charset=utf-8\r\n" +
		"Content-Transfer-Encoding: 8bit\r\n\r\n" +
		html
	if err := s.router.SendSystemMail(ctx, "MAILER-DAEMON@"+s.hostname, to, []byte(msg)); err != nil {
		s.logger.Warn("通知邮件入队失败", "to", to, "event", event, "error", err)
	}
}

// ---------------------------------------------------------------------------
// 注册设置 / 人机验证设置读取
// ---------------------------------------------------------------------------

// registrationSettings 读取注册设置(缺省为关闭)。
func (s *Server) registrationSettings(ctx context.Context) domain.RegistrationSettings {
	var out domain.RegistrationSettings
	raw, ok, err := s.store.GetSetting(ctx, domain.SettingKeyRegistration)
	if err != nil || !ok {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	return out
}

// normalizeCaptcha 兼容旧版单一开关:仅存 enabled 时,登录/注册开关均继承其值。
func normalizeCaptcha(c domain.CaptchaSettings) domain.CaptchaSettings {
	if c.Enabled && !c.LoginEnabled && !c.RegisterEnabled {
		c.LoginEnabled = true
		c.RegisterEnabled = true
	}
	return c
}

// captchaSettings 读取人机验证设置(缺省为关闭)。
func (s *Server) captchaSettings(ctx context.Context) domain.CaptchaSettings {
	var out domain.CaptchaSettings
	raw, ok, err := s.store.GetSetting(ctx, domain.SettingKeyCaptcha)
	if err != nil || !ok {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	return normalizeCaptcha(out)
}

// domainWhitelistAllowed 白名单匹配:留空不限制;条目支持 @qq.com / *.edu.cn / gmail.com。
func domainWhitelistAllowed(whitelist []string, emailDomain string) bool {
	emailDomain = strings.ToLower(strings.TrimSpace(emailDomain))
	if len(whitelist) == 0 {
		return true
	}
	for _, entry := range whitelist {
		e := strings.ToLower(strings.TrimSpace(entry))
		e = strings.TrimPrefix(e, "@")
		if e == "" {
			continue
		}
		if strings.HasPrefix(e, "*.") {
			suffix := strings.TrimPrefix(e, "*.")
			if emailDomain == suffix || strings.HasSuffix(emailDomain, "."+suffix) {
				return true
			}
			continue
		}
		if emailDomain == e {
			return true
		}
	}
	return false
}
