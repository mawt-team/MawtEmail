package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/auth"
	"github.com/mawtemail/mawtemail/internal/store"
)

// handleEvents 以 Server-Sent Events 向已认证用户推送实时事件(如新邮件)。
// 前端用 fetch 流式连接(Authorization 头)或旧 EventSource(query token)均可。
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	if s.bus == nil {
		writeErr(w, http.StatusNotFound, "实时通知未启用")
		return
	}
	// 优先 Authorization 头(fetch 流式,令牌不进 URL/日志);
	// 兼容旧 EventSource 客户端(query token)
	token := ""
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		token = strings.TrimPrefix(h, "Bearer ")
	}
	if token == "" {
		token = r.URL.Query().Get("token")
	}
	claims, err := s.issuer.Verify(token)
	if err != nil || !auth.IsAccessToken(claims) {
		writeErr(w, http.StatusUnauthorized, "访问令牌无效")
		return
	}
	// 会话撤销校验(与普通 API 一致):远程登出/禁用账号后,旧访问令牌不得继续订阅实时事件
	valid, err := s.store.AccessSessionValid(r.Context(), claims.UserID, store.HashToken(claims.JTI))
	if err != nil || !valid {
		writeErr(w, http.StatusUnauthorized, "会话已失效,请重新登录")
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
