package api

import (
	"net/http"
	"strconv"

	"github.com/mawtemail/mawtemail/internal/auth"
	"github.com/mawtemail/mawtemail/internal/store"
)

// handleAdminListUserMails 返回指定用户的邮件元数据列表(邮件审查)。
// 查看行为强制写入审查审计(review.read 权限 + 域范围校验)。
func (s *Server) handleAdminListUserMails(w http.ResponseWriter, r *http.Request) {
	userID, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的用户 ID")
		return
	}
	u, err := s.store.GetUserByID(r.Context(), userID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "用户不存在")
		return
	}
	if !s.requireDomainAccess(w, r, auth.PermReviewRead, u.DomainID) {
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	items, total, err := s.store.ListMailMetaByUser(r.Context(), userID, page, size)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询邮件失败")
		return
	}
	// 审查留痕(失败仅记日志,不阻塞查看)
	if err := s.store.RecordMailReview(r.Context(), currentUserID(r), userID, 0, "list", ""); err != nil {
		s.logger.Warn("记录邮件审查审计失败", "target", userID, "error", err)
	}
	writePaged(w, items, total)
}

// reviewMailView 是邮件审查详情视图(含正文;仅管理员可见)。
type reviewMailView struct {
	store.MailMeta
	BodyText string `json:"body_text"`
	HTMLBody string `json:"html_body"`
}

// handleAdminGetMail 返回指定邮件的完整内容(邮件审查)。
// 读取前强制写入审查审计(review.read 权限 + 目标用户域范围校验)。
func (s *Server) handleAdminGetMail(w http.ResponseWriter, r *http.Request) {
	mailID, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件 ID")
		return
	}
	ownerID, err := s.store.GetMailOwner(r.Context(), mailID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件不存在")
		return
	}
	u, err := s.store.GetUserByID(r.Context(), ownerID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "用户不存在")
		return
	}
	if !s.requireDomainAccess(w, r, auth.PermReviewRead, u.DomainID) {
		return
	}
	m, err := s.store.GetMail(r.Context(), ownerID, mailID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件不存在")
		return
	}
	// 审查留痕(失败仅记日志,不阻塞查看)
	reason := r.URL.Query().Get("reason")
	if err := s.store.RecordMailReview(r.Context(), currentUserID(r), ownerID, mailID, "read", reason); err != nil {
		s.logger.Warn("记录邮件审查审计失败", "mail", mailID, "error", err)
	}
	writeJSON(w, http.StatusOK, reviewMailView{
		MailMeta: store.MailMeta{
			ID:          m.ID,
			Folder:      m.Folder,
			Subject:     m.Subject,
			FromAddress: m.FromAddress,
			FromName:    m.FromName,
			ToAddresses: m.ToAddresses,
			Date:        m.Date,
			SizeBytes:   m.SizeBytes,
			IsRead:      m.IsRead,
		},
		BodyText: m.BodyText,
		HTMLBody: m.HTMLBody,
	})
}

// handleAdminListMailReview 分页返回邮件审查审计记录(安全页审查记录区块)。
func (s *Server) handleAdminListMailReview(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	items, total, err := s.store.ListMailReview(r.Context(), page, size)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询审查记录失败")
		return
	}
	writePaged(w, items, total)
}
