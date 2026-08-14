package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/events"
	"github.com/mawtemail/mawtemail/internal/store"
)

// ---- 管理端:通知公告维护(读 system.read,写 system.write) ----

// validAnnouncementType 校验公告类型。
func validAnnouncementType(t string) bool {
	return t == "notice" || t == "announcement" || t == "maintenance"
}

// validAnnouncementScope 校验可见范围。
func validAnnouncementScope(s string) bool {
	return s == "all" || s == "specific"
}

// handleAdminListAnnouncements 返回全部公告(含禁用/过期,管理端用)。
func (s *Server) handleAdminListAnnouncements(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	list, total, err := s.store.ListAnnouncementsPaged(r.Context(), page, size)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询公告失败")
		return
	}
	writePaged(w, list, total)
}

// announcementRequest 是创建/更新公告的请求体。
type announcementRequest struct {
	Title         string     `json:"title"`
	Content       string     `json:"content"`
	Type          string     `json:"type"`
	IsPinned      bool       `json:"is_pinned"`
	Scope         string     `json:"scope"`
	TargetUserIDs []int64    `json:"target_user_ids"`
	PublishAt     *time.Time `json:"publish_at"`
	ExpireAt      *time.Time `json:"expire_at"`
	IsEnabled     *bool      `json:"is_enabled"` // 指针:未传时默认 true
}

// toAnnouncement 把请求体转为 store.Announcement(已校验与填充默认值)。
func (req *announcementRequest) toAnnouncement() *store.Announcement {
	a := &store.Announcement{
		Title:         strings.TrimSpace(req.Title),
		Content:       req.Content,
		Type:          req.Type,
		IsPinned:      req.IsPinned,
		Scope:         req.Scope,
		TargetUserIDs: req.TargetUserIDs,
		PublishAt:     req.PublishAt,
		ExpireAt:      req.ExpireAt,
		IsEnabled:     true,
	}
	if !validAnnouncementType(a.Type) {
		a.Type = "notice"
	}
	if !validAnnouncementScope(a.Scope) {
		a.Scope = "all"
	}
	if req.IsEnabled != nil {
		a.IsEnabled = *req.IsEnabled
	}
	return a
}

// handleAdminCreateAnnouncement 创建公告。
func (s *Server) handleAdminCreateAnnouncement(w http.ResponseWriter, r *http.Request) {
	var req announcementRequest
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Title) == "" {
		writeErr(w, http.StatusBadRequest, "请提供公告标题")
		return
	}
	a := req.toAnnouncement()
	if a.Scope == "specific" && len(a.TargetUserIDs) == 0 {
		writeErr(w, http.StatusBadRequest, "指定用户范围需要至少一个目标用户")
		return
	}
	created, err := s.store.CreateAnnouncement(r.Context(), currentUserID(r), a)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建公告失败")
		return
	}
	// 立即生效的公告推送给全部在线用户(SSE 收到后刷新公告列表)
	s.broadcastAnnouncement(a.Title)
	writeJSON(w, http.StatusOK, created)
}

// broadcastAnnouncement 公告发布/更新时向全部在线订阅者广播刷新事件(幂等,失败静默)。
func (s *Server) broadcastAnnouncement(title string) {
	if s.bus == nil {
		return
	}
	s.bus.Broadcast(events.Event{Type: events.TypeAnnouncement, Title: title})
}

// handleAdminUpdateAnnouncement 更新公告(全字段)。
func (s *Server) handleAdminUpdateAnnouncement(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的公告 ID")
		return
	}
	var req announcementRequest
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Title) == "" {
		writeErr(w, http.StatusBadRequest, "请提供公告标题")
		return
	}
	a := req.toAnnouncement()
	if a.Scope == "specific" && len(a.TargetUserIDs) == 0 {
		writeErr(w, http.StatusBadRequest, "指定用户范围需要至少一个目标用户")
		return
	}
	err = s.store.UpdateAnnouncement(r.Context(), currentUserID(r), id, a)
	if err == store.ErrNotFound {
		writeErr(w, http.StatusNotFound, "公告不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "更新公告失败")
		return
	}
	// 更新后广播,在线用户刷新公告列表
	s.broadcastAnnouncement(a.Title)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleAdminDeleteAnnouncement 软删除公告。
func (s *Server) handleAdminDeleteAnnouncement(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的公告 ID")
		return
	}
	err = s.store.DeleteAnnouncement(r.Context(), currentUserID(r), id)
	if err == store.ErrNotFound {
		writeErr(w, http.StatusNotFound, "公告不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "删除公告失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// handleAdminSearchUsers 按关键字搜索用户(邮箱模糊匹配),指定用户选择器用。
func (s *Server) handleAdminSearchUsers(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeList(w, []store.UserBrief{})
		return
	}
	list, err := s.store.SearchUsersForAnnouncement(r.Context(), q, 20)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "搜索用户失败")
		return
	}
	writeList(w, list)
}

// ---- 客户端:公告列表与已读 ----

// handleListAnnouncements 返回当前用户可见的启用+有效期内公告(含 is_read 标记)。
func (s *Server) handleListAnnouncements(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListVisibleAnnouncements(r.Context(), currentUserID(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询公告失败")
		return
	}
	writeList(w, list)
}

// handleMarkAnnouncementRead 标记公告已读(幂等)。
func (s *Server) handleMarkAnnouncementRead(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的公告 ID")
		return
	}
	if err := s.store.MarkAnnouncementRead(r.Context(), currentUserID(r), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "标记已读失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleDeleteAnnouncementForUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的公告 ID")
		return
	}
	if err := s.store.DeleteAnnouncementForUser(r.Context(), currentUserID(r), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "删除公告失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}
