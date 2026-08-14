package api

import (
	"net/http"

	"github.com/mawtemail/mawtemail/internal/auth"
)

// handle2FASetup 生成 TOTP 密钥并暂存(未启用),返回密钥与 otpauth 链接。
// 客户端展示二维码/手动密钥,用户用认证器 App 绑定后调用 enable 激活。
func (s *Server) handle2FASetup(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	u, domainName, err := s.store.GetUserByEmail(r.Context(), emailFromClaims(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询用户失败")
		return
	}
	if u.TotpEnabled {
		writeErr(w, http.StatusConflict, "双因素认证已启用,请先验证动态码并关闭后再重新绑定")
		return
	}
	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "生成密钥失败")
		return
	}
	// 暂存密钥(不启用);enable 校验动态码后才真正激活
	if err := s.store.SetUserTOTP(r.Context(), uid, uid, secret, false); err != nil {
		writeErr(w, http.StatusInternalServerError, "保存密钥失败")
		return
	}
	uri := auth.TOTPUri(secret, u.Email(domainName), "MawtEmail")
	// 二维码本地生成(otpauth URI 含密钥,不外发第三方服务),前端直接展示 <img>
	qr, err := qrDataURL(uri)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "生成二维码失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"secret": secret,
		"uri":    uri,
		"qr":     qr,
	})
}

// handle2FAEnable 校验动态码后激活 2FA。
func (s *Server) handle2FAEnable(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Code == "" {
		writeErr(w, http.StatusBadRequest, "请提供动态码")
		return
	}
	u, _, err := s.store.GetUserByEmail(r.Context(), emailFromClaims(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询用户失败")
		return
	}
	if u.TotpSecret == "" {
		writeErr(w, http.StatusBadRequest, "请先调用 setup 生成密钥")
		return
	}
	if !auth.VerifyTOTP(u.TotpSecret, req.Code) {
		writeErr(w, http.StatusUnauthorized, "动态码错误,请确认手机与服务器时间已同步")
		return
	}
	// 首次启用后默认每次登录验证,避免 mfa_policy 默认 off 导致绑定成功却不生效。
	prefs, err := s.store.GetUserPrefs(r.Context(), u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取认证策略失败")
		return
	}
	if prefs.MfaPolicy == "" || prefs.MfaPolicy == "off" {
		prefs.MfaPolicy = "always"
		if err := s.store.UpsertUserPrefs(r.Context(), u.ID, prefs); err != nil {
			writeErr(w, http.StatusInternalServerError, "保存认证策略失败")
			return
		}
	}
	if err := s.store.SetUserTOTP(r.Context(), u.ID, u.ID, u.TotpSecret, true); err != nil {
		writeErr(w, http.StatusInternalServerError, "启用失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"enabled": true})
}

// handle2FADisable 校验动态码后关闭 2FA 并清空密钥。
func (s *Server) handle2FADisable(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Code == "" {
		writeErr(w, http.StatusBadRequest, "请提供动态码")
		return
	}
	u, _, err := s.store.GetUserByEmail(r.Context(), emailFromClaims(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询用户失败")
		return
	}
	if !u.TotpEnabled {
		writeErr(w, http.StatusBadRequest, "未启用双因素认证")
		return
	}
	if !auth.VerifyTOTP(u.TotpSecret, req.Code) {
		writeErr(w, http.StatusUnauthorized, "动态码错误,请确认手机与服务器时间已同步")
		return
	}
	if err := s.store.SetUserTOTP(r.Context(), u.ID, u.ID, "", false); err != nil {
		writeErr(w, http.StatusInternalServerError, "关闭失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"enabled": false})
}

// handle2FAStatus 返回当前用户 2FA 启用状态与剩余恢复码数量。
func (s *Server) handle2FAStatus(w http.ResponseWriter, r *http.Request) {
	u, _, err := s.store.GetUserByEmail(r.Context(), emailFromClaims(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询用户失败")
		return
	}
	remaining, _ := s.store.RecoveryCodesCount(r.Context(), u.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":            u.TotpEnabled,
		"recovery_remaining": remaining,
	})
}

// handleGenerateRecovery 生成 2FA 恢复码(仅启用 2FA 后可用),明文仅返回一次。
// 需验证当前密码或有效动态码,防止令牌泄露后被静默作废旧恢复码。
func (s *Server) handleGenerateRecovery(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	u, _, err := s.store.GetUserByEmail(r.Context(), emailFromClaims(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询用户失败")
		return
	}
	if !u.TotpEnabled {
		writeErr(w, http.StatusBadRequest, "请先启用双因素认证")
		return
	}
	var req struct {
		Password string `json:"password"` // 当前密码(与动态码二选一)
		Code     string `json:"code"`     // 当前 TOTP 动态码
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	// 二次确认:密码或动态码任一通过即可(防自动化脚本直接调用)
	ok, perr := auth.VerifyPassword(u.PasswordHash, req.Password)
	if (perr != nil || !ok) && !auth.VerifyTOTP(u.TotpSecret, req.Code) {
		writeErr(w, http.StatusUnauthorized, "请提供当前密码或动态码进行确认")
		return
	}
	codes, err := s.store.GenerateRecoveryCodes(r.Context(), uid, uid, 10)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "生成恢复码失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"codes": codes})
}
