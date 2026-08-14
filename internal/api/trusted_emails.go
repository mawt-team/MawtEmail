package api

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/domain"
	"github.com/mawtemail/mawtemail/internal/store"
)

func trustedEmailPurpose(userID int64, slot string) store.VerifyCodePurpose {
	return store.VerifyCodePurpose(fmt.Sprintf("trusted_email:%d:%s", userID, slot))
}

func validTrustedSlot(slot string) bool { return slot == "primary" || slot == "backup" }

func (s *Server) handleGetTrustedEmails(w http.ResponseWriter, r *http.Request) {
	emails, err := s.store.GetTrustedEmails(r.Context(), currentUserID(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询信任邮箱失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"primary": emails.Primary, "backup": emails.Backup,
		"primary_required": emails.Primary == "",
		"domain_whitelist": s.registrationSettings(r.Context()).DomainWhitelist,
	})
}

func (s *Server) handleSendTrustedEmailCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Slot  string `json:"slot"`
		Email string `json:"email"`
		Lang  string `json:"lang"`
	}
	if err := decodeJSON(r, &req); err != nil || !validTrustedSlot(req.Slot) {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	_, dom, ok := splitEmail(email)
	if !ok {
		writeErr(w, http.StatusBadRequest, "信任邮箱格式不正确")
		return
	}
	if !domainWhitelistAllowed(s.registrationSettings(r.Context()).DomainWhitelist, dom) {
		writeErr(w, http.StatusForbidden, "该信任邮箱域名不在白名单内")
		return
	}
	emails, err := s.store.GetTrustedEmails(r.Context(), currentUserID(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询信任邮箱失败")
		return
	}
	if email == emails.Primary || email == emails.Backup {
		writeErr(w, http.StatusConflict, "该邮箱已被设为信任邮箱")
		return
	}
	n, _ := rand.Int(rand.Reader, big.NewInt(1000000))
	code := fmt.Sprintf("%06d", n.Int64())
	if err := s.store.CreateVerifyCode(r.Context(), email, code, trustedEmailPurpose(currentUserID(r), req.Slot), 10*time.Minute); err != nil {
		writeErr(w, http.StatusInternalServerError, "验证码发送失败")
		return
	}
	lang := req.Lang
	if lang != "en" {
		lang = "zh"
	}
	s.sendNotifyMail(r.Context(), email, domain.NotifyVerifyEmail, lang, map[string]string{
		"code": code, "expire": map[string]string{"zh": "10 分钟", "en": "10 minutes"}[lang],
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleConfirmTrustedEmail(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Slot  string `json:"slot"`
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if err := decodeJSON(r, &req); err != nil || !validTrustedSlot(req.Slot) || strings.TrimSpace(req.Code) == "" {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	_, dom, ok := splitEmail(email)
	if !ok || !domainWhitelistAllowed(s.registrationSettings(r.Context()).DomainWhitelist, dom) {
		writeErr(w, http.StatusForbidden, "信任邮箱格式或域名不符合要求")
		return
	}
	verified, err := s.store.ConsumeVerifyCode(r.Context(), email, strings.TrimSpace(req.Code), trustedEmailPurpose(currentUserID(r), req.Slot))
	if err != nil || !verified {
		writeErr(w, http.StatusBadRequest, "验证码错误或已过期")
		return
	}
	if err := s.store.UpdateTrustedEmail(r.Context(), currentUserID(r), currentUserID(r), req.Slot, email); err != nil {
		writeErr(w, http.StatusInternalServerError, "保存信任邮箱失败")
		return
	}
	s.handleGetTrustedEmails(w, r)
}
