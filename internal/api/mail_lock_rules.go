package api

import (
	"net/http"
	"strings"

	"github.com/mawtemail/mawtemail/internal/domain"
)

// mailLockRuleRequest 创建/更新加锁规则的请求体。
type mailLockRuleRequest struct {
	MatchType  string `json:"match_type"`  // sender(发件人地址)/subject(主题关键词)/label(标签 ID)
	MatchValue string `json:"match_value"` // 匹配值
}

// handleListMailLockRules 返回当前用户的敏感邮件加锁规则。
func (s *Server) handleListMailLockRules(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	rules, err := s.store.ListMailLockRules(r.Context(), uid)
	if err != nil {
		s.logger.Warn("列出加锁规则失败", "error", err, "user", uid)
		writeErr(w, http.StatusInternalServerError, "获取失败")
		return
	}
	writeItems(w, rules)
}

// handleCreateMailLockRule 创建加锁规则。
func (s *Server) handleCreateMailLockRule(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	var req mailLockRuleRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	req.MatchType = strings.TrimSpace(req.MatchType)
	req.MatchValue = strings.TrimSpace(req.MatchValue)
	if req.MatchType != "sender" && req.MatchType != "subject" && req.MatchType != "label" {
		writeErr(w, http.StatusBadRequest, "匹配类型无效")
		return
	}
	if req.MatchValue == "" || len(req.MatchValue) > 256 {
		writeErr(w, http.StatusBadRequest, "匹配值不能为空且不超过 256 字符")
		return
	}
	rule := &domain.MailLockRule{UserID: uid, MatchType: req.MatchType, MatchValue: req.MatchValue}
	rule, err := s.store.CreateMailLockRule(r.Context(), uid, rule)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建失败")
		return
	}
	writeJSON(w, http.StatusCreated, rule)
}

// handleDeleteMailLockRule 删除加锁规则。
func (s *Server) handleDeleteMailLockRule(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的 ID")
		return
	}
	if err := s.store.DeleteMailLockRule(r.Context(), uid, uid, id); err != nil {
		writeErr(w, http.StatusNotFound, "规则不存在")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleCheckMailLock 检查邮件是否命中加锁规则(读信前校验)。
// Query: value=邮件实际值(发件人地址/主题/标签 ID),服务端按规则类型匹配
// (sender 忽略大小写精确、subject 忽略大小写子串、label 精确)。
func (s *Server) handleCheckMailLock(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	value := strings.TrimSpace(r.URL.Query().Get("value"))
	if value == "" {
		writeErr(w, http.StatusBadRequest, "缺少 value")
		return
	}
	hit, err := s.store.CheckMailLockRules(r.Context(), uid, value)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "检查失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"locked": hit})
}
