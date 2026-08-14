package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/mawtemail/mawtemail/internal/store"
)

// handleListSessions 返回当前用户的活跃登录会话(标记当前设备)。
func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	items, err := s.store.ListSessions(r.Context(), uid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询会话失败")
		return
	}
	if s.geoipDB != nil {
		for i := range items {
			if items[i].Location == "" {
				items[i].Location = s.geoipDB.Lookup(items[i].IP)
			}
		}
	}
	// 标记当前会话:优先按 device_id 匹配,回退到 IP+UA
	ua := r.UserAgent()
	ip := s.clientIP(r)
	deviceID := r.Header.Get("X-Device-ID") // 前端在请求头中携带 device_id
	for i := range items {
		if deviceID != "" && items[i].DeviceID == deviceID {
			items[i].IsCurrent = true
			break
		}
	}
	// 如果 device_id 未匹配到(前端未传或非 Web),回退 IP+UA
	if !anyCurrent(items) {
		for i := range items {
			if items[i].UserAgent == ua && items[i].IP == ip {
				items[i].IsCurrent = true
				break
			}
		}
	}
	writeItems(w, items)
}

// anyCurrent 检查会话列表中是否已有 is_current 标记。
func anyCurrent(items []store.UserSession) bool {
	for _, it := range items {
		if it.IsCurrent {
			return true
		}
	}
	return false
}

// handleRevokeSession 撤销一条会话(远程登出);不能撤销当前请求自身。
func (s *Server) handleRevokeSession(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的会话 ID")
		return
	}
	uid := currentUserID(r)
	items, err := s.store.ListSessions(r.Context(), uid)
	if err == nil {
		for _, it := range items {
			if it.ID == id && it.UserAgent == r.UserAgent() && it.IP == s.clientIP(r) {
				writeErr(w, http.StatusBadRequest, "不能撤销当前登录会话")
				return
			}
		}
	}
	if err := s.store.RevokeSession(r.Context(), uid, uid, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "会话不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "撤销会话失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"revoked": true})
}
