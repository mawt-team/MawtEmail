package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/mawtemail/mawtemail/internal/auth"
)

// handleEvents 以 Server-Sent Events 向已认证用户推送实时事件(如新邮件)。
// 前端用 EventSource 连接,收到 new_mail 后刷新收件箱。
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	if s.bus == nil {
		writeErr(w, http.StatusNotFound, "实时通知未启用")
		return
	}
	// EventSource 无法携带请求头,改用 query token 认证
	token := r.URL.Query().Get("token")
	claims, err := s.issuer.Verify(token)
	if err != nil || !auth.IsAccessToken(claims) {
		writeErr(w, http.StatusUnauthorized, "访问令牌无效")
		return
	}
	uid := claims.UserID

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "不支持流式响应")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	ch := s.bus.Subscribe(uid)
	defer s.bus.Unsubscribe(uid, ch)

	// 心跳,防止代理/客户端超时断开
	heartbeat := time.NewTicker(30 * time.Second)
	defer heartbeat.Stop()

	// 连接建立即发一条确认事件,便于前端确认通道可用
	_, _ = w.Write([]byte("event: ready\ndata: {}\n\n"))
	flusher.Flush()

	for {
		select {
		case <-r.Context().Done():
			return
		case ev := <-ch:
			data, _ := json.Marshal(ev)
			_, _ = w.Write([]byte("event: " + ev.Type + "\ndata: " + string(data) + "\n\n"))
			flusher.Flush()
		case <-heartbeat.C:
			_, _ = w.Write([]byte(": ping\n\n"))
			flusher.Flush()
		}
	}
}
