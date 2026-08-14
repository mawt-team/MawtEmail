package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/mawtemail/mawtemail/internal/auth"
	"github.com/mawtemail/mawtemail/internal/domain"
	"github.com/mawtemail/mawtemail/internal/store"
)

// handleAdminListLists 返回指定域下的全部邮件组。
func (s *Server) handleAdminListLists(w http.ResponseWriter, r *http.Request) {
	domainID, err := strconv.ParseInt(r.URL.Query().Get("domain_id"), 10, 64)
	if err != nil || domainID <= 0 {
		writeErr(w, http.StatusBadRequest, "缺少有效的 domain_id")
		return
	}
	if !s.requireDomainAccess(w, r, auth.PermListsRead, domainID) {
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	ls, total, err := s.store.ListMailListsByDomainPaged(r.Context(), domainID, page, size)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询邮件组失败")
		return
	}
	writePaged(w, ls, total)
}

// handleAdminCreateList 创建邮件组。
func (s *Server) handleAdminCreateList(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DomainID int64  `json:"domain_id"`
		Address  string `json:"address"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Address == "" {
		writeErr(w, http.StatusBadRequest, "请提供邮件组地址")
		return
	}
	if !s.requireDomainAccess(w, r, auth.PermListsWrite, req.DomainID) {
		return
	}
	if err := domain.ValidateAddress(req.Address); err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件组地址")
		return
	}
	l, err := s.store.CreateMailList(r.Context(), currentUserID(r), &store.MailList{
		DomainID: req.DomainID,
		Address:  req.Address,
		IsActive: true,
	})
	if err == store.ErrConflict {
		writeErr(w, http.StatusConflict, "邮件组已存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建邮件组失败")
		return
	}
	writeJSON(w, http.StatusOK, l)
}

// handleAdminDeleteList 删除邮件组(级联删除成员)。
func (s *Server) handleAdminDeleteList(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件组 ID")
		return
	}
	l, err := s.store.GetMailListByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件组不存在")
		return
	}
	if !s.requireDomainAccess(w, r, auth.PermListsWrite, l.DomainID) {
		return
	}
	if err := s.store.DeleteMailList(r.Context(), currentUserID(r), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "删除邮件组失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// handleAdminListMembers 返回邮件组全部成员。
func (s *Server) handleAdminListMembers(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件组 ID")
		return
	}
	l, err := s.store.GetMailListByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件组不存在")
		return
	}
	if !s.requireDomainAccess(w, r, auth.PermListsRead, l.DomainID) {
		return
	}
	ms, err := s.store.ListListMembers(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询成员失败")
		return
	}
	writeList(w, ms)
}

// handleAdminAddMember 向邮件组添加成员。
func (s *Server) handleAdminAddMember(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件组 ID")
		return
	}
	l, err := s.store.GetMailListByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件组不存在")
		return
	}
	if !s.requireDomainAccess(w, r, auth.PermListsWrite, l.DomainID) {
		return
	}
	var req struct {
		Address string `json:"address"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Address == "" {
		writeErr(w, http.StatusBadRequest, "请提供成员地址")
		return
	}
	if err := domain.ValidateAddress(req.Address); err != nil {
		writeErr(w, http.StatusBadRequest, "无效的成员地址")
		return
	}
	if err := s.store.AddListMember(r.Context(), currentUserID(r), id, req.Address); err != nil {
		if errors.Is(err, store.ErrMailListMemberLimit) {
			writeErr(w, http.StatusConflict, "邮件群成员已达账户设置上限")
			return
		}
		writeErr(w, http.StatusInternalServerError, "添加成员失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"added": true})
}

// handleAdminDeleteMember 删除邮件组成员。
func (s *Server) handleAdminDeleteMember(w http.ResponseWriter, r *http.Request) {
	memberID, err := strconv.ParseInt(r.PathValue("memberId"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的成员 ID")
		return
	}
	m, err := s.store.GetListMemberByID(r.Context(), memberID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "成员不存在")
		return
	}
	l, err := s.store.GetMailListByID(r.Context(), m.ListID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件组不存在")
		return
	}
	if !s.requireDomainAccess(w, r, auth.PermListsWrite, l.DomainID) {
		return
	}
	if err := s.store.DeleteListMember(r.Context(), currentUserID(r), memberID); err != nil {
		writeErr(w, http.StatusInternalServerError, "删除成员失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// handleAdminListAudit 返回任意用户的登录审计记录(管理员)。
func (s *Server) handleAdminListAudit(w http.ResponseWriter, r *http.Request) {
	userID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的用户 ID")
		return
	}
	u, err := s.store.GetUserByID(r.Context(), userID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "用户不存在")
		return
	}
	if !s.requireDomainAccess(w, r, auth.PermUsersRead, u.DomainID) {
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	items, total, err := s.store.ListLoginAudit(r.Context(), userID, page, size)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询登录记录失败")
		return
	}
	writePaged(w, items, total)
}

// handleMyAudit 返回当前用户自己的登录审计记录。
func (s *Server) handleMyAudit(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	items, total, err := s.store.ListLoginAudit(r.Context(), currentUserID(r), page, size)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询登录记录失败")
		return
	}
	if s.geoipDB != nil {
		for i := range items {
			items[i].Location = s.geoipDB.Lookup(items[i].IP)
		}
	}
	writePaged(w, items, total)
}

// handleAdminListDMARCReports 分页返回接收的 DMARC 聚合报告(管理员)。
func (s *Server) handleAdminListDMARCReports(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	items, total, err := s.store.ListDMARCReports(r.Context(), page, size)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询 DMARC 报告失败")
		return
	}
	writePaged(w, items, total)
}
