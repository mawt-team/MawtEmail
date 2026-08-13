package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/mawtemail/mawtemail/internal/domain"
	"github.com/mawtemail/mawtemail/internal/store"
)

// aliasRequestView 是返回给前端的靓号别名申请视图(附加域名信息)。
type aliasRequestView struct {
	ID         int64  `json:"id"`
	LocalPart  string `json:"local_part"`
	DomainID   int64  `json:"domain_id"`
	DomainName string `json:"domain_name"`
	Status     string `json:"status"`
	Reason     string `json:"reason"`
	ReviewNote string `json:"review_note"`
	ReviewedAt string `json:"reviewed_at"`
	CreatedAt  string `json:"created_at"`
}

func toAliasRequestView(r domain.AliasRequest, domainName string) aliasRequestView {
	v := aliasRequestView{
		ID:         r.ID,
		LocalPart:  r.LocalPart,
		DomainID:   r.DomainID,
		DomainName: domainName,
		Status:     r.Status,
		Reason:     r.Reason,
		ReviewNote: r.ReviewNote,
		CreatedAt:  r.CreatedAt.Format("2006-01-02 15:04"),
	}
	if r.ReviewedAt != nil {
		v.ReviewedAt = r.ReviewedAt.Format("2006-01-02 15:04")
	}
	return v
}

// aliasRequestCreate 是用户提交靓号别名申请的请求体。
type aliasRequestCreate struct {
	LocalPart string `json:"local_part"`
	Reason    string `json:"reason"`
}

// handleCreateAliasRequest 用户提交靓号别名申请。
// 申请的 local_part 必须为 3–5 位短地址,且不与现有用户/别名/邮件组冲突。
func (s *Server) handleCreateAliasRequest(w http.ResponseWriter, r *http.Request) {
	var req aliasRequestCreate
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	local := strings.ToLower(strings.TrimSpace(req.LocalPart))
	if len(local) < 3 || len(local) > 5 {
		writeErr(w, http.StatusBadRequest, "靓号别名长度必须在 3–5 位之间")
		return
	}
	if err := domain.ValidateAliasLocalPart(local); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	uid := currentUserID(r)
	u, domainName, err := s.store.GetUserByEmail(r.Context(), emailFromClaims(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询用户失败")
		return
	}

	// 校验 local_part 不与现有用户/别名冲突
	if exists, err := s.store.LocalPartTaken(r.Context(), u.DomainID, local); err != nil || exists {
		writeErr(w, http.StatusConflict, "该靓号已被占用")
		return
	}

	ar, err := s.store.CreateAliasRequest(r.Context(), uid, &domain.AliasRequest{
		UserID:    uid,
		LocalPart: local,
		DomainID:  u.DomainID,
		Reason:    strings.TrimSpace(req.Reason),
	})
	if err == store.ErrConflict {
		writeErr(w, http.StatusConflict, "已申请过该靓号,请勿重复申请")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建申请失败")
		return
	}
	writeJSON(w, http.StatusOK, toAliasRequestView(*ar, domainName))
}

// handleListAliasRequests 返回当前用户的靓号别名申请列表。
func (s *Server) handleListAliasRequests(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	items, err := s.store.ListAliasRequestsByUser(r.Context(), uid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询申请列表失败")
		return
	}
	// 查域名名称(批量填充 domain_name)
	_, domainName, err := s.store.GetUserByEmail(r.Context(), emailFromClaims(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询用户失败")
		return
	}
	out := make([]aliasRequestView, 0, len(items))
	for _, item := range items {
		out = append(out, toAliasRequestView(item, domainName))
	}
	writeList(w, out)
}

// handleDeleteAliasRequest 用户撤销(软删除)待审批的靓号别名申请。
func (s *Server) handleDeleteAliasRequest(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的申请 ID")
		return
	}
	uid := currentUserID(r)
	if err := s.store.DeleteAliasRequest(r.Context(), uid, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "申请不存在或已处理")
			return
		}
		writeErr(w, http.StatusInternalServerError, "撤销申请失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
