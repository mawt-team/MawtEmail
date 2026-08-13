package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/store"
)

// handleListCalendarShares 返回当前用户收到的日历共享(属主列表)与共享出去的日历。
func (s *Server) handleListCalendarShares(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	received, err := s.store.ListCalendarSharesFor(r.Context(), uid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询共享日历失败")
		return
	}
	shared, err := s.store.ListCalendarSharesBy(r.Context(), uid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询共享日历失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"received": received,
		"shared":   shared,
	})
}

// handleCreateCalendarShare 把个人日历共享给其他用户(按邮箱)。
func (s *Server) handleCreateCalendarShare(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
		Perm  string `json:"perm"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	req.Email = strings.TrimSpace(req.Email)
	if req.Email == "" {
		writeErr(w, http.StatusBadRequest, "请提供被共享用户的邮箱")
		return
	}
	if req.Perm != "write" {
		req.Perm = "read"
	}
	err := s.store.CreateCalendarShare(r.Context(), currentUserID(r), currentUserID(r), req.Email, req.Perm)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "用户不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"shared": true})
}

// handleDeleteCalendarShare 取消共享:owner 为属主 id(用户视角),shareeEmail 为被共享人邮箱。
func (s *Server) handleDeleteCalendarShare(w http.ResponseWriter, r *http.Request) {
	ownerID, err := strconv.ParseInt(r.PathValue("owner"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的属主 ID")
		return
	}
	uid := currentUserID(r)
	// 两种删除视角:属主删除(shareeEmail 指定)或被共享人删除(owner 为自己的属主)
	shareeEmail := strings.TrimSpace(r.URL.Query().Get("sharee"))
	if shareeEmail != "" {
		// 属主视角:按被共享人邮箱删除
		u, _, err := s.store.GetUserByEmail(r.Context(), shareeEmail)
		if err != nil {
			writeErr(w, http.StatusNotFound, "用户不存在")
			return
		}
		if err := s.store.DeleteCalendarShare(r.Context(), uid, uid, u.ID); err != nil {
			writeErr(w, http.StatusNotFound, "共享关系不存在")
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
		return
	}
	// 被共享人视角:删除 owner 共享给我的日历
	if err := s.store.DeleteCalendarShare(r.Context(), uid, ownerID, uid); err != nil {
		writeErr(w, http.StatusNotFound, "共享关系不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// handleListSharedCalendarEvents 返回共享给我的日历事件(只读,合并展示)。
func (s *Server) handleListSharedCalendarEvents(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	shares, err := s.store.ListCalendarSharesFor(r.Context(), uid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询共享日历失败")
		return
	}
	now := time.Now()
	from := now.AddDate(0, -1, 0) // 前后各一个月窗口
	to := now.AddDate(0, 1, 0)
	type sharedEvent struct {
		OwnerID   int64  `json:"owner_id"`
		OwnerName string `json:"owner_name"`
		store.CalendarEvent
	}
	out := []sharedEvent{}
	for _, sh := range shares {
		evs, err := s.store.ListCalendarEvents(r.Context(), sh.OwnerID, from, to)
		if err != nil {
			continue
		}
		for _, e := range evs {
			out = append(out, sharedEvent{OwnerID: sh.OwnerID, OwnerName: sh.OwnerName, CalendarEvent: e})
		}
	}
	writeList(w, out)
}

// handleExportCalendarICS 导出个人日历为 ICS(订阅/迁移用,JWT 认证)。
func (s *Server) handleExportCalendarICS(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	now := time.Now()
	evs, err := s.store.ListCalendarEvents(r.Context(), uid, now.AddDate(0, -1, 0), now.AddDate(1, 0, 0))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询日历失败")
		return
	}
	u, domainName, err := s.store.GetUserByEmail(r.Context(), emailFromClaims(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询用户失败")
		return
	}
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//MawtEmail//Calendar//CN\r\n")
	for _, e := range evs {
		b.WriteString("BEGIN:VEVENT\r\n")
		b.WriteString("UID:" + strconv.FormatInt(e.ID, 10) + "@" + domainName + "\r\n")
		if e.Title != "" {
			b.WriteString("SUMMARY:" + icsEscape(e.Title) + "\r\n")
		}
		if e.Description != "" {
			b.WriteString("DESCRIPTION:" + icsEscape(e.Description) + "\r\n")
		}
		b.WriteString("DTSTART:" + e.StartAt.UTC().Format("20060102T150405Z") + "\r\n")
		if !e.EndAt.IsZero() {
			b.WriteString("DTEND:" + e.EndAt.UTC().Format("20060102T150405Z") + "\r\n")
		}
		b.WriteString("END:VEVENT\r\n")
	}
	b.WriteString("END:VCALENDAR\r\n")
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+u.LocalPart+`.ics"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}

// icsEscape 转义 ICS 文本字段(逗号/分号/反斜杠/换行)。
func icsEscape(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, ";", "\\;")
	s = strings.ReplaceAll(s, ",", "\\,")
	s = strings.ReplaceAll(s, "\n", "\\n")
	return s
}
