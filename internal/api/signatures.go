package api

import (
	"net/http"
	"strconv"

	"github.com/mawtemail/mawtemail/internal/store"
)

// signatureRequest 是签名写入请求体。
type signatureRequest struct {
	AccountKey       string `json:"account_key"` // "local" 或 "ext:{id}"
	Name             string `json:"name"`
	HTML             string `json:"html"`
	Metadata         string `json:"metadata"`
	IsDefaultNew     bool   `json:"is_default_new"`
	IsDefaultReply   bool   `json:"is_default_reply"`
	IsDefaultForward bool   `json:"is_default_forward"`
}

// handleListSignatures 返回指定账号下的全部签名。
func (s *Server) handleListSignatures(w http.ResponseWriter, r *http.Request) {
	accountID := accountIDFromKey(accountKeyFromRequest(r))
	sigs, err := s.store.ListSignatures(r.Context(), currentUserID(r), accountID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询签名失败")
		return
	}
	writeList(w, sigs)
}

// handleCreateSignature 创建签名(首个签名自动设为新邮件默认)。
func (s *Server) handleCreateSignature(w http.ResponseWriter, r *http.Request) {
	var req signatureRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	sig, err := s.store.CreateSignature(r.Context(), currentUserID(r), currentUserID(r), &store.Signature{
		AccountID:        accountIDFromKey(req.AccountKey),
		Name:             req.Name,
		HTML:             req.HTML,
		Metadata:         req.Metadata,
		IsDefaultNew:     req.IsDefaultNew,
		IsDefaultReply:   req.IsDefaultReply,
		IsDefaultForward: req.IsDefaultForward,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建签名失败")
		return
	}
	writeJSON(w, http.StatusOK, sig)
}

// handleUpdateSignature 更新签名内容与默认标记。
func (s *Server) handleUpdateSignature(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的签名 ID")
		return
	}
	var req signatureRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	sig, err := s.store.UpdateSignature(r.Context(), currentUserID(r), currentUserID(r), id, &store.Signature{
		AccountID:        accountIDFromKey(req.AccountKey),
		Name:             req.Name,
		HTML:             req.HTML,
		Metadata:         req.Metadata,
		IsDefaultNew:     req.IsDefaultNew,
		IsDefaultReply:   req.IsDefaultReply,
		IsDefaultForward: req.IsDefaultForward,
	})
	if err == store.ErrNotFound {
		writeErr(w, http.StatusNotFound, "签名不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "更新签名失败")
		return
	}
	writeJSON(w, http.StatusOK, sig)
}

// handleDeleteSignature 删除签名。
func (s *Server) handleDeleteSignature(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的签名 ID")
		return
	}
	if err := s.store.DeleteSignature(r.Context(), currentUserID(r), currentUserID(r), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "删除签名失败")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
