package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/mawtemail/mawtemail/internal/store"
)

// handleListMyOutbox 返回当前用户的外发队列记录(默认 pending,可过滤)。
func (s *Server) handleListMyOutbox(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	items, err := s.store.ListOutboxByUser(r.Context(), emailFromClaims(r), status, page, size)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询队列失败")
		return
	}
	writeItems(w, items)
}

// handleCancelOutbox 撤回一条未投递的队列任务(邮件撤回/发送撤销)。
// 撤回成功后同步删除对应的 Sent 副本(撤销发送场景:副本尚未投递完成)。
func (s *Server) handleCancelOutbox(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的任务 ID")
		return
	}
	uid := currentUserID(r)
	item, err := s.store.GetOutboxItemByID(r.Context(), id)
	// 归属校验:他人任务与不存在统一返回 404,防 ID 存在性枚举
	if errors.Is(err, store.ErrNotFound) ||
		(err == nil && !strings.EqualFold(item.FromAddress, emailFromClaims(r))) {
		writeErr(w, http.StatusNotFound, "任务不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询任务失败")
		return
	}
	ok, err := s.store.CancelOutboxItem(r.Context(), uid, emailFromClaims(r), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "撤回失败")
		return
	}
	if !ok {
		writeErr(w, http.StatusConflict, "该邮件已投递或不可撤回")
		return
	}
	// 发送撤销:同步删除 Sent 副本(按 Message-ID 匹配 sent 文件夹)
	s.deleteSentCopyForUndo(r, uid, item.MessageID)
	writeJSON(w, http.StatusOK, map[string]bool{"cancelled": true})
}

// deleteSentCopyForUndo 撤销发送时删除对应的 Sent 副本(物理删 Maildir + 软删索引 + 配额回退)。
func (s *Server) deleteSentCopyForUndo(r *http.Request, uid int64, messageID string) {
	if messageID == "" {
		return
	}
	m, err := s.store.GetMailByMessageID(r.Context(), uid, messageID)
	if err != nil || m.Folder != "sent" {
		return
	}
	u, domainName, err := s.store.GetUserByEmail(r.Context(), claimsFrom(r).Email)
	if err != nil {
		return
	}
	if err := s.storage.DeleteMessage(domainName, u.LocalPart, m.MaildirRel); err != nil {
		s.logger.Warn("撤销发送:删除 Sent 文件失败", "id", m.ID, "error", err)
		return
	}
	if err := s.store.DeleteMail(r.Context(), uid, uid, m.ID); err != nil {
		s.logger.Warn("撤销发送:软删 Sent 索引失败", "id", m.ID, "error", err)
		return
	}
	_ = s.store.AdjustUsedBytes(r.Context(), uid, uid, -m.SizeBytes)
}

// handleAdminOutboxStats 返回外发队列按状态计数(管理员)。
func (s *Server) handleAdminOutboxStats(w http.ResponseWriter, r *http.Request) {
	counts, err := s.store.CountOutboxByStatus(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "统计队列失败")
		return
	}
	writeJSON(w, http.StatusOK, counts)
}

// handleAdminListOutbox 分页返回全部队列记录(管理员,可按状态过滤)。
func (s *Server) handleAdminListOutbox(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	items, total, err := s.store.ListOutboxAll(r.Context(), status, page, size)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询队列失败")
		return
	}
	writePaged(w, items, total)
}

// handleAdminCancelOutbox 管理员撤回任意用户的 pending 任务。
func (s *Server) handleAdminCancelOutbox(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的任务 ID")
		return
	}
	res, err := s.store.Pool().Exec(r.Context(), `
		UPDATE outbox SET status = 'cancelled', updated_by = $2, updated_at = now()
		WHERE id = $1 AND status = 'pending' AND delivered_at IS NULL`, id, currentUserID(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "撤回失败")
		return
	}
	if res.RowsAffected() == 0 {
		writeErr(w, http.StatusConflict, "该任务已投递或不可撤回")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"cancelled": true})
}

// handleAdminRetryOutbox 管理员把投递失败的任务重新排队重投。
func (s *Server) handleAdminRetryOutbox(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的任务 ID")
		return
	}
	ok, err := s.store.RetryOutboxItem(r.Context(), currentUserID(r), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "重试失败")
		return
	}
	if !ok {
		writeErr(w, http.StatusConflict, "仅投递失败的任务可重试")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"retried": true})
}

// handleAdminOutboxBulk 批量操作全部失败任务:action=retry 全部重投 / cancel 全部取消。
func (s *Server) handleAdminOutboxBulk(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string `json:"action"` // retry | cancel
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	var affected int64
	var err error
	switch req.Action {
	case "retry":
		affected, err = s.store.RetryAllFailedOutbox(r.Context(), currentUserID(r))
	case "cancel":
		affected, err = s.store.CancelAllFailedOutbox(r.Context(), currentUserID(r))
	default:
		writeErr(w, http.StatusBadRequest, "无效的批量操作: retry | cancel")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "批量操作队列失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"affected": affected})
}
