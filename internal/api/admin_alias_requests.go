package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/mawtemail/mawtemail/internal/domain"
)

// adminAliasRequestView 是管理端返回的靓号别名申请视图(附加用户邮箱)。
type adminAliasRequestView struct {
	ID          int64  `json:"id"`
	UserID      int64  `json:"user_id"`
	UserEmail   string `json:"user_email"`
	LocalPart   string `json:"local_part"`
	DomainID    int64  `json:"domain_id"`
	DomainName  string `json:"domain_name"`
	Status      string `json:"status"`
	Reason      string `json:"reason"`
	ReviewNote  string `json:"review_note"`
	ReviewedAt  string `json:"reviewed_at"`
	CreatedAt   string `json:"created_at"`
}

func toAdminAliasRequestView(item domain.AliasRequest, userEmail, domainName string) adminAliasRequestView {
	v := adminAliasRequestView{
		ID:         item.ID,
		UserID:     item.UserID,
		UserEmail:  userEmail,
		LocalPart:  item.LocalPart,
		DomainID:   item.DomainID,
		DomainName: domainName,
		Status:     item.Status,
		Reason:     item.Reason,
		ReviewNote: item.ReviewNote,
		CreatedAt:  item.CreatedAt.Format("2006-01-02 15:04"),
	}
	if item.ReviewedAt != nil {
		v.ReviewedAt = item.ReviewedAt.Format("2006-01-02 15:04")
	}
	return v
}

// handleAdminListAliasRequests 管理端:列出靓号别名申请。
// 支持 ?status=pending/approved/rejected 过滤,默认返回全部。
func (s *Server) handleAdminListAliasRequests(w http.ResponseWriter, r *http.Request) {
	status := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	if status != "" && status != "pending" && status != "approved" && status != "rejected" {
		writeErr(w, http.StatusBadRequest, "无效的状态过滤")
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	items, total, err := s.store.ListAliasRequests(r.Context(), status, page, size)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询靓号申请列表失败")
		return
	}
	out := make([]adminAliasRequestView, 0, len(items))
	for _, item := range items {
		// 查用户邮箱与域名
		u, err := s.store.GetUserByID(r.Context(), item.UserID)
		domainName := ""
		userEmail := ""
		if err == nil {
			if d, dErr := s.store.GetDomainByID(r.Context(), u.DomainID); dErr == nil {
				domainName = d.Name
			}
			userEmail = u.Email(domainName)
		}
		out = append(out, toAdminAliasRequestView(item, userEmail, domainName))
	}
	writePaged(w, out, total)
}

// aliasRequestReview 是管理端审批请求体。
type aliasRequestReview struct {
	Status     string `json:"status"`      // approved / rejected
	ReviewNote string `json:"review_note"` // 审批备注
}

// handleAdminReviewAliasRequest 管理端:审批靓号别名申请。
// 审批通过后自动创建 aliases 记录,将别名指向用户主邮箱地址。
func (s *Server) handleAdminReviewAliasRequest(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的申请 ID")
		return
	}
	var req aliasRequestReview
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status != "approved" && status != "rejected" {
		writeErr(w, http.StatusBadRequest, "状态必须为 approved 或 rejected")
		return
	}

	ar, err := s.store.GetAliasRequestByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "申请不存在或已处理")
		return
	}
	if ar.Status != "pending" {
		writeErr(w, http.StatusBadRequest, "该申请已处理")
		return
	}

	// 审批通过:创建别名记录,将靓号指向用户主邮箱
	if status == "approved" {
		u, err := s.store.GetUserByID(r.Context(), ar.UserID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "查询用户失败")
			return
		}
		d, err := s.store.GetDomainByID(r.Context(), u.DomainID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "查询域失败")
			return
		}
		targetAddr := u.Email(d.Name)
		// 再次校验 local_part 未被占用(审批期间可能已被注册)
		if taken, tErr := s.store.LocalPartTaken(r.Context(), u.DomainID, ar.LocalPart); tErr != nil || taken {
			// 占用则自动驳回
			_ = s.store.UpdateAliasRequestStatus(r.Context(), currentUserID(r), id, "rejected", "靓号已被占用")
			writeErr(w, http.StatusConflict, "该靓号已被占用,自动驳回")
			return
		}
		if _, err := s.store.CreateAlias(r.Context(), currentUserID(r), &domain.Alias{
			DomainID:      u.DomainID,
			LocalPart:     ar.LocalPart,
			TargetAddress: targetAddr,
			IsActive:      true,
		}); err != nil {
			writeErr(w, http.StatusInternalServerError, "创建别名失败")
			return
		}
	}

	// 更新申请状态
	if err := s.store.UpdateAliasRequestStatus(r.Context(), currentUserID(r), id, status, strings.TrimSpace(req.ReviewNote)); err != nil {
		writeErr(w, http.StatusInternalServerError, "更新申请状态失败")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
