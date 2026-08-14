package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/auth"
	"github.com/mawtemail/mawtemail/internal/domain"
)

// base64Encode 编码 UTF-8 文本为 RFC 2047 的 B 编码载荷。
func base64Encode(s string) string {
	return base64.StdEncoding.EncodeToString([]byte(s))
}

// handleForgotPassword 生成一次性重置令牌并通过邮件发送重置链接。
// 防枚举:用户不存在/被禁用时同样返回 200。
func (s *Server) handleForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email       string `json:"email"`
		Lang        string `json:"lang"`
		CaptchaID   string `json:"captcha_id"`
		CaptchaCode string `json:"captcha_code"`
		TrustedSlot string `json:"trusted_slot"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Email) == "" {
		writeErr(w, http.StatusBadRequest, "请提供邮箱地址")
		return
	}
	// 人机验证:开启「登录人机验证」后忘记密码入口同样需要
	if s.captchaSettings(r.Context()).LoginEnabled && !VerifyCaptcha(req.CaptchaID, req.CaptchaCode) {
		writeErr(w, http.StatusBadRequest, "人机验证失败,请重试")
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))

	// 复用登录限流器,防止接口被用于批量探测/轰炸
	if !s.limiter.allow(s.clientIP(r), time.Now()) {
		writeErr(w, http.StatusTooManyRequests, "请求过于频繁,请稍后再试")
		return
	}

	u, _, err := s.store.GetUserByEmail(r.Context(), email)
	if err == nil && u.IsActive {
		emails, lookupErr := s.store.GetTrustedEmails(r.Context(), u.ID)
		to := selectTrustedEmail(emails, req.TrustedSlot)
		if lookupErr != nil || to == "" {
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
			return
		}
		// 32 字节随机令牌,库中只存 SHA-256 哈希
		tokenBytes := make([]byte, 32)
		if _, err := rand.Read(tokenBytes); err != nil {
			writeErr(w, http.StatusInternalServerError, "生成令牌失败")
			return
		}
		token := hex.EncodeToString(tokenBytes)
		sum := sha256.Sum256([]byte(token))
		if err := s.store.CreatePasswordResetToken(r.Context(), hex.EncodeToString(sum[:]), u.ID,
			time.Now().Add(time.Hour)); err != nil {
			s.logger.Warn("保存重置令牌失败", "email", email, "error", err)
			writeErr(w, http.StatusInternalServerError, "生成令牌失败")
			return
		}
		link := strings.TrimRight(s.cfg.Server.PublicURL, "/") + "/reset-password?token=" + token
		lang := req.Lang
		if lang != "en" {
			lang = "zh"
		}
		expire := map[string]string{"zh": "1 小时", "en": "1 hour"}[lang]
		s.sendNotifyMail(r.Context(), to, domain.NotifyPasswordReset, lang, map[string]string{
			"reset_link": link,
			"expire":     expire,
		})
		// 开发模式(public_url 指向 localhost)无法真正收信,直接把链接写入日志
		if strings.Contains(s.cfg.Server.PublicURL, "localhost") || strings.Contains(s.cfg.Server.PublicURL, "127.0.0.1") {
			s.logger.Info("密码重置链接(开发模式)", "email", email, "to", to, "link", link)
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleResetPassword 校验一次性令牌并重置密码。
func (s *Server) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token       string `json:"token"`
		NewPassword string `json:"new_password"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Token == "" || req.NewPassword == "" {
		writeErr(w, http.StatusBadRequest, "请提供令牌与新密码")
		return
	}
	if err := domain.ValidatePassword(req.NewPassword); err != nil {
		writeErr(w, http.StatusBadRequest, "新"+err.Error())
		return
	}
	sum := sha256.Sum256([]byte(strings.TrimSpace(req.Token)))
	userID, err := s.store.ConsumePasswordResetToken(r.Context(), hex.EncodeToString(sum[:]))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "令牌无效或已过期")
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "生成密码哈希失败")
		return
	}
	if err := s.store.UpdateUserPassword(r.Context(), userID, userID, hash); err != nil {
		writeErr(w, http.StatusInternalServerError, "重置密码失败")
		return
	}
	// 重置密码后撤销该用户全部会话,旧令牌立即失效(含被劫持的会话)
	if _, err := s.store.RevokeAllSessions(r.Context(), userID, userID); err != nil {
		s.logger.Warn("重置密码后撤销会话失败", "user_id", userID, "error", err)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleChangePassword 登录态自助改密:校验旧密码后更新。
func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if err := decodeJSON(r, &req); err != nil || req.OldPassword == "" || req.NewPassword == "" {
		writeErr(w, http.StatusBadRequest, "请提供旧密码与新密码")
		return
	}
	if err := domain.ValidatePassword(req.NewPassword); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	u, _, err := s.store.GetUserByEmail(r.Context(), claimsFrom(r).Email)
	if err != nil {
		writeErr(w, http.StatusNotFound, "用户不存在")
		return
	}
	ok, verr := auth.VerifyPassword(u.PasswordHash, req.OldPassword)
	if verr != nil || !ok {
		writeErr(w, http.StatusUnauthorized, "旧密码不正确")
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "生成密码哈希失败")
		return
	}
	if err := s.store.UpdateUserPassword(r.Context(), currentUserID(r), u.ID, hash); err != nil {
		writeErr(w, http.StatusInternalServerError, "修改密码失败")
		return
	}
	// 修改密码后撤销该用户全部会话(含其他设备),旧令牌立即失效
	if _, err := s.store.RevokeAllSessions(r.Context(), u.ID, u.ID); err != nil {
		s.logger.Warn("修改密码后撤销会话失败", "user_id", u.ID, "error", err)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
