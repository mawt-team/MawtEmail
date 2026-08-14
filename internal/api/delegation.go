package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/mailparse"
	"github.com/mawtemail/mawtemail/internal/store"
)

// handleListDelegations 返回当前用户的委托列表(授权出去的 + 收到的)。
func (s *Server) handleListDelegations(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	shared, err := s.store.ListDelegationsBy(r.Context(), uid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询委托失败")
		return
	}
	received, err := s.store.ListDelegationsFor(r.Context(), uid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询委托失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"shared":   shared,
		"received": received,
	})
}

// handleCreateDelegation 授权他人查看我的邮件(按邮箱,可选过期时间)。
func (s *Server) handleCreateDelegation(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email     string `json:"email"`
		ExpiresAt *int64 `json:"expires_at"` // Unix 秒;null=长期
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	req.Email = strings.TrimSpace(req.Email)
	if req.Email == "" {
		writeErr(w, http.StatusBadRequest, "请提供被授权人邮箱")
		return
	}
	var expiresAt *time.Time
	if req.ExpiresAt != nil && *req.ExpiresAt > 0 {
		t := time.Unix(*req.ExpiresAt, 0)
		expiresAt = &t
	}
	err := s.store.CreateDelegation(r.Context(), currentUserID(r), currentUserID(r), req.Email, expiresAt)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "用户不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"granted": true})
}

// handleDeleteDelegation 撤销委托(授权人按被授权人邮箱撤销)。
func (s *Server) handleDeleteDelegation(w http.ResponseWriter, r *http.Request) {
	granteeEmail := strings.TrimSpace(r.URL.Query().Get("grantee"))
	if granteeEmail == "" {
		writeErr(w, http.StatusBadRequest, "请提供被授权人邮箱")
		return
	}
	if err := s.store.DeleteDelegation(r.Context(), currentUserID(r), currentUserID(r), granteeEmail); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "委托关系不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "撤销委托失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"revoked": true})
}

// handleListDelegatedMails 以只读视角列出授权人邮箱的邮件(委托访问)。
// 仅返回列表与详情所需元数据,不含正文操作;校验 grantee 权限。
func (s *Server) handleListDelegatedMails(w http.ResponseWriter, r *http.Request) {
	grantorID, err := strconv.ParseInt(r.PathValue("grantor"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的授权人 ID")
		return
	}
	uid := currentUserID(r)
	ok, err := s.store.CanDelegateAccess(r.Context(), uid, grantorID)
	if err != nil || !ok {
		writeErr(w, http.StatusForbidden, "无权访问该邮箱")
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	folder := r.URL.Query().Get("folder")
	if folder == "" {
		folder = "inbox"
	}
	// 与主流程 handleListMails 一致:文件夹名白名单校验
	if !s.isValidFolder(r, folder) {
		writeErr(w, http.StatusBadRequest, "无效的文件夹名")
		return
	}
	items, total, err := s.store.ListMails(r.Context(), grantorID, folder, page, size, "", "", 0)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询邮件失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": s.toListView(items, s.threadInfo(r, items)),
		"total": total,
	})
}

// handleGetDelegatedMail 以只读视角读取授权人邮箱的某封邮件详情(委托访问)。
// 不标记已读、不修改任何状态;校验 grantee 权限后按授权人视角读取。
func (s *Server) handleGetDelegatedMail(w http.ResponseWriter, r *http.Request) {
	grantorID, err := strconv.ParseInt(r.PathValue("grantor"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的授权人 ID")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件 ID")
		return
	}
	uid := currentUserID(r)
	ok, err := s.store.CanDelegateAccess(r.Context(), uid, grantorID)
	if err != nil || !ok {
		writeErr(w, http.StatusForbidden, "无权访问该邮箱")
		return
	}
	m, err := s.store.GetMail(r.Context(), grantorID, id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "邮件不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询邮件失败")
		return
	}
	u, err := s.store.GetUserByID(r.Context(), grantorID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询用户失败")
		return
	}
	d, err := s.store.GetDomainByID(r.Context(), u.DomainID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询域失败")
		return
	}
	raw, err := s.storage.GetMessage(d.Name, u.LocalPart, m.MaildirRel)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件文件不存在")
		return
	}
	atts, _ := mailparse.ListAttachments(raw)
	if atts == nil {
		atts = []mailparse.Attachment{}
	}
	writeJSON(w, http.StatusOK, mailDetailView{
		mailListView: s.toListView([]store.MailMessage{*m}, nil)[0],
		BodyText:     m.BodyText,
		HTMLBody:     m.HTMLBody,
		Raw:          string(raw),
		Attachments:  atts,
	})
}
