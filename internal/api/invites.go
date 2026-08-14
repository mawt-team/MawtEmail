package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/domain"
	"github.com/mawtemail/mawtemail/internal/mailparse"
	"github.com/mawtemail/mawtemail/internal/smtp"
)

// handleSendInviteReply 回复会议邀请(接受/暂定/拒绝):向发起人发送 METHOD:REPLY 邮件。
func (s *Server) handleSendInviteReply(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件 ID")
		return
	}
	var req struct {
		Status string `json:"status"` // accepted / tentative / declined
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	partStat := map[string]string{
		"accepted":  "ACCEPTED",
		"tentative": "TENTATIVE",
		"declined":  "DECLINED",
	}[req.Status]
	if partStat == "" {
		writeErr(w, http.StatusBadRequest, "无效的状态(accepted/tentative/declined)")
		return
	}

	uid := currentUserID(r)
	m, err := s.store.GetMail(r.Context(), uid, id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件不存在")
		return
	}
	if m.InviteUID == "" || m.InviteOrganizer == "" {
		writeErr(w, http.StatusBadRequest, "该邮件不是会议邀请")
		return
	}
	// 邀请组织者来自入站 ICS 解析(外部可控),投递前必须校验,
	// 防止伪造 ORGANIZER 把回复重定向到任意地址或注入邮件头。
	if err := domain.ValidateAddress(m.InviteOrganizer); err != nil {
		writeErr(w, http.StatusBadRequest, "邀请组织者地址无效")
		return
	}

	from := claimsFrom(r).Email
	statusLabel := map[string]string{"accepted": "已接受", "tentative": "暂定", "declined": "已拒绝"}[req.Status]
	subject := statusLabel + ": " + m.Subject
	ics := mailparse.BuildInvite(mailparse.InviteMethodReply, m.InviteUID, m.InviteOrganizer,
		from, m.Subject, partStat, time.Time{}, time.Time{})
	body := mailparse.BuildInviteMessage(from, m.InviteOrganizer, subject, ics, mailparse.InviteMethodReply)

	msg := &smtp.Message{From: from, Rcpts: []string{m.InviteOrganizer}, Data: body}
	if err := s.router.Deliver(r.Context(), msg); err != nil {
		writeErr(w, http.StatusInternalServerError, "回复投递失败: "+err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleSendEventInvite 从日历事件发送会议邀请(METHOD:REQUEST)给参与人。
func (s *Server) handleSendEventInvite(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的事件 ID")
		return
	}
	var req struct {
		Attendees []string `json:"attendees"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	// 去重 + 过滤空地址,并逐条校验格式(防邮件头/SMTP 命令注入与开放投递)
	seen := map[string]bool{}
	var attendees []string
	for _, a := range req.Attendees {
		a = strings.TrimSpace(a)
		if a == "" || seen[a] {
			continue
		}
		if err := domain.ValidateAddress(a); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		seen[a] = true
		attendees = append(attendees, a)
	}
	if len(attendees) == 0 {
		writeErr(w, http.StatusBadRequest, "请提供参与人邮箱")
		return
	}

	uid := currentUserID(r)
	ev, err := s.store.GetCalendarEvent(r.Context(), uid, id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "事件不存在")
		return
	}
	from := claimsFrom(r).Email
	uidText := "mawt-event-" + strconv.FormatInt(ev.ID, 10)
	for _, attendee := range attendees {
		ics := mailparse.BuildInvite(mailparse.InviteMethodRequest, uidText, from,
			attendee, ev.Title, "", ev.StartAt, ev.EndAt)
		subject := "会议邀请: " + ev.Title
		body := mailparse.BuildInviteMessage(from, attendee, subject, ics, mailparse.InviteMethodRequest)
		msg := &smtp.Message{From: from, Rcpts: []string{attendee}, Data: body}
		if err := s.router.Deliver(r.Context(), msg); err != nil {
			s.logger.Warn("会议邀请投递失败", "to", attendee, "error", err)
		}
	}
	writeJSON(w, http.StatusOK, map[string]int{"sent": len(attendees)})
}
