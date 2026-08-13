package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/domain"
)

// 管理端「注册设置 / 人机验证 / 登录爆破限制 / 站点品牌 / 邮件模板」API。

// handleAdminGetRegistration 读取注册设置(控制用户注册和验证)。
func (s *Server) handleAdminGetRegistration(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.registrationSettings(r.Context()))
}

// handleAdminPutRegistration 保存注册设置。
func (s *Server) handleAdminPutRegistration(w http.ResponseWriter, r *http.Request) {
	var req domain.RegistrationSettings
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	// 白名单条目规范化:去空白、过滤空串
	clean := make([]string, 0, len(req.DomainWhitelist))
	for _, e := range req.DomainWhitelist {
		if v := strings.TrimSpace(e); v != "" {
			clean = append(clean, v)
		}
	}
	req.DomainWhitelist = clean
	if err := s.store.PutSetting(r.Context(), currentUserID(r), domain.SettingKeyRegistration, domain.SettingJSON(req)); err != nil {
		writeErr(w, http.StatusInternalServerError, "保存失败")
		return
	}
	writeJSON(w, http.StatusOK, req)
}

// handleAdminGetCaptcha 读取人机验证设置(登录和注册的机器人防护)。
func (s *Server) handleAdminGetCaptcha(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.captchaSettings(r.Context()))
}

// handleAdminPutCaptcha 保存人机验证设置。
func (s *Server) handleAdminPutCaptcha(w http.ResponseWriter, r *http.Request) {
	var req domain.CaptchaSettings
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	if err := s.store.PutSetting(r.Context(), currentUserID(r), domain.SettingKeyCaptcha, domain.SettingJSON(req)); err != nil {
		writeErr(w, http.StatusInternalServerError, "保存失败")
		return
	}
	writeJSON(w, http.StatusOK, req)
}

// ---------------------------------------------------------------------------
// 登录爆破保护(按 IP 限流 + 连续失败锁定,作用于客户端与管理端登录)
// ---------------------------------------------------------------------------

// 登录爆破保护参数边界(防止误配为 0 或异常值)。
const (
	loginLimitWindowMin = 1  // 统计窗口下限(分钟)
	loginLimitWindowMax = 1440
	loginLimitAttemptMin = 1
	loginLimitAttemptMax = 1000
	loginLimitFailsMin   = 1
	loginLimitFailsMax   = 100
	loginLimitLockMin    = 1 // 锁定时长下限(分钟)
	loginLimitLockMax    = 1440
)

// normalizeLoginLimit 规范化数值字段:非法(<=0)回落默认值,超界钳制到允许范围。
func normalizeLoginLimit(c domain.LoginLimitSettings) domain.LoginLimitSettings {
	def := domain.LoginLimitSettings{
		Enabled:       true,
		MaxAttempt:    defaultLimiterConfig.maxAttempt,
		MaxFails:      defaultLimiterConfig.maxFails,
		WindowMinutes: int(defaultLimiterConfig.windowSize / time.Minute),
		LockMinutes:   int(defaultLimiterConfig.lockFor / time.Minute),
	}
	if c.MaxAttempt < loginLimitAttemptMin || c.MaxAttempt > loginLimitAttemptMax {
		c.MaxAttempt = def.MaxAttempt
	}
	if c.MaxFails < loginLimitFailsMin || c.MaxFails > loginLimitFailsMax {
		c.MaxFails = def.MaxFails
	}
	if c.WindowMinutes < loginLimitWindowMin || c.WindowMinutes > loginLimitWindowMax {
		c.WindowMinutes = def.WindowMinutes
	}
	if c.LockMinutes < loginLimitLockMin || c.LockMinutes > loginLimitLockMax {
		c.LockMinutes = def.LockMinutes
	}
	return c
}

// loginLimitSettings 读取登录爆破保护设置。
// 无记录(未配置过)时返回默认启用+默认参数;已配置时保留用户显式设置的 enabled。
func (s *Server) loginLimitSettings(ctx context.Context) domain.LoginLimitSettings {
	var out domain.LoginLimitSettings
	raw, ok, err := s.store.GetSetting(ctx, domain.SettingKeyLoginLimit)
	if err != nil || !ok {
		out.Enabled = true // 默认开启爆破保护
		return normalizeLoginLimit(out)
	}
	_ = json.Unmarshal(raw, &out)
	return normalizeLoginLimit(out)
}

// applyLoginLimit 把规范化后的设置写入限流器(实时生效)。
func (s *Server) applyLoginLimit(c domain.LoginLimitSettings) {
	s.limiter.setConfig(limiterConfig{
		enabled:    c.Enabled,
		windowSize: time.Duration(c.WindowMinutes) * time.Minute,
		maxAttempt: c.MaxAttempt,
		maxFails:   c.MaxFails,
		lockFor:    time.Duration(c.LockMinutes) * time.Minute,
	})
}

// handleAdminGetLoginLimit 读取登录爆破保护设置。
func (s *Server) handleAdminGetLoginLimit(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.loginLimitSettings(r.Context()))
}

// handleAdminPutLoginLimit 保存登录爆破保护设置并实时生效。
func (s *Server) handleAdminPutLoginLimit(w http.ResponseWriter, r *http.Request) {
	var req domain.LoginLimitSettings
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	req = normalizeLoginLimit(req)
	if err := s.store.PutSetting(r.Context(), currentUserID(r), domain.SettingKeyLoginLimit, domain.SettingJSON(req)); err != nil {
		writeErr(w, http.StatusInternalServerError, "保存失败")
		return
	}
	s.applyLoginLimit(req)
	writeJSON(w, http.StatusOK, req)
}

// ---------------------------------------------------------------------------
// 站点品牌(标题/图标,客户端与管理端共用)
// ---------------------------------------------------------------------------

// handleAdminGetBrand 读取站点品牌设置。
func (s *Server) handleAdminGetBrand(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.brandSettings(r.Context()))
}

// handleAdminPutBrand 保存站点品牌设置(标题与图标)。
func (s *Server) handleAdminPutBrand(w http.ResponseWriter, r *http.Request) {
	var req domain.BrandSettings
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	req.SiteName = strings.TrimSpace(req.SiteName)
	if len([]rune(req.SiteName)) > 60 {
		writeErr(w, http.StatusBadRequest, "站点标题过长(最多 60 字)")
		return
	}
	req.LogoDataURL = strings.TrimSpace(req.LogoDataURL)
	if req.LogoDataURL != "" {
		if _, _, ok := parseImageDataURL(req.LogoDataURL); !ok {
			writeErr(w, http.StatusBadRequest, "图标格式不支持或过大(仅限 PNG/JPEG/WebP/GIF/ICO,≤256KB)")
			return
		}
	}
	if err := s.store.PutSetting(r.Context(), currentUserID(r), domain.SettingKeyBrand, domain.SettingJSON(req)); err != nil {
		writeErr(w, http.StatusInternalServerError, "保存失败")
		return
	}
	writeJSON(w, http.StatusOK, req)
}

// handleAdminNotifyEvents 通知事件元数据(模板页事件下拉)。
func (s *Server) handleAdminNotifyEvents(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, NotifyEvents)
}

// notifyTemplateView 模板页视图:当前生效值 + 是否自定义 + 官方默认。
type notifyTemplateView struct {
	Event          string `json:"event"`
	Language       string `json:"language"`
	Subject        string `json:"subject"`
	HTML           string `json:"html"`
	IsCustom       bool   `json:"is_custom"`
	DefaultSubject string `json:"default_subject"`
	DefaultHTML    string `json:"default_html"`
}

// handleAdminGetNotifyTemplate 读取指定 事件×语言 的模板(含官方默认)。
func (s *Server) handleAdminGetNotifyTemplate(w http.ResponseWriter, r *http.Request) {
	event := r.URL.Query().Get("event")
	lang := r.URL.Query().Get("language")
	if lang != "en" {
		lang = "zh"
	}
	if _, ok := defaultNotifyTemplates[event]; !ok {
		writeErr(w, http.StatusBadRequest, "未知事件")
		return
	}
	def := DefaultNotifyTemplate(event, lang)
	view := notifyTemplateView{
		Event: event, Language: lang,
		Subject: def.Subject, HTML: def.HTML,
		DefaultSubject: def.Subject, DefaultHTML: def.HTML,
	}
	custom, err := s.store.GetNotifyTemplate(r.Context(), event, lang)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取模板失败")
		return
	}
	if custom != nil {
		view.Subject, view.HTML, view.IsCustom = custom.Subject, custom.HTML, true
	}
	writeJSON(w, http.StatusOK, view)
}

// handleAdminPutNotifyTemplate 保存自定义通知模板(按事件和语言自定义主题与 HTML 内容)。
func (s *Server) handleAdminPutNotifyTemplate(w http.ResponseWriter, r *http.Request) {
	var req domain.NotifyTemplate
	if err := decodeJSON(r, &req); err != nil || req.Event == "" {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	if _, ok := defaultNotifyTemplates[req.Event]; !ok {
		writeErr(w, http.StatusBadRequest, "未知事件")
		return
	}
	if req.Language != "en" {
		req.Language = "zh"
	}
	if strings.TrimSpace(req.Subject) == "" || strings.TrimSpace(req.HTML) == "" {
		writeErr(w, http.StatusBadRequest, "主题与 HTML 模板不能为空")
		return
	}
	if err := s.store.UpsertNotifyTemplate(r.Context(), currentUserID(r), &req); err != nil {
		writeErr(w, http.StatusInternalServerError, "保存模板失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleAdminRestoreNotifyTemplate 恢复官方模板(软删自定义记录)。
func (s *Server) handleAdminRestoreNotifyTemplate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Event    string `json:"event"`
		Language string `json:"language"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Event == "" {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	if req.Language != "en" {
		req.Language = "zh"
	}
	if err := s.store.RestoreNotifyTemplate(r.Context(), currentUserID(r), req.Event, req.Language); err != nil {
		writeErr(w, http.StatusInternalServerError, "恢复模板失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
