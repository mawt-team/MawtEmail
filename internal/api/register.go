package api

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/auth"
	"github.com/mawtemail/mawtemail/internal/domain"
	"github.com/mawtemail/mawtemail/internal/store"
)

// handlePublicConfig 公开配置(登录/注册页渲染用,无需认证):
// 是否开放注册、注册是否需邮箱验证、登录/注册人机验证开关、主域名(@后缀输入用)。
func (s *Server) handlePublicConfig(w http.ResponseWriter, r *http.Request) {
	reg := s.registrationSettings(r.Context())
	cap := s.captchaSettings(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"registration_open":              reg.OpenRegistration,
		"require_verify":                 reg.RequireVerify,
		"require_trusted_email":          reg.RequireTrustedEmail,
		"require_approval":               reg.RequireApproval,
		"login_captcha":                  cap.LoginEnabled,
		"register_captcha":               cap.RegisterEnabled,
		"primary_domain":                 s.primaryDomain(r.Context()),
		"trusted_email_domain_whitelist": reg.DomainWhitelist,
	})
}

type registrationCaptchaAction uint8

const (
	registrationCaptchaSendVerifyCode registrationCaptchaAction = iota
	registrationCaptchaSubmit
)

// registrationCaptchaRequired scopes the captcha to sending verification email.
// The emailed code protects the final registration submission.
func registrationCaptchaRequired(enabled bool, action registrationCaptchaAction) bool {
	return enabled && action == registrationCaptchaSendVerifyCode
}

// handleNewCaptcha 签发一张人机验证图(登录/注册/发验证码通用)。
func (s *Server) handleNewCaptcha(w http.ResponseWriter, r *http.Request) {
	id, img := IssueCaptcha()
	writeJSON(w, http.StatusOK, map[string]string{"id": id, "image": img})
}

// splitEmail 拆分邮箱为 localPart 与 domain(小写);格式错误返回 ok=false。
func splitEmail(email string) (local, dom string, ok bool) {
	email = strings.ToLower(strings.TrimSpace(email))
	at := strings.LastIndex(email, "@")
	if at <= 0 || at == len(email)-1 {
		return "", "", false
	}
	return email[:at], email[at+1:], true
}

// handleSendVerifyCode 发送注册信任邮箱验证码(防枚举:一律返回成功)。
// 验证码发给用户填写的信任邮箱(可达外部邮箱),而非正在注册的本域邮箱,避免死循环。
func (s *Server) handleSendVerifyCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TrustedEmail string `json:"trusted_email"`
		Lang         string `json:"lang"`
		CaptchaID    string `json:"captcha_id"`
		CaptchaCode  string `json:"captcha_code"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.TrustedEmail) == "" {
		writeErr(w, http.StatusBadRequest, "请提供信任邮箱地址")
		return
	}
	if !s.limiter.allow(s.clientIP(r), time.Now()) {
		writeErr(w, http.StatusTooManyRequests, "请求过于频繁,请稍后再试")
		return
	}
	reg := s.registrationSettings(r.Context())
	if !reg.OpenRegistration {
		writeErr(w, http.StatusForbidden, "系统未开放注册")
		return
	}
	if !reg.RequireTrustedEmail {
		writeErr(w, http.StatusBadRequest, "未开启信任邮箱验证")
		return
	}
	if registrationCaptchaRequired(s.captchaSettings(r.Context()).RegisterEnabled, registrationCaptchaSendVerifyCode) && !VerifyCaptcha(req.CaptchaID, req.CaptchaCode) {
		writeErr(w, http.StatusBadRequest, "人机验证失败,请重试")
		return
	}
	_, dom, ok := splitEmail(req.TrustedEmail)
	if !ok {
		writeErr(w, http.StatusBadRequest, "信任邮箱格式不正确")
		return
	}
	if !domainWhitelistAllowed(reg.DomainWhitelist, dom) {
		writeErr(w, http.StatusForbidden, "该信任邮箱域名不在白名单内")
		return
	}
	trusted := strings.ToLower(strings.TrimSpace(req.TrustedEmail))
	n, _ := rand.Int(rand.Reader, big.NewInt(1000000))
	code := fmt.Sprintf("%06d", n.Int64())
	if err := s.store.CreateVerifyCode(r.Context(), trusted, code, store.VerifyCodeRegister, 10*time.Minute); err != nil {
		s.logger.Warn("保存验证码失败", "email", trusted, "error", err)
		writeErr(w, http.StatusInternalServerError, "验证码发送失败")
		return
	}
	lang := req.Lang
	if lang != "en" {
		lang = "zh"
	}
	expire := map[string]string{"zh": "10 分钟", "en": "10 minutes"}[lang]
	s.sendNotifyMail(r.Context(), trusted, domain.NotifyVerifyEmail, lang, map[string]string{
		"code": code, "expire": expire,
	})
	// 开发模式无法真正收信,把验证码写入日志便于联调
	if strings.Contains(s.cfg.Server.PublicURL, "localhost") || strings.Contains(s.cfg.Server.PublicURL, "127.0.0.1") {
		s.logger.Info("注册信任邮箱验证码(开发模式)", "email", trusted, "code", code)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleRegister 开放注册:校验设置/白名单/人机验证/信任邮箱验证码后创建账号并签发会话;
// 若开启注册审核,则创建待审核账号(pending_review,不可登录)并提示等待审核,不签发会话。
func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email        string `json:"email"`
		Password     string `json:"password"`
		DisplayName  string `json:"display_name"`
		TrustedEmail string `json:"trusted_email"`
		Code         string `json:"code"`
		Lang         string `json:"lang"`
		CaptchaID    string `json:"captcha_id"`
		CaptchaCode  string `json:"captcha_code"`
		DeviceID     string `json:"device_id"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Email) == "" || req.Password == "" {
		writeErr(w, http.StatusBadRequest, "请提供邮箱与密码")
		return
	}
	if !s.limiter.allow(s.clientIP(r), time.Now()) {
		writeErr(w, http.StatusTooManyRequests, "请求过于频繁,请稍后再试")
		return
	}
	reg := s.registrationSettings(r.Context())
	if !reg.OpenRegistration {
		writeErr(w, http.StatusForbidden, "系统未开放注册")
		return
	}
	if registrationCaptchaRequired(s.captchaSettings(r.Context()).RegisterEnabled, registrationCaptchaSubmit) && !VerifyCaptcha(req.CaptchaID, req.CaptchaCode) {
		writeErr(w, http.StatusBadRequest, "人机验证失败,请重试")
		return
	}
	local, dom, ok := splitEmail(req.Email)
	if !ok {
		writeErr(w, http.StatusBadRequest, "邮箱格式不正确")
		return
	}
	if !domainWhitelistAllowed(reg.DomainWhitelist, dom) {
		writeErr(w, http.StatusForbidden, "该邮箱域名不在注册白名单内")
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	trusted := strings.ToLower(strings.TrimSpace(req.TrustedEmail))
	// 信任邮箱验证码:发给信任邮箱(而非正在注册的本域邮箱),避免死循环。
	if reg.RequireTrustedEmail {
		if trusted == "" {
			writeErr(w, http.StatusBadRequest, "请提供信任邮箱")
			return
		}
		_, trustedDomain, ok := splitEmail(trusted)
		if !ok {
			writeErr(w, http.StatusBadRequest, "信任邮箱格式不正确")
			return
		}
		if !domainWhitelistAllowed(reg.DomainWhitelist, trustedDomain) {
			writeErr(w, http.StatusForbidden, "该信任邮箱域名不在白名单内")
			return
		}
		if strings.TrimSpace(req.Code) == "" {
			writeErr(w, http.StatusBadRequest, "请输入邮箱验证码")
			return
		}
		okc, err := s.store.ConsumeVerifyCode(r.Context(), trusted, strings.TrimSpace(req.Code), store.VerifyCodeRegister)
		if err != nil || !okc {
			writeErr(w, http.StatusBadRequest, "验证码错误或已过期")
			return
		}
	}
	if err := domain.ValidateLocalPart(local); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := domain.ValidatePassword(req.Password); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	displayName, err := cleanDisplayName(req.DisplayName)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	d, err := s.store.GetDomainByName(r.Context(), dom)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "该邮箱域名未在本服务器托管,无法注册")
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "生成密码哈希失败")
		return
	}
	// 注册审核开启:创建待审核账号(不可登录),提示等待审核。
	status := "active"
	active := true
	if reg.RequireApproval {
		status = "pending_review"
		active = false
	}
	u, err := s.store.CreateUser(r.Context(), 0, &domain.User{
		DomainID:     d.ID,
		LocalPart:    local,
		PasswordHash: hash,
		DisplayName:  displayName,
		TrustedEmail: trusted,
		Status:       status,
		// 开放注册的新用户也拿全局默认容量(0=不限)
		QuotaBytes: s.cfg.Limits.DefaultUserQuotaBytes,
		IsActive:   active,
		IsAdmin:    false,
	})
	if err != nil {
		if err == store.ErrConflict {
			writeErr(w, http.StatusConflict, "该邮箱已被注册")
			return
		}
		s.logger.Warn("注册创建用户失败", "email", email, "error", err)
		writeErr(w, http.StatusInternalServerError, "注册失败")
		return
	}
	// 待审核:不签发会话,不发欢迎信(审核通过后再发),提示等待审核。
	if reg.RequireApproval {
		s.logger.Info("注册待审核", "email", email, "trusted_email", trusted, "user_id", u.ID)
		writeJSON(w, http.StatusOK, map[string]any{"pending": true})
		return
	}
	s.auditLogin(r, &u.ID, true, "register")
	// 欢迎信(尽力而为,不阻塞注册)
	lang := req.Lang
	if lang != "en" {
		lang = "zh"
	}
	s.sendNotifyMail(r.Context(), email, domain.NotifyWelcome, lang, map[string]string{
		"login_url": strings.TrimRight(s.cfg.Server.PublicURL, "/") + "/login",
	})
	s.issueSession(w, r, u, dom, req.DeviceID)
}
