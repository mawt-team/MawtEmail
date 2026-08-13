package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/mawtemail/mawtemail/internal/store"
)

// templateRequest 是写信模板请求体。
type templateRequest struct {
	AccountKey string `json:"account_key"` // "local" 或 "ext:{id}"
	Name       string `json:"name"`
	Subject    string `json:"subject"`
	Body       string `json:"body"`
	HTML       string `json:"html"`
}

// handleListTemplates 返回指定账号下的写信模板。
func (s *Server) handleListTemplates(w http.ResponseWriter, r *http.Request) {
	accountID := accountIDFromKey(accountKeyFromRequest(r))
	items, err := s.store.ListTemplates(r.Context(), currentUserID(r), accountID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询模板失败")
		return
	}
	writeList(w, items)
}

// handleCreateTemplate 保存当前邮件为模板。账户级上限检查。
func (s *Server) handleCreateTemplate(w http.ResponseWriter, r *http.Request) {
	var req templateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len(req.Name) > 64 {
		writeErr(w, http.StatusBadRequest, "模板名长度 1-64")
		return
	}
	// 账户级上限检查
	if u := s.currentUser(r); u != nil {
		if max := limitValueInt(u.MaxMailTemplates, 0); max > 0 {
			accountID := accountIDFromKey(req.AccountKey)
			cnt, _ := s.store.CountTemplatesByUser(r.Context(), currentUserID(r), accountID)
			if cnt >= max {
				writeErr(w, http.StatusBadRequest,
					fmt.Sprintf("邮件模板已达上限 %d 个", max))
				return
			}
		}
	}
	t, err := s.store.CreateTemplate(r.Context(), currentUserID(r), currentUserID(r), &store.MailTemplate{
		AccountID: accountIDFromKey(req.AccountKey),
		Name:      req.Name, Subject: req.Subject, Body: req.Body, HTML: req.HTML,
	})
	if errors.Is(err, store.ErrConflict) {
		writeErr(w, http.StatusConflict, "同名模板已存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "保存模板失败")
		return
	}
	writeJSON(w, http.StatusOK, t)
}

// handleUpdateTemplate 更新模板。
func (s *Server) handleUpdateTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的模板 ID")
		return
	}
	var req templateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len(req.Name) > 64 {
		writeErr(w, http.StatusBadRequest, "模板名长度 1-64")
		return
	}
	if err := s.store.UpdateTemplate(r.Context(), currentUserID(r), currentUserID(r), id, &store.MailTemplate{
		AccountID: accountIDFromKey(req.AccountKey),
		Name:      req.Name, Subject: req.Subject, Body: req.Body, HTML: req.HTML,
	}); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "模板不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "更新模板失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}

// handleDeleteTemplate 删除模板。
func (s *Server) handleDeleteTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的模板 ID")
		return
	}
	if err := s.store.DeleteTemplate(r.Context(), currentUserID(r), currentUserID(r), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "模板不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "删除模板失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}
