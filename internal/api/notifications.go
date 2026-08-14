package api

import (
	"net/http"
	"strconv"

	"github.com/mawtemail/mawtemail/internal/store"
)

func (s *Server) handleListUserNotifications(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListUserNotifications(r.Context(), currentUserID(r), 50)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询通知失败")
		return
	}
	writeList(w, items)
}

func (s *Server) handleMarkUserNotificationRead(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的通知 ID")
		return
	}
	if err := s.store.MarkUserNotificationRead(r.Context(), currentUserID(r), currentUserID(r), id); err != nil {
		if err == store.ErrNotFound {
			writeErr(w, http.StatusNotFound, "通知不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "标记通知失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"read": true})
}

func (s *Server) handleDeleteUserNotification(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的通知 ID")
		return
	}
	if err := s.store.DeleteUserNotification(r.Context(), currentUserID(r), currentUserID(r), id); err != nil {
		if err == store.ErrNotFound {
			writeErr(w, http.StatusNotFound, "通知不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "删除通知失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}
