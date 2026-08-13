package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/mawtemail/mawtemail/internal/store"
)

// recoveryFolder 是可恢复区在用户 Maildir 下的目录名(与 Trash/Spam 同级)。
// 彻底删除的邮件先移到这里,过保留期后由后台任务物理清除。
const recoveryFolder = "Recovery"

// handleListRecoverableMails 返回保留期内可恢复的已删除邮件
// (对标网易付费项「邮件误删恢复」,本项目对所有用户免费)。
func (s *Server) handleListRecoverableMails(w http.ResponseWriter, r *http.Request) {
	days := s.cfg.Limits.MailRecoveryDays
	if u := s.currentUser(r); u != nil {
		days = limitValueInt(u.MailRecoveryDays, days)
	}
	items, err := s.store.ListRecoverableMails(r.Context(), currentUserID(r), days, 200)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询可恢复邮件失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":         items,
		"retention_days": days,
	})
}

// handleRecoverMail 恢复一封误删邮件:文件从 Recovery 目录移回垃圾箱,索引复活并重新计入配额。
func (s *Server) handleRecoverMail(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件 ID")
		return
	}
	uid := currentUserID(r)
	m, err := s.store.GetRecoverableMail(r.Context(), uid, id, func() int {
		d := s.cfg.Limits.MailRecoveryDays
		if u := s.currentUser(r); u != nil {
			d = limitValueInt(u.MailRecoveryDays, d)
		}
		return d
	}())
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "邮件不存在或已超出可恢复期限")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询邮件失败")
		return
	}
	u, domainName, err := s.store.GetUserByEmail(r.Context(), claimsFrom(r).Email)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询用户失败")
		return
	}
	newRel, err := s.storage.MoveMessage(domainName, u.LocalPart, m.MaildirRel, "Trash")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "恢复邮件失败")
		return
	}
	if err := s.store.RecoverMail(r.Context(), uid, uid, id, "trash", newRel); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "邮件不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "恢复邮件失败")
		return
	}
	if err := s.store.AdjustUsedBytes(r.Context(), uid, uid, m.SizeBytes); err != nil {
		s.logger.Warn("更新配额用量失败", "id", id, "error", err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"recovered": true, "folder": "trash"})
}
