package api

import (
	"net/http"
	"strconv"

	"github.com/mawtemail/mawtemail/internal/mailparse"
	"github.com/mawtemail/mawtemail/internal/smtp"
)

// handleSendReceipt 发送已读回执(RFC 3798 简化版):收件人阅读请求回执的邮件后,
// 系统代发一封回执给原发件人,携带 X-Mawt-Receipt 头供发件侧识别并标记。
func (s *Server) handleSendReceipt(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件 ID")
		return
	}
	uid := currentUserID(r)
	m, err := s.store.GetMail(r.Context(), uid, id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件不存在")
		return
	}
	if !m.ReceiptRequested {
		writeErr(w, http.StatusBadRequest, "该邮件未请求已读回执")
		return
	}
	from := claimsFrom(r).Email
	body := "已读回执: 您的邮件已送达并被阅读。\r\n\r\n" +
		"主题: " + m.Subject + "\r\n" +
		"发送时间: " + m.Date.Format("2006-01-02 15:04:05") + "\r\n" +
		"阅读者: " + from + "\r\n"
	data, err := mailparse.BuildMessage("已读回执: "+m.Subject, from,
		[]string{m.FromAddress}, nil, nil, body, "", nil, s.hostname,
		map[string]string{
			"In-Reply-To":    m.MessageID,
			"X-Mawt-Receipt": "1",
		}, false)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "构造回执失败")
		return
	}
	msg := &smtp.Message{From: from, Rcpts: []string{m.FromAddress}, Data: data}
	if err := s.router.Deliver(r.Context(), msg); err != nil {
		writeErr(w, http.StatusInternalServerError, "回执投递失败: "+err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
