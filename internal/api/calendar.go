package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/store"
)

// calendarEventRequest 是日历事件请求体(start_at/end_at 为 RFC3339 或本地时间)。
type calendarEventRequest struct {
	Title         string `json:"title"`
	Description   string `json:"description"`
	StartAt       string `json:"start_at"`
	EndAt         string `json:"end_at"`
	AllDay        bool   `json:"all_day"`
	RemindMinutes int    `json:"remind_minutes"` // 提前提醒分钟数(0=不提醒)
}

// parseEventTime 解析请求体中的时间字段(RFC3339 / "2006-01-02T15:04")。
func parseEventTime(v string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, v, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errBadTime
}

var errBadTime = &badTimeError{}

type badTimeError struct{}

func (*badTimeError) Error() string { return "无效的时间格式" }

// sanitizeCalendarField 清洗日历文本字段:剥离 CR/LF(防 ICS 注入)并限制长度。
func sanitizeCalendarField(v string, maxLen int) string {
	v = strings.ReplaceAll(strings.ReplaceAll(v, "\r", " "), "\n", " ")
	if len(v) > maxLen {
		v = v[:maxLen]
	}
	return v
}

// handleListCalendarEvents 返回时间区间内的日历事件(?from=&to=)。
func (s *Server) handleListCalendarEvents(w http.ResponseWriter, r *http.Request) {
	from, err := parseEventTime(r.URL.Query().Get("from"))
	if err != nil {
		from = time.Now().AddDate(0, -1, 0)
	}
	to, err := parseEventTime(r.URL.Query().Get("to"))
	if err != nil {
		to = time.Now().AddDate(0, 1, 0)
	}
	items, err := s.store.ListCalendarEvents(r.Context(), currentUserID(r), from, to)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询日历失败")
		return
	}
	writeItems(w, items)
}

// handleCreateCalendarEvent 创建日历事件。
func (s *Server) handleCreateCalendarEvent(w http.ResponseWriter, r *http.Request) {
	var req calendarEventRequest
	if err := decodeJSON(r, &req); err != nil || req.Title == "" {
		writeErr(w, http.StatusBadRequest, "请提供事件标题")
		return
	}
	start, err := parseEventTime(req.StartAt)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的开始时间")
		return
	}
	end, err := parseEventTime(req.EndAt)
	if err != nil || !end.After(start) {
		writeErr(w, http.StatusBadRequest, "无效的结束时间(需晚于开始时间)")
		return
	}
	e, err := s.store.CreateCalendarEvent(r.Context(), currentUserID(r), &store.CalendarEvent{
		UserID:        currentUserID(r),
		Title:         sanitizeCalendarField(req.Title, 200),
		Description:   sanitizeCalendarField(req.Description, 2000),
		StartAt:       start,
		EndAt:         end,
		AllDay:        req.AllDay,
		RemindMinutes: clampRemind(req.RemindMinutes),
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建事件失败")
		return
	}
	writeJSON(w, http.StatusOK, e)
}

// handleUpdateCalendarEvent 更新日历事件。
func (s *Server) handleUpdateCalendarEvent(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的事件 ID")
		return
	}
	var req calendarEventRequest
	if err := decodeJSON(r, &req); err != nil || req.Title == "" {
		writeErr(w, http.StatusBadRequest, "请提供事件标题")
		return
	}
	start, err := parseEventTime(req.StartAt)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的开始时间")
		return
	}
	end, err := parseEventTime(req.EndAt)
	if err != nil || !end.After(start) {
		writeErr(w, http.StatusBadRequest, "无效的结束时间(需晚于开始时间)")
		return
	}
	e, err := s.store.UpdateCalendarEvent(r.Context(), currentUserID(r), currentUserID(r), id, &store.CalendarEvent{
		Title:         sanitizeCalendarField(req.Title, 200),
		Description:   sanitizeCalendarField(req.Description, 2000),
		StartAt:       start,
		EndAt:         end,
		AllDay:        req.AllDay,
		RemindMinutes: clampRemind(req.RemindMinutes),
	})
	if err == store.ErrNotFound {
		writeErr(w, http.StatusNotFound, "事件不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "更新事件失败")
		return
	}
	writeJSON(w, http.StatusOK, e)
}

// handleDeleteCalendarEvent 删除日历事件。
func (s *Server) handleDeleteCalendarEvent(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的事件 ID")
		return
	}
	if err := s.store.DeleteCalendarEvent(r.Context(), currentUserID(r), currentUserID(r), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "删除事件失败")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// clampRemind 限制提醒提前量:0-7 天(分钟)。
func clampRemind(minutes int) int {
	if minutes < 0 {
		return 0
	}
	if minutes > 7*24*60 {
		return 7 * 24 * 60
	}
	return minutes
}
