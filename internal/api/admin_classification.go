package api

import (
	"net/http"
	"strconv"

	"github.com/mawtemail/mawtemail/internal/store"
)

// handleAdminListClassificationRules 返回邮件分类规则列表;可按 ?category= 过滤。
func (s *Server) handleAdminListClassificationRules(w http.ResponseWriter, r *http.Request) {
	category := r.URL.Query().Get("category")
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	rules, total, err := s.store.ListClassificationRulesPaged(r.Context(), category, page, size)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询分类规则失败")
		return
	}
	if rules == nil {
		rules = []store.ClassificationRule{}
	}
	writePaged(w, rules, total)
}

// handleAdminCreateClassificationRule 新增邮件分类规则。
func (s *Server) handleAdminCreateClassificationRule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Category   string `json:"category"`
		MatchField string `json:"match_field"`
		Keyword    string `json:"keyword"`
		IsEnabled  *bool  `json:"is_enabled"`
		SortOrder  int    `json:"sort_order"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	if req.Category == "" || req.MatchField == "" || req.Keyword == "" {
		writeErr(w, http.StatusBadRequest, "请填写分类、匹配字段和关键词")
		return
	}
	// 验证分类值白名单
	switch req.Category {
	case "subscription", "ads", "spam":
	default:
		writeErr(w, http.StatusBadRequest, "无效的分类类型")
		return
	}
	// 验证匹配字段白名单
	switch req.MatchField {
	case "from_address", "subject", "body", "header":
	default:
		writeErr(w, http.StatusBadRequest, "无效的匹配字段")
		return
	}
	enabled := true
	if req.IsEnabled != nil {
		enabled = *req.IsEnabled
	}
	rule, err := s.store.CreateClassificationRule(r.Context(), currentUserID(r),
		req.Category, req.MatchField, req.Keyword, enabled, req.SortOrder)
	if err == store.ErrConflict {
		writeErr(w, http.StatusConflict, "该分类下已存在相同的匹配关键词")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建分类规则失败")
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

// handleAdminUpdateClassificationRule 更新邮件分类规则(部分更新)。
func (s *Server) handleAdminUpdateClassificationRule(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的规则 ID")
		return
	}
	// 先检查规则是否存在
	if _, err := s.store.GetClassificationRule(r.Context(), id); err != nil {
		writeErr(w, http.StatusNotFound, "规则不存在")
		return
	}
	var req struct {
		Category   *string `json:"category"`
		MatchField *string `json:"match_field"`
		Keyword    *string `json:"keyword"`
		IsEnabled  *bool   `json:"is_enabled"`
		SortOrder  *int    `json:"sort_order"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	patch := map[string]any{}
	if req.Category != nil {
		switch *req.Category {
		case "subscription", "ads", "spam":
			patch["category"] = *req.Category
		default:
			writeErr(w, http.StatusBadRequest, "无效的分类类型")
			return
		}
	}
	if req.MatchField != nil {
		switch *req.MatchField {
		case "from_address", "subject", "body", "header":
			patch["match_field"] = *req.MatchField
		default:
			writeErr(w, http.StatusBadRequest, "无效的匹配字段")
			return
		}
	}
	if req.Keyword != nil {
		if *req.Keyword == "" {
			writeErr(w, http.StatusBadRequest, "关键词不能为空")
			return
		}
		patch["keyword"] = *req.Keyword
	}
	if req.IsEnabled != nil {
		patch["is_enabled"] = *req.IsEnabled
	}
	if req.SortOrder != nil {
		patch["sort_order"] = *req.SortOrder
	}
	if len(patch) == 0 {
		writeErr(w, http.StatusBadRequest, "未提供更新字段")
		return
	}
	if err := s.store.UpdateClassificationRule(r.Context(), currentUserID(r), id, patch); err != nil {
		if err == store.ErrConflict {
			writeErr(w, http.StatusConflict, "该分类下已存在相同的匹配关键词")
			return
		}
		if err == store.ErrNotFound {
			writeErr(w, http.StatusNotFound, "规则不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "更新分类规则失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}

// handleAdminDeleteClassificationRule 软删除邮件分类规则。
func (s *Server) handleAdminDeleteClassificationRule(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的规则 ID")
		return
	}
	if err := s.store.DeleteClassificationRule(r.Context(), currentUserID(r), id); err != nil {
		if err == store.ErrNotFound {
			writeErr(w, http.StatusNotFound, "规则不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "删除分类规则失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}
