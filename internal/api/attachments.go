package api

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mawtemail/mawtemail/internal/mailparse"
	"github.com/mawtemail/mawtemail/internal/store"
)

// handleListAttachments 返回一封邮件的附件元数据(即时解析 Maildir 原始邮件)。
func (s *Server) handleListAttachments(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件 ID")
		return
	}
	m, err := s.store.GetMail(r.Context(), currentUserID(r), id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "邮件不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询邮件失败")
		return
	}
	if !s.requireMailUnlock(w, r, m.ID) {
		return
	}
	raw, err := s.rawMessage(r, m)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件文件不存在")
		return
	}
	atts, err := mailparse.ListAttachments(raw)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "解析附件失败")
		return
	}
	if atts == nil {
		atts = []mailparse.Attachment{}
	}
	writeJSON(w, http.StatusOK, atts)
}

// handleDownloadAllAttachments 打包下载全部附件(zip 流式,不落盘)。
func (s *Server) handleDownloadAllAttachments(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件 ID")
		return
	}
	m, err := s.store.GetMail(r.Context(), currentUserID(r), id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "邮件不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询邮件失败")
		return
	}
	if !s.requireMailUnlock(w, r, m.ID) {
		return
	}
	raw, err := s.rawMessage(r, m)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件文件不存在")
		return
	}
	atts, err := mailparse.ListAttachments(raw)
	if err != nil || len(atts) == 0 {
		writeErr(w, http.StatusNotFound, "无附件可下载")
		return
	}

	name := strings.TrimSpace(m.Subject)
	if name == "" {
		name = "mail"
	}
	name = strings.NewReplacer("\\", "_", "/", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_").Replace(name)
	enc := strings.ReplaceAll(url.PathEscape(name), "+", "%20")
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+enc+".zip")

	zw := zip.NewWriter(w)
	defer zw.Close()
	for _, att := range atts {
		a, rd, err := mailparse.OpenAttachment(raw, att.Index)
		if err != nil {
			continue
		}
		fw, err := zw.Create(zipSafeName(a.Filename))
		if err != nil {
			continue
		}
		_, _ = io.Copy(fw, rd)
	}
}

// handleDownloadBatchAttachments 批量打包下载多封邮件的附件(zip 流式,不落盘)。
func (s *Server) handleDownloadBatchAttachments(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []int64 `json:"ids"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "无效的请求体")
		return
	}
	if len(body.IDs) == 0 {
		writeErr(w, http.StatusBadRequest, "未选择邮件")
		return
	}

	for _, id := range body.IDs {
		m, err := s.store.GetMail(r.Context(), currentUserID(r), id)
		if err != nil {
			writeErr(w, http.StatusNotFound, "邮件不存在")
			return
		}
		if !s.requireMailUnlock(w, r, m.ID) {
			return
		}
	}

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''batch-attachments.zip")

	zw := zip.NewWriter(w)
	defer zw.Close()
	for _, id := range body.IDs {
		m, err := s.store.GetMail(r.Context(), currentUserID(r), id)
		if err != nil {
			continue
		}
		raw, err := s.rawMessage(r, m)
		if err != nil {
			continue
		}
		atts, err := mailparse.ListAttachments(raw)
		if err != nil || len(atts) == 0 {
			continue
		}
		prefix := fmt.Sprintf("mail_%d/", m.ID)
		for _, att := range atts {
			a, rd, err := mailparse.OpenAttachment(raw, att.Index)
			if err != nil {
				continue
			}
			fw, err := zw.Create(prefix + zipSafeName(a.Filename))
			if err != nil {
				continue
			}
			_, _ = io.Copy(fw, rd)
		}
	}
}

// zipSafeName 清洗 zip 条目文件名:仅保留文件名部分,防附件名中的
// ../ 路径穿越(zip-slip)进入 zip 条目。
func zipSafeName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if name == "" || name == "." || name == "/" {
		return "attachment"
	}
	return name
}

// handleDownloadAttachment 流式下载指定附件。
func (s *Server) handleDownloadAttachment(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件 ID")
		return
	}
	idx, err := strconv.Atoi(r.PathValue("idx"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的附件索引")
		return
	}
	m, err := s.store.GetMail(r.Context(), currentUserID(r), id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "邮件不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询邮件失败")
		return
	}
	if !s.requireMailUnlock(w, r, m.ID) {
		return
	}
	raw, err := s.rawMessage(r, m)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件文件不存在")
		return
	}
	att, rd, err := mailparse.OpenAttachment(raw, idx)
	if err != nil {
		writeErr(w, http.StatusNotFound, "附件不存在")
		return
	}

	// RFC 5987 文件名编码(支持中文等非 ASCII)
	enc := strings.ReplaceAll(url.PathEscape(att.Filename), "+", "%20")
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+enc)
	w.Header().Set("Content-Type", att.ContentType)
	w.Header().Set("Content-Length", strconv.FormatInt(att.Size, 10))
	_, _ = io.Copy(w, rd)
}
