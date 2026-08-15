package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mawt-dev/MawtEmail/internal/domain"
	"github.com/mawt-dev/MawtEmail/internal/store"
)
func invitationToken() (plain, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	plain = hex.EncodeToString(b)
	sum := sha256.Sum256([]byte(plain))
	return plain, hex.EncodeToString(sum[:]), nil
}

func invitationHash(token string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return hex.EncodeToString(sum[:])
}

func (s *Server) handleCreateMailListInvitation(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件群 ID")
		return
	}
	l, err := s.store.GetMailListByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件群不存在")
		return
	}
	uid := currentUserID(r)
	email, err := s.store.GetUserEmail(r.Context(), uid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询用户邮箱失败")
		return
	}
	member := s.isListMember(r, id, email)
	manager, err := s.store.IsListManager(r.Context(), id, uid)
	if err != nil || (!member && !manager) {
		writeErr(w, http.StatusForbidden, "仅群成员可发起邀请")
		return
	}
	var req struct {
		Email string `json:"email"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	invitee := strings.ToLower(strings.TrimSpace(req.Email))
	if invitee != "" {
		if err := domain.ValidateAddress(invitee); err != nil {
			writeErr(w, http.StatusBadRequest, "无效的受邀邮箱")
			return
		}
	}
	plain, hash, err := invitationToken()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "生成邀请链接失败")
		return
	}
	inv, err := s.store.CreateMailListInvitation(r.Context(), uid, id, invitee, hash, manager, time.Now().Add(7*24*time.Hour))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建邀请失败")
		return
	}
	// 邀请链接必须是完整绝对 URL:邮件客户端/外部浏览器才能直接打开。
	// 优先取配置的 PublicURL(如 https://mail.mawt.cc);未配置时回退当前请求的 scheme+Host。
	base := strings.TrimRight(s.cfg.Server.PublicURL, "/")
	if base == "" {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		} else if proto := r.Header.Get("X-Forwarded-Proto"); proto == "https" {
			scheme = "https" // 反代后 TLS 终止时按转发头识别
		}
		base = scheme + "://" + r.Host
	}
	url := base + "/group-invite/" + plain
	if invitee != "" {
		if target, _, targetErr := s.store.GetUserByEmail(r.Context(), invitee); targetErr == nil {
			_ = s.store.CreateUserNotification(r.Context(), 0, target.ID, "group_invite", "邀请你加入邮件群", l.Name+"（"+l.Address+"）", "/group-invite/"+plain)
			// 站内用户同时发邀请卡片邮件:用户点卡片即可接受(需登录后弹窗确认),不跳转页面
			groupName := l.Name
			if groupName == "" {
				groupName = l.Address
			}
			s.sendNotifyMail(r.Context(), invitee, domain.NotifyMailGroupInvite, "zh", map[string]string{
				"inviter":      email,
				"group_name":   groupName,
				"group_address": l.Address,
				"invite_url":   url,
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"invitation": inv, "url": url})
}

func (s *Server) handleGetMailListInvitation(w http.ResponseWriter, r *http.Request) {
	inv, err := s.store.GetMailListInvitation(r.Context(), invitationHash(r.PathValue("token")))
	if err != nil {
		writeErr(w, http.StatusNotFound, "邀请链接不存在或已失效")
		return
	}
	if inv.InviteeEmail != "" {
		email, e := s.store.GetUserEmail(r.Context(), currentUserID(r))
		if e != nil || !strings.EqualFold(email, inv.InviteeEmail) {
			writeErr(w, http.StatusForbidden, "该邀请链接不是发给当前账户的")
			return
		}
	}
	if inv.Status != "pending" || time.Now().After(inv.ExpiresAt) {
		writeErr(w, http.StatusGone, "邀请链接已失效")
		return
	}
	writeJSON(w, http.StatusOK, inv)
}

func (s *Server) handleAcceptMailListInvitation(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if u == nil {
		writeErr(w, http.StatusUnauthorized, "未登录")
		return
	}
	email, err := s.store.GetUserEmail(r.Context(), u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询用户邮箱失败")
		return
	}
	reviewing, err := s.store.AcceptMailListInvitation(r.Context(), u.ID, u.ID, email, u.DisplayName, invitationHash(r.PathValue("token")))
	if err == store.ErrNotFound {
		writeErr(w, http.StatusNotFound, "邀请链接不存在或已失效")
		return
	}
	if err == store.ErrConflict {
		writeErr(w, http.StatusConflict, "邀请已接受、已过期或不属于当前账户")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "接受邀请失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"accepted": !reviewing, "reviewing": reviewing})
}

func (s *Server) handleSetMailListMemberRole(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件群 ID")
		return
	}
	l, err := s.store.GetMailListByID(r.Context(), id)
	if err != nil || l.OwnerID != currentUserID(r) {
		writeErr(w, http.StatusForbidden, "仅群主可设置群管理员")
		return
	}
	memberID, err := strconv.ParseInt(r.PathValue("memberId"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的成员 ID")
		return
	}
	var req struct {
		Role string `json:"role"`
	}
	if err := decodeJSON(r, &req); err != nil || (req.Role != "admin" && req.Role != "member") {
		writeErr(w, http.StatusBadRequest, "无效的群角色")
		return
	}
	if err := s.store.SetListMemberRole(r.Context(), currentUserID(r), memberID, req.Role); err != nil {
		writeErr(w, http.StatusBadRequest, "设置群管理员失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}
