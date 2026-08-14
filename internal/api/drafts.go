package api

import (
	"bytes"
	"errors"
	"net/http"
	"strconv"

	"github.com/mawtemail/mawtemail/internal/domain"
	"github.com/mawtemail/mawtemail/internal/mailparse"
	"github.com/mawtemail/mawtemail/internal/store"
)

// draftRequest 是草稿请求体(保存草稿仅文本,附件在发送时再上传)。
type draftRequest struct {
	To      []string `json:"to"`
	Cc      []string `json:"cc,omitempty"`
	Bcc     []string `json:"bcc,omitempty"`
	Subject string   `json:"subject"`
	Body    string   `json:"body"`           // 纯文本
	HTML    string   `json:"html,omitempty"` // 富文本 HTML
}

// handleCreateDraft 创建草稿:构造 RFC 5322 邮件存 Drafts 文件夹并写索引。
func (s *Server) handleCreateDraft(w http.ResponseWriter, r *http.Request) {
	var req draftRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	c := claimsFrom(r)
	if c == nil {
		writeErr(w, http.StatusUnauthorized, "未认证")
		return
	}

	u, domainName, err := s.store.GetUserByEmail(r.Context(), c.Email)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询用户失败")
		return
	}

	data, err := mailparse.BuildMessage(req.Subject, c.Email, req.To, req.Cc, req.Bcc,
		req.Body, req.HTML, nil, s.hostname, nil, true)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "构造草稿失败")
		return
	}
	rel, err := s.storage.SaveToFolder(domainName, u.LocalPart, "Drafts", data)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "保存草稿失败")
		return
	}

	meta := parseMeta(data)
	if err := s.store.IndexMail(r.Context(), u.ID, &domain.MailIndex{
		UserID:      u.ID,
		Folder:      "drafts",
		MaildirRel:  rel,
		MessageID:   mailparse.MessageIDOrDefault(meta.MessageID, s.hostname),
		Subject:     meta.Subject,
		FromAddress: meta.FromAddress,
		FromName:    meta.FromName,
		ToAddresses: meta.ToAddresses,
		CcAddresses: meta.CcAddresses,
		Date:        meta.Date,
		SizeBytes:   int64(len(data)),
		BodyText:    meta.BodyText,
		HTMLBody:    meta.HTMLBody,
		HasAttachment: mailparse.HasAttachment(data),
		AttachmentNames: mailparse.AttachmentNames(data),
		Priority: meta.Priority,
	}); err != nil {
		s.logger.Warn("写入草稿索引失败", "error", err)
		writeErr(w, http.StatusInternalServerError, "写入草稿索引失败")
		return
	}

	m, err := s.store.GetMailByRel(r.Context(), u.ID, rel)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询草稿失败")
		return
	}
	writeJSON(w, http.StatusOK, s.toListView([]store.MailMessage{*m}, nil)[0])
}

// handleUpdateDraft 更新草稿:重写 Drafts 文件并更新索引(保留原 Message-ID)。
func (s *Server) handleUpdateDraft(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的草稿 ID")
		return
	}
	var req draftRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	uid := currentUserID(r)
	m, err := s.store.GetMail(r.Context(), uid, id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "草稿不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询草稿失败")
		return
	}
	if m.Folder != "drafts" {
		writeErr(w, http.StatusBadRequest, "只能更新草稿箱中的邮件")
		return
	}
	c := claimsFrom(r)
	if c == nil {
		writeErr(w, http.StatusUnauthorized, "未认证")
		return
	}

	u, domainName, err := s.store.GetUserByEmail(r.Context(), c.Email)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询用户失败")
		return
	}

	data, err := mailparse.BuildMessage(req.Subject, c.Email, req.To, req.Cc, req.Bcc,
		req.Body, req.HTML, nil, s.hostname, nil, true)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "构造草稿失败")
		return
	}
	// 保留原 Message-ID,避免草稿多次保存后 ID 变化
	data = replaceMessageID(data, m.MessageID)

	// 先写新文件(原子:写失败不删旧草稿),DB 索引更新成功后再清理旧文件
	rel, err := s.storage.SaveToFolder(domainName, u.LocalPart, "Drafts", data)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "保存草稿失败")
		return
	}

	meta := parseMeta(data)
	idx := &domain.MailIndex{
		MessageID:   m.MessageID,
		Subject:     meta.Subject,
		FromAddress: meta.FromAddress,
		FromName:    meta.FromName,
		ToAddresses: meta.ToAddresses,
		CcAddresses: meta.CcAddresses,
		Date:        meta.Date,
		SizeBytes:   int64(len(data)),
		BodyText:    meta.BodyText,
		HTMLBody:    meta.HTMLBody,
		MaildirRel:  rel,
		HasAttachment: mailparse.HasAttachment(data),
		AttachmentNames: mailparse.AttachmentNames(data),
		Priority: meta.Priority,
	}
	if err := s.store.UpdateMailContent(r.Context(), uid, uid, id, idx); err != nil {
		// 索引更新失败:回滚新文件,保留旧草稿
		_ = s.storage.DeleteMessage(domainName, u.LocalPart, rel)
		writeErr(w, http.StatusInternalServerError, "更新草稿索引失败")
		return
	}
	// 索引更新成功后再清理旧文件(先删旧后写新的旧逻辑在写失败时会丢草稿)
	if m.MaildirRel != rel {
		if err := s.storage.DeleteMessage(domainName, u.LocalPart, m.MaildirRel); err != nil {
			s.logger.Warn("清理旧草稿文件失败", "id", id, "error", err)
		}
	}

	updated, err := s.store.GetMail(r.Context(), uid, id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询草稿失败")
		return
	}
	writeJSON(w, http.StatusOK, s.toListView([]store.MailMessage{*updated}, nil)[0])
}

// parseMeta 解析邮件元数据,失败时返回空 Meta(不阻塞保存)。
func parseMeta(data []byte) *mailparse.Meta {
	meta, err := mailparse.Parse(data)
	if err != nil {
		return &mailparse.Meta{}
	}
	return meta
}

// replaceMessageID 替换原始邮件头部的 Message-ID(保持草稿身份稳定)。
func replaceMessageID(data []byte, mid string) []byte {
	if mid == "" {
		return data
	}
	old := []byte("\r\nMessage-ID: <")
	idx := bytes.Index(data, old)
	if idx < 0 {
		return data
	}
	start := idx + len(old)
	end := bytes.IndexByte(data[start:], '>')
	if end < 0 {
		return data
	}
	out := make([]byte, 0, len(data))
	out = append(out, data[:start]...)
	out = append(out, mid...)
	out = append(out, data[start+end:]...)
	return out
}
