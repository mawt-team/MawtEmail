package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/mawtemail/mawtemail/internal/auth"
	"github.com/mawtemail/mawtemail/internal/domain"
)

// 注册审核:待审核用户列表 / 批准 / 拒绝(开启注册审核后新用户待管理员批准)。
// 对标网易邮箱注册审核;批准激活账号可登录,拒绝软删允许同名重建。

// handleAdminListPendingUsers 返回全部待审核注册用户(管理端审核列表)。
func (s *Server) handleAdminListPendingUsers(w http.ResponseWriter, r *http.Request) {
	us, err := s.store.ListPendingUsers(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询待审核用户失败")
		return
	}
	p := permsFrom(r)
	if !p.Global(auth.PermUsersRead) {
		filtered := us[:0]
		for _, u := range us {
			if p.ForDomain(auth.PermUsersRead, u.DomainID) {
				filtered = append(filtered, u)
			}
		}
		us = filtered
	}
	writeList(w, us)
}

// handleAdminApproveUser 批准待审核用户:激活账号(可登录),并补发欢迎信。
func (s *Server) handleAdminApproveUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的用户 ID")
		return
	}
	u, err := s.store.GetUserByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "用户不存在")
		return
	}
	if !s.requireDomainAccess(w, r, auth.PermUsersLifecycle, u.DomainID) {
		return
	}
	if err := s.store.ApproveUser(r.Context(), currentUserID(r), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "批准失败,该用户可能已不在待审核状态")
		return
	}
	// 审核通过:补发欢迎信(尽力而为,不阻塞)
	if d, err := s.store.GetDomainByID(r.Context(), u.DomainID); err == nil {
		s.sendNotifyMail(r.Context(), u.LocalPart+"@"+d.Name, domain.NotifyWelcome, "zh", map[string]string{
			"login_url": strings.TrimRight(s.cfg.Server.PublicURL, "/") + "/login",
		})
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleAdminRejectUser 拒绝待审核用户:软删除,允许同名重建。
func (s *Server) handleAdminRejectUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的用户 ID")
		return
	}
	u, err := s.store.GetUserByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "用户不存在")
		return
	}
	if !s.requireDomainAccess(w, r, auth.PermUsersLifecycle, u.DomainID) {
		return
	}
	if err := s.store.RejectUser(r.Context(), currentUserID(r), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "拒绝失败,该用户可能已不在待审核状态")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
