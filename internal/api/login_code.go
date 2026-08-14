package api

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mawtemail/mawtemail/internal/domain"
	"github.com/mawtemail/mawtemail/internal/store"
)

// loginCodeGuard 按邮箱限制登录验证码:发送冷却 60 秒;
// 校验失败计数超限后锁定该邮箱(防分布式 IP 绕过登录限流器枚举验证码)。
// 纯内存实现,适合单实例部署。
type loginCodeGuard struct {
	mu    sync.Mutex
	sent  map[string]time.Time // 邮箱 → 上次发送时间
	fails map[string]*codeFailState
}

// codeFailState 是单个邮箱的验证码校验失败状态。
type codeFailState struct {
	fails       int
	lockedUntil time.Time
}

func newLoginCodeGuard() *loginCodeGuard {
	return &loginCodeGuard{
		sent:  make(map[string]time.Time),
		fails: make(map[string]*codeFailState),
	}
}

// cooldownOK 判断邮箱是否已过发送冷却期,通过时记录本次发送时间。
func (g *loginCodeGuard) cooldownOK(email string, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if last, ok := g.sent[email]; ok && now.Sub(last) < time.Minute {
		return false
	}
	g.sent[email] = now
	return true
}

// verifyBlocked 判断邮箱是否处于校验锁定中。
func (g *loginCodeGuard) verifyBlocked(email string, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	st := g.fails[email]
	if st == nil {
		return false
	}
	if now.Before(st.lockedUntil) {
		return true
	}
	if !st.lockedUntil.IsZero() {
		delete(g.fails, email) // 锁定期已过,重置
	}
	return false
}

// fail 记录一次验证码校验失败;连续 5 次失败锁定该邮箱 15 分钟。
func (g *loginCodeGuard) fail(email string, now time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	st := g.fails[email]
	if st == nil {
		st = &codeFailState{}
		g.fails[email] = st
	}
	st.fails++
	if st.fails >= 5 {
		st.lockedUntil = now.Add(15 * time.Minute)
	}
}

// clear 清除验证码校验成功邮箱的失败计数。
func (g *loginCodeGuard) clear(email string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.fails, email)
}

// handleSendLoginCode 发送登录邮箱验证码(防枚举:账号不存在也返回成功)。
// 与注册验证码共用 email_verify_codes 表,purpose = 'login' 区分。
func (s *Server) handleSendLoginCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email       string `json:"email"`
		Lang        string `json:"lang"`
		CaptchaID   string `json:"captcha_id"`
		CaptchaCode string `json:"captcha_code"`
		TrustedSlot string `json:"trusted_slot"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Email) == "" {
		writeErr(w, http.StatusBadRequest, "请提供邮箱地址")
		return
	}
	if !s.limiter.allow(s.clientIP(r), time.Now()) {
		writeErr(w, http.StatusTooManyRequests, "请求过于频繁,请稍后再试")
		return
	}
	// 邮箱级冷却:60 秒内不可重复发送,防验证码轰炸
	if !s.loginCodeGuard.cooldownOK(strings.ToLower(strings.TrimSpace(req.Email)), time.Now()) {
		writeErr(w, http.StatusTooManyRequests, "验证码发送过于频繁,请 1 分钟后再试")
		return
	}
	// 人机验证:按「登录」开关约束(验证码登录同样需要)
	if s.captchaSettings(r.Context()).LoginEnabled && !VerifyCaptcha(req.CaptchaID, req.CaptchaCode) {
		writeErr(w, http.StatusBadRequest, "人机验证失败,请重试")
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	// 账号不存在或已禁用时静默返回,防账号枚举
	u, _, err := s.store.GetUserByEmail(r.Context(), email)
	if err != nil || !u.IsActive {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	emails, err := s.store.GetTrustedEmails(r.Context(), u.ID)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	to := selectTrustedEmail(emails, req.TrustedSlot)
	if to == "" {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	n, _ := rand.Int(rand.Reader, big.NewInt(1000000))
	code := fmt.Sprintf("%06d", n.Int64())
	if err := s.store.CreateVerifyCode(r.Context(), email, code, store.VerifyCodeLogin, 10*time.Minute); err != nil {
		s.logger.Warn("保存登录验证码失败", "email", email, "error", err)
		writeErr(w, http.StatusInternalServerError, "验证码发送失败")
		return
	}
	lang := req.Lang
	if lang != "en" {
		lang = "zh"
	}
	expire := map[string]string{"zh": "10 分钟", "en": "10 minutes"}[lang]
	s.sendNotifyMail(r.Context(), to, domain.NotifyLoginCode, lang, map[string]string{
		"code": code, "expire": expire,
	})
	// 开发模式无法真正收信,把验证码写入日志便于联调
	if strings.Contains(s.cfg.Server.PublicURL, "localhost") || strings.Contains(s.cfg.Server.PublicURL, "127.0.0.1") {
		s.logger.Info("登录验证码(开发模式)", "email", email, "code", code)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func selectTrustedEmail(emails store.TrustedEmails, slot string) string {
	if slot == "backup" {
		return emails.Backup
	}
	return emails.Primary
}

// handleLoginCodeVerify 用邮箱验证码登录:校验验证码后签发会话。
// 与密码登录一致:启用 2FA 的用户仍需完成动态码校验(预令牌流程)。
func (s *Server) handleLoginCodeVerify(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	now := time.Now()
	if !s.limiter.allow(ip, now) {
		writeErr(w, http.StatusTooManyRequests, "登录尝试过于频繁,请稍后再试")
		return
	}
	var req struct {
		Email    string `json:"email"`
		Code     string `json:"code"`
		DeviceID string `json:"device_id"` // 前端生成的设备 UUID
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Email) == "" || strings.TrimSpace(req.Code) == "" {
		writeErr(w, http.StatusBadRequest, "请提供邮箱与验证码")
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	u, domainName, err := s.store.GetUserByEmail(r.Context(), email)
	if err != nil || !u.IsActive {
		s.limiter.fail(ip, now)
		s.auditLogin(r, nil, false, "unknown user or inactive")
		writeErr(w, http.StatusUnauthorized, "验证码错误或已过期")
		return
	}
	// 邮箱级校验锁定:连续失败后锁定,防分布式 IP 枚举 6 位验证码
	if s.loginCodeGuard.verifyBlocked(email, now) {
		s.auditLogin(r, &u.ID, false, "login code locked")
		writeErr(w, http.StatusUnauthorized, "验证码错误或已过期")
		return
	}
	okc, err := s.store.ConsumeVerifyCode(r.Context(), email, strings.TrimSpace(req.Code), store.VerifyCodeLogin)
	if err != nil || !okc {
		s.loginCodeGuard.fail(email, now)
		s.limiter.fail(ip, now)
		s.auditLogin(r, &u.ID, false, "bad login code")
		writeErr(w, http.StatusUnauthorized, "验证码错误或已过期")
		return
	}
	s.loginCodeGuard.clear(email)
	s.limiter.success(ip)
	s.auditLogin(r, &u.ID, true, "")

	// 启用 2FA:先签发短期预令牌,待校验动态码后再换正式令牌
	if u.TotpEnabled {
		pre, err := s.issuer.Issue2FA(u.ID, req.Email)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "签发令牌失败")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"need_2fa": true, "pre_token": pre})
		return
	}
	s.issueSession(w, r, u, domainName, req.DeviceID)
}
