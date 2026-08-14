package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/mawtemail/mawtemail/internal/store"
)

// handleListTracking 返回当前发件人所有开启追踪的邮件列表(按收件人展开)。
// 支持筛选:status=all|read|unread、important=1、search=主题/收件人模糊匹配。
func (s *Server) handleListTracking(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	size, _ := strconv.Atoi(q.Get("size"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 50
	}

	filter := store.TrackingListFilter{
		Status:    q.Get("status"),
		Important: q.Get("important") == "1",
		Search:    q.Get("search"),
	}
	if filter.Status != "read" && filter.Status != "unread" {
		filter.Status = "all"
	}

	ctx := r.Context()
	uid := currentUserID(r)

	total, readTotal, unreadTotal, err := s.store.CountTrackingMails(ctx, uid, filter)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询追踪统计失败")
		return
	}

	items, listTotal, err := s.store.ListTrackingMails(ctx, uid, filter, page, size)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询追踪记录失败")
		return
	}
	if items == nil {
		items = []store.TrackingMail{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items":        items,
		"total":        total,
		"list_total":   listTotal,
		"read_total":   readTotal,
		"unread_total": unreadTotal,
	})
}

// 1x1 透明 GIF(43 字节),邮件追踪像素响应体。
var trackPixel = []byte{
	0x47, 0x49, 0x46, 0x38, 0x39, 0x61, 0x01, 0x00, 0x01, 0x00, 0x80, 0x00, 0x00,
	0x00, 0x00, 0x00, 0xff, 0xff, 0xff, 0x21, 0xf9, 0x04, 0x01, 0x00, 0x00,
	0x00, 0x00, 0x2c, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00,
	0x02, 0x02, 0x44, 0x01, 0x00, 0x3b,
}

// handleTrackPixel 无鉴权追踪像素端点:返回 1x1 透明 GIF 并幂等标记已读。
// 令牌为随机生成(不可枚举),仅用于收件人加载正文时触发;不暴露任何用户信息。
// 按 IP 限流,防脚本反复请求刷数据库。
func (s *Server) handleTrackPixel(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if ip == "" {
		ip = "unknown"
	}
	if !s.pixelLim.allow(ip, time.Now()) {
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	if token := r.PathValue("token"); token != "" {
		if err := s.store.MarkTrackingRead(r.Context(), token); err != nil {
			s.logger.Warn("标记邮件追踪已读失败", "error", err)
		}
	}
	w.Header().Set("Content-Type", "image/gif")
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	_, _ = w.Write(trackPixel)
}

// handleMailTracking 返回某封已发送邮件的追踪状态(按收件人:是否已读/首次已读时间)。
func (s *Server) handleMailTracking(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件 ID")
		return
	}
	c := claimsFrom(r)
	m, err := s.store.GetMail(r.Context(), c.UserID, id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "邮件不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询邮件失败")
		return
	}
	items, err := s.store.ListMailTracking(r.Context(), c.UserID, m.MessageID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询追踪状态失败")
		return
	}
	if items == nil {
		items = []store.MailTracking{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
