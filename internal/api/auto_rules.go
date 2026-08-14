package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/store"
)

// autoRuleRequest 是自动规则请求体。
type autoRuleRequest struct {
	Kind    string  `json:"kind"`
	Enabled *bool   `json:"enabled"`
	Target  string  `json:"target"`
	Subject string  `json:"subject"`
	Body    string  `json:"body"`
	StartAt *string `json:"start_at"`
	EndAt   *string `json:"end_at"`
}

func parseRuleTimes(req autoRuleRequest) (*time.Time, *time.Time) {
	var start, end *time.Time
	if req.StartAt != nil && *req.StartAt != "" {
		if t, err := time.Parse(time.RFC3339, *req.StartAt); err == nil {
			start = &t
		}
	}
	if req.EndAt != nil && *req.EndAt != "" {
		if t, err := time.Parse(time.RFC3339, *req.EndAt); err == nil {
			end = &t
		}
	}
	return start, end
}

// handleListAutoRules 返回当前用户的自动回复/转发规则。
func (s *Server) handleListAutoRules(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListAutoRules(r.Context(), currentUserID(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询自动规则失败")
		return
	}
	writeList(w, items)
}

// handleCreateAutoRule 创建自动规则(kind=reply/forward)。
func (s *Server) handleCreateAutoRule(w http.ResponseWriter, r *http.Request) {
	var req autoRuleRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	if req.Kind != "reply" && req.Kind != "forward" {
		writeErr(w, http.StatusBadRequest, "规则类型仅支持 reply/forward")
		return
	}
	if req.Kind == "forward" && req.Target == "" {
		writeErr(w, http.StatusBadRequest, "转发规则需填写目标地址")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	start, end := parseRuleTimes(req)
	// 规则主题防邮件头注入:剥离 CR/LF 并限制长度
	req.Subject = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(req.Subject, "\r", ""), "\n", ""))
	if len(req.Subject) > 200 {
		req.Subject = req.Subject[:200]
	}
	rule, err := s.store.CreateAutoRule(r.Context(), currentUserID(r), currentUserID(r), &store.AutoRule{
		UserID: currentUserID(r), Kind: req.Kind, Enabled: enabled, Target: req.Target,
		Subject: req.Subject, Body: req.Body, StartAt: start, EndAt: end,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建自动规则失败")
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

// handleUpdateAutoRule 更新自动规则(含启用开关)。
func (s *Server) handleUpdateAutoRule(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的规则 ID")
		return
	}
	var req autoRuleRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	uid := currentUserID(r)
	existing, err := s.store.GetAutoRule(r.Context(), uid, id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "规则不存在")
		return
	}
	kind := req.Kind
	if kind == "" {
		kind = existing.Kind
	}
	enabled := existing.Enabled
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	target := req.Target
	if target == "" {
		target = existing.Target
	}
	subject := req.Subject
	if subject == "" {
		subject = existing.Subject
	}
	body := req.Body
	if body == "" {
		body = existing.Body
	}
	// 规则主题防邮件头注入:剥离 CR/LF 并限制长度
	subject = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(subject, "\r", ""), "\n", ""))
	if len(subject) > 200 {
		subject = subject[:200]
	}
	start, end := parseRuleTimes(req)
	if start == nil {
		start = existing.StartAt
	}
	if end == nil {
		end = existing.EndAt
	}
	rule, err := s.store.UpdateAutoRule(r.Context(), uid, uid, id, &store.AutoRule{
		Kind: kind, Enabled: enabled, Target: target, Subject: subject, Body: body, StartAt: start, EndAt: end,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "更新自动规则失败")
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

// handleDeleteAutoRule 软删除自动规则。
func (s *Server) handleDeleteAutoRule(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的规则 ID")
		return
	}
	if err := s.store.DeleteAutoRule(r.Context(), currentUserID(r), currentUserID(r), id); err != nil {
		writeErr(w, http.StatusNotFound, "规则不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}
