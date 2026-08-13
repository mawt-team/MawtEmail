package api

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/mawtemail/mawtemail/internal/store"
)

// handleListContactGroups 返回用户的联系人组。
func (s *Server) handleListContactGroups(w http.ResponseWriter, r *http.Request) {
	gs, err := s.store.ListContactGroups(r.Context(), currentUserID(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询分组失败")
		return
	}
	writeList(w, gs)
}

// handleCreateContactGroup 创建联系人组(邮件群)。账户级上限检查。
func (s *Server) handleCreateContactGroup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Name == "" {
		writeErr(w, http.StatusBadRequest, "请提供分组名称")
		return
	}
	// 账户级上限检查
	if u := s.currentUser(r); u != nil {
		if max := limitValueInt(u.MaxContactGroups, 0); max > 0 {
			cnt, _ := s.store.CountContactGroupsByUser(r.Context(), currentUserID(r))
			if cnt >= max {
				writeErr(w, http.StatusBadRequest,
					fmt.Sprintf("联系人群组已达上限 %d 个", max))
				return
			}
		}
	}
	g, err := s.store.CreateContactGroup(r.Context(), currentUserID(r), currentUserID(r), req.Name)
	if err == store.ErrConflict {
		writeErr(w, http.StatusConflict, "分组已存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建分组失败")
		return
	}
	writeJSON(w, http.StatusOK, g)
}

// handleRenameContactGroup 重命名分组。
func (s *Server) handleRenameContactGroup(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的分组 ID")
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Name == "" {
		writeErr(w, http.StatusBadRequest, "请提供分组名称")
		return
	}
	if err := s.store.RenameContactGroup(r.Context(), currentUserID(r), currentUserID(r), id, req.Name); err != nil {
		writeErr(w, http.StatusInternalServerError, "重命名失败")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleDeleteContactGroup 删除分组(级联移出成员)。
func (s *Server) handleDeleteContactGroup(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的分组 ID")
		return
	}
	if err := s.store.DeleteContactGroup(r.Context(), currentUserID(r), currentUserID(r), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "删除分组失败")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleListGroupMembers 返回分组成员(收件人面板展开用)。
func (s *Server) handleListGroupMembers(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的分组 ID")
		return
	}
	ms, err := s.store.ListGroupMembers(r.Context(), currentUserID(r), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询分组成员失败")
		return
	}
	writeList(w, ms)
}

// handleAddGroupMember 把联系人加入分组。
func (s *Server) handleAddGroupMember(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的分组 ID")
		return
	}
	var req struct {
		ContactID int64 `json:"contact_id"`
	}
	if err := decodeJSON(r, &req); err != nil || req.ContactID <= 0 {
		writeErr(w, http.StatusBadRequest, "无效的联系人 ID")
		return
	}
	if err := s.store.AddContactToGroup(r.Context(), currentUserID(r), currentUserID(r), id, req.ContactID); err != nil {
		writeErr(w, http.StatusInternalServerError, "加入分组失败")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleRemoveGroupMember 把联系人移出分组。
func (s *Server) handleRemoveGroupMember(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的分组 ID")
		return
	}
	contactID, err := strconv.ParseInt(r.PathValue("contactId"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的联系人 ID")
		return
	}
	if err := s.store.RemoveContactFromGroup(r.Context(), currentUserID(r), currentUserID(r), id, contactID); err != nil {
		writeErr(w, http.StatusInternalServerError, "移出分组失败")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
