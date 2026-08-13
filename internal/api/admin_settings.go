package api

import (
	"net/http"
	"strings"

	"github.com/mawtemail/mawtemail/internal/domain"
)

// 管理端「注册设置 / 人机验证 / 邮件模板」API。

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
