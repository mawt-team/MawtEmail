package api

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/auth"
	"github.com/mawtemail/mawtemail/internal/domain"
	"github.com/mawtemail/mawtemail/internal/events"
	"github.com/mawtemail/mawtemail/internal/store"
	"github.com/mawtemail/mawtemail/internal/ua"
)

// ctxKey 是请求上下文中的认证载荷键。
type ctxKey int

const claimsKey ctxKey = 0

// loginRequest 是登录请求体。
type loginRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	CaptchaID   string `json:"captcha_id"`
	CaptchaCode string `json:"captcha_code"`
	DeviceID    string `json:"device_id"` // 前端生成的设备 UUID
}

// loginResponse 是登录响应。
type loginResponse struct {
	Token           string    `json:"token"`
	RefreshToken    string    `json:"refresh_token"`
	User            *userView `json:"user"`
	EvictedSessions int       `json:"evicted_sessions,omitempty"` // 登录时因设备上限被踢掉的旧会话数
}

// userView 是返回给客户端的用户信息。
type userView struct {
	ID                   int64  `json:"id"`
	Email                string `json:"email"`
	DisplayName          string `json:"display_name"`
	IsAdmin              bool   `json:"is_admin"`
	TrustedEmailRequired bool   `json:"trusted_email_required"`
}

// handleLogin 客户端登录:校验用户名密码并签发令牌对,带 IP 级登录限流防暴力破解。
// 人机验证(机器人防护)只针对客户端登录;管理端登录走 handleAdminLogin,不校验验证码。
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	s.login(w, r, true, false)
}

// handleAdminLogin 管理端登录:不受「登录人机验证」开关约束(该开关仅作用于客户端)。
// 仅拥有管理端权限(超级管理员/RBAC 角色绑定)的账号可登录。
func (s *Server) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	s.login(w, r, false, true)
}

// login 通用登录流程;requireCaptcha 为 true 时按「登录人机验证」开关强制校验验证码;
// requireAdmin 为 true 时额外要求用户具备管理端权限,否则返回账号不存在。
func (s *Server) login(w http.ResponseWriter, r *http.Request, requireCaptcha bool, requireAdmin bool) {
	ip := s.clientIP(r)
	now := time.Now()
	if !s.limiter.allow(ip, now) {
		writeErr(w, http.StatusTooManyRequests, "登录尝试过于频繁,请稍后再试")
		return
	}

	var req loginRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if req.Email == "" || req.Password == "" {
		writeErr(w, http.StatusBadRequest, "邮箱和密码不能为空")
		return
	}
	// 人机验证(机器人防护):仅客户端登录校验,管理端登录(requireCaptcha=false)跳过
	if requireCaptcha && s.captchaSettings(r.Context()).LoginEnabled && !VerifyCaptcha(req.CaptchaID, req.CaptchaCode) {
		writeErr(w, http.StatusBadRequest, "人机验证失败,请重试")
		return
	}

	u, domainName, err := s.store.GetUserByEmail(r.Context(), req.Email)
	if err != nil {
		s.limiter.fail(ip, now)
		s.auditLogin(r, nil, false, "unknown user")
		writeErr(w, http.StatusUnauthorized, "邮箱或密码错误")
		return
	}
	if !u.IsActive {
		s.limiter.fail(ip, now)
		// 待审核/禁用统一返回与密码错误一致的响应,防账号状态枚举
		if u.Status == "pending_review" {
			s.auditLogin(r, &u.ID, false, "pending review")
		} else {
			s.auditLogin(r, &u.ID, false, "inactive")
		}
		writeErr(w, http.StatusUnauthorized, "邮箱或密码错误")
		return
	}
	ok, err := auth.VerifyPassword(u.PasswordHash, req.Password)
	if err != nil || !ok {
		s.limiter.fail(ip, now)
		s.auditLogin(r, &u.ID, false, "bad password")
		writeErr(w, http.StatusUnauthorized, "邮箱或密码错误")
		return
	}
	s.limiter.success(ip)

	// 安全管家:地理围栏校验(命中拦截并写审计)
	prefs, _ := s.store.GetUserPrefs(r.Context(), u.ID)
	if prefs != nil && prefs.LoginGeoFence != "" && !ipInFence(ip, prefs.LoginGeoFence) {
		s.auditLogin(r, &u.ID, false, "geo fence blocked")
		writeErr(w, http.StatusForbidden, "登录被阻止:该 IP 不在允许范围内(地理围栏)")
		return
	}

	s.auditLogin(r, &u.ID, true, "")

	// 安全管家:MFA 策略决定是否要求 2FA
	// off=不要求 2FA;always=每次要求;new_device=仅新设备要求(同 IP 信任期内免 2FA)
	require2FA := u.TotpEnabled
	if prefs != nil && u.TotpEnabled {
		switch prefs.MfaPolicy {
		case "off":
			require2FA = false
		case "new_device":
			trusted, err := s.store.HasTrustedIP(r.Context(), u.ID, ip, prefs.MfaTrustDays)
			if err == nil && trusted {
				require2FA = false
			}
			// always 或检查失败时保持 require2FA = true
		}
	}

	if require2FA {
		pre, err := s.issuer.Issue2FA(u.ID, req.Email)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "签发令牌失败")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"need_2fa": true, "pre_token": pre})
		return
	}

	// 管理端登录:必须拥有任意管理端权限,否则视为账号不存在
	if requireAdmin {
		perms := s.getPerms(r.Context(), u.ID)
		if !adminAccessAllowed(perms) {
			s.limiter.fail(ip, now)
			s.auditLogin(r, &u.ID, false, "no admin permission")
			writeErr(w, http.StatusUnauthorized, "账号不存在")
			return
		}
	}

	s.issueSession(w, r, u, domainName, req.DeviceID)
}

func adminAccessAllowed(perms permSet) bool { return len(perms) > 0 }

// issueSession 签发正式令牌对,登记会话记录并返回用户信息。
func (s *Server) issueSession(w http.ResponseWriter, r *http.Request, u *domain.User, domainName, deviceID string) {
	access, refresh, err := s.issuer.IssuePair(u.ID, u.Email(domainName), u.IsAdmin)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "签发令牌失败")
		return
	}
	// 解析 User-Agent
	uaStr := r.UserAgent()
	if len(uaStr) > 512 {
		uaStr = uaStr[:512]
	}
	uaInfo := ua.Parse(uaStr)

	// GeoIP 地理位置查询
	ip := s.clientIP(r)
	location := ""
	if s.geoipDB != nil {
		location = s.geoipDB.Lookup(ip)
	}

	// 生成设备名
	devName := uaInfo.ClientName
	if uaInfo.OSName != "" {
		if devName != "" {
			devName += " on " + uaInfo.OSName
		} else {
			devName = uaInfo.OSName
		}
	}

	// 会话登记:刷新令牌哈希落库,供设备列表与远程登出
	dev := store.DeviceInfo{
		DeviceID:   deviceID,
		DeviceName: devName,
		ClientType: uaInfo.ClientType,
		ClientName: uaInfo.ClientName,
		OSName:     uaInfo.OSName,
		Location:   location,
	}
	accessClaims, err := s.issuer.Verify(access)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "签发令牌失败")
		return
	}
	_, evicted, err := s.store.CreateSession(r.Context(), u.ID, store.HashToken(refresh), store.HashToken(accessClaims.JTI), dev, ip, uaStr, limitValueInt(u.MaxDevices, s.cfg.Limits.MaxDevices))
	if err != nil {
		// 会话登记失败:普通 API 要求会话存在,若仍返回令牌,客户端会“登录成功”后立刻连续 401;
		// 必须返回 500,且不把令牌交给客户端。
		s.logger.Error("登记会话失败", "user_id", u.ID, "error", err)
		writeErr(w, http.StatusInternalServerError, "登录失败,请稍后再试")
		return
	}
	writeJSON(w, http.StatusOK, loginResponse{
		Token:        access,
		RefreshToken: refresh,
		User: &userView{
			ID:                   u.ID,
			Email:                u.Email(domainName),
			DisplayName:          u.DisplayName,
			IsAdmin:              u.IsAdmin,
			TrustedEmailRequired: u.TrustedEmail == "",
		},
		EvictedSessions: evicted,
	})
}

// twoFARequest 是 2FA 动态码校验请求体。
type twoFARequest struct {
	PreToken string `json:"pre_token"`
	Code     string `json:"code"`
	DeviceID string `json:"device_id"` // 前端生成的设备 UUID
}

// handleTwoFA 用预令牌 + 动态码换取正式令牌对。
func (s *Server) handleTwoFA(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	now := time.Now()
	// 防 TOTP 暴力枚举:与登录共用同一 IP 限流器(失败计数/锁定)
	if !s.limiter.allow(ip, now) {
		writeErr(w, http.StatusTooManyRequests, "验证尝试过于频繁,请稍后再试")
		return
	}
	var req twoFARequest
	if err := decodeJSON(r, &req); err != nil || req.PreToken == "" || req.Code == "" {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	claims, err := s.issuer.Verify(req.PreToken)
	if err != nil || !auth.Is2FAToken(claims) {
		writeErr(w, http.StatusUnauthorized, "预令牌无效或已过期")
		return
	}
	u, domainName, err := s.store.GetUserByEmail(r.Context(), claims.Email)
	if err != nil || !u.TotpEnabled {
		writeErr(w, http.StatusUnauthorized, "用户未启用双因素认证")
		return
	}
	if !auth.VerifyTOTP(u.TotpSecret, req.Code) {
		// 动态码错误时尝试恢复码(一次性,存哈希)
		if ok, rErr := s.store.ConsumeRecoveryCode(r.Context(), u.ID, req.Code); !ok || rErr != nil {
			s.limiter.fail(ip, now)
			s.auditLogin(r, &u.ID, false, "bad 2fa code")
			writeErr(w, http.StatusUnauthorized, "动态码错误")
			return
		}
	}
	s.limiter.success(ip)
	s.auditLogin(r, &u.ID, true, "")
	s.issueSession(w, r, u, domainName, req.DeviceID)
}

// handleAdminTwoFA 管理端 2FA:动态码校验通过后再校验是否具备管理端权限。
func (s *Server) handleAdminTwoFA(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	now := time.Now()
	// 防 TOTP 暴力枚举:与登录共用同一 IP 限流器(失败计数/锁定)
	if !s.limiter.allow(ip, now) {
		writeErr(w, http.StatusTooManyRequests, "验证尝试过于频繁,请稍后再试")
		return
	}
	var req twoFARequest
	if err := decodeJSON(r, &req); err != nil || req.PreToken == "" || req.Code == "" {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	claims, err := s.issuer.Verify(req.PreToken)
	if err != nil || !auth.Is2FAToken(claims) {
		writeErr(w, http.StatusUnauthorized, "预令牌无效或已过期")
		return
	}
	u, domainName, err := s.store.GetUserByEmail(r.Context(), claims.Email)
	if err != nil || !u.TotpEnabled {
		writeErr(w, http.StatusUnauthorized, "用户未启用双因素认证")
		return
	}
	if !auth.VerifyTOTP(u.TotpSecret, req.Code) {
		if ok, rErr := s.store.ConsumeRecoveryCode(r.Context(), u.ID, req.Code); !ok || rErr != nil {
			s.limiter.fail(ip, now)
			s.auditLogin(r, &u.ID, false, "bad 2fa code")
			writeErr(w, http.StatusUnauthorized, "动态码错误")
			return
		}
	}
	s.limiter.success(ip)
	perms := s.getPerms(r.Context(), u.ID)
	if !adminAccessAllowed(perms) {
		s.auditLogin(r, &u.ID, false, "no admin permission")
		writeErr(w, http.StatusUnauthorized, "账号不存在")
		return
	}
	s.auditLogin(r, &u.ID, true, "")
	s.issueSession(w, r, u, domainName, req.DeviceID)
}

// refreshRequest 是刷新令牌请求体。
type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// handleRefresh 用刷新令牌换取新访问令牌与新的刷新令牌(轮换)。
// 会话已登记:刷新前校验令牌哈希在库且未撤销(远程登出后旧令牌失效);
// 刷新后旧刷新令牌立即失效,泄露的旧令牌无法重放。
func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if err := decodeJSON(r, &req); err != nil || req.RefreshToken == "" {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	valid, err := s.store.SessionValid(r.Context(), store.HashToken(req.RefreshToken))
	if err != nil || !valid {
		writeErr(w, http.StatusUnauthorized, "刷新令牌已失效,请重新登录")
		return
	}
	token, newRefresh, err := s.issuer.RefreshPair(req.RefreshToken)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "刷新令牌无效或已过期")
		return
	}
	// 轮换:会话登记替换为新哈希,旧令牌立即失效
	accessClaims, verr := s.issuer.Verify(token)
	if verr != nil {
		writeErr(w, http.StatusInternalServerError, "签发令牌失败")
		return
	}
	rotated, rerr := s.store.RotateSessionToken(r.Context(), store.HashToken(req.RefreshToken), store.HashToken(newRefresh), store.HashToken(accessClaims.JTI))
	if rerr != nil || !rotated {
		writeErr(w, http.StatusUnauthorized, "刷新令牌已失效,请重新登录")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": token, "refresh_token": newRefresh})
}

// handleLogout 登出:撤销当前会话(刷新令牌立即失效,防登出后被重放)。
// 幂等:会话已撤销时同样返回成功。
func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	c := claimsFrom(r)
	if c == nil {
		writeErr(w, http.StatusUnauthorized, "缺少访问令牌")
		return
	}
	if err := s.store.RevokeSessionByAccessJTI(r.Context(), c.UserID, store.HashToken(c.JTI)); err != nil {
		writeErr(w, http.StatusInternalServerError, "登出失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"logged_out": true})
}

// requireAuth 校验 Authorization: Bearer <token> 并注入载荷到上下文。
func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Header.Get("Authorization")
		token, ok := strings.CutPrefix(h, "Bearer ")
		if !ok || token == "" {
			writeErr(w, http.StatusUnauthorized, "缺少访问令牌")
			return
		}
		claims, err := s.issuer.Verify(token)
		if err != nil || !auth.IsAccessToken(claims) {
			writeErr(w, http.StatusUnauthorized, "访问令牌无效或已过期")
			return
		}
		valid, err := s.store.AccessSessionValid(r.Context(), claims.UserID, store.HashToken(claims.JTI))
		if err != nil || !valid {
			writeErr(w, http.StatusUnauthorized, "会话已失效,请重新登录")
			return
		}
		ctx := context.WithValue(r.Context(), claimsKey, claims)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// claimsFrom 从请求上下文取出认证载荷,未认证时返回 nil。
func claimsFrom(r *http.Request) *auth.Claims {
	if c, ok := r.Context().Value(claimsKey).(*auth.Claims); ok {
		return c
	}
	return nil
}

// handleMe 返回当前登录用户信息。
func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	c := claimsFrom(r)
	if c == nil {
		writeErr(w, http.StatusUnauthorized, "未认证")
		return
	}
	u, domainName, err := s.store.GetUserByEmail(r.Context(), c.Email)
	if err != nil {
		writeErr(w, http.StatusNotFound, "用户不存在")
		return
	}
	writeJSON(w, http.StatusOK, userView{
		ID:                   u.ID,
		Email:                u.Email(domainName),
		DisplayName:          u.DisplayName,
		IsAdmin:              u.IsAdmin,
		TrustedEmailRequired: u.TrustedEmail == "",
	})
}

// cleanDisplayName 清洗并校验用户显示名(注册/管理端创建与更新/个人中心共用):
// 去首尾空白、剔除 CR/LF(防未来接入邮件头时注入),长度上限 64 字符。
func cleanDisplayName(name string) (string, error) {
	name = strings.TrimSpace(name)
	name = strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' {
			return ' '
		}
		return r
	}, name)
	if len([]rune(name)) > 64 {
		return "", errors.New("显示名过长(最多 64 字符)")
	}
	return name, nil
}

// handleUpdateMe 更新当前用户个人资料(显示名,个人中心用)。
func (s *Server) handleUpdateMe(w http.ResponseWriter, r *http.Request) {
	c := claimsFrom(r)
	if c == nil {
		writeErr(w, http.StatusUnauthorized, "未认证")
		return
	}
	var req struct {
		DisplayName *string `json:"display_name"`
	}
	if err := decodeJSON(r, &req); err != nil || req.DisplayName == nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	name, err := cleanDisplayName(*req.DisplayName)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.UpdateUserDisplayName(r.Context(), c.UserID, c.UserID, name); err != nil {
		writeErr(w, http.StatusInternalServerError, "保存失败")
		return
	}
	u, domainName, err := s.store.GetUserByEmail(r.Context(), c.Email)
	if err != nil {
		writeErr(w, http.StatusNotFound, "用户不存在")
		return
	}
	writeJSON(w, http.StatusOK, userView{
		ID:                   u.ID,
		Email:                u.Email(domainName),
		DisplayName:          u.DisplayName,
		IsAdmin:              u.IsAdmin,
		TrustedEmailRequired: u.TrustedEmail == "",
	})
}

// handleDeleteMe verifies the current credentials and soft-deletes the account.
func (s *Server) handleDeleteMe(w http.ResponseWriter, r *http.Request) {
	c := claimsFrom(r)
	if c == nil {
		writeErr(w, http.StatusUnauthorized, "未认证")
		return
	}
	var req struct {
		Password     string `json:"password"`
		TOTPCode     string `json:"totp_code"`
		ConfirmEmail string `json:"confirm_email"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Password == "" ||
		!strings.EqualFold(strings.TrimSpace(req.ConfirmEmail), c.Email) {
		writeErr(w, http.StatusBadRequest, "请提供当前密码并输入完整邮箱确认")
		return
	}
	u, _, err := s.store.GetUserByEmail(r.Context(), c.Email)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "账户验证失败")
		return
	}
	ok, err := auth.VerifyPassword(u.PasswordHash, req.Password)
	if err != nil || !ok {
		writeErr(w, http.StatusUnauthorized, "账户密码错误")
		return
	}
	if u.TotpEnabled && !auth.VerifyTOTP(u.TotpSecret, strings.TrimSpace(req.TOTPCode)) {
		writeErr(w, http.StatusUnauthorized, "动态验证码错误")
		return
	}
	if err := s.store.DeleteOwnAccount(r.Context(), u.ID); err != nil {
		if errors.Is(err, store.ErrLastAdmin) {
			writeErr(w, http.StatusConflict, "最后一个有效管理员账户不能注销")
			return
		}
		s.logger.Error("注销账户失败", "user_id", u.ID, "error", err)
		writeErr(w, http.StatusInternalServerError, "注销账户失败")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// 供其他 handler 取当前用户 ID。
func currentUserID(r *http.Request) int64 {
	if c := claimsFrom(r); c != nil {
		return c.UserID
	}
	return 0
}

// 供其他 handler 取当前认证邮箱。
func emailFromClaims(r *http.Request) string {
	if c := claimsFrom(r); c != nil {
		return c.Email
	}
	return ""
}

// auditLogin 记录登录审计;失败时检测短时连续失败(10 分钟内 ≥5 次)
// 并发布 login_alert 事件(前端 SSE 提醒异常登录)。
func (s *Server) auditLogin(r *http.Request, userID *int64, success bool, reason string) {
	ua := r.UserAgent()
	if len(ua) > 512 {
		ua = ua[:512]
	}
	if err := s.store.RecordLoginAudit(r.Context(), userID, s.clientIP(r), ua, success, reason); err != nil {
		s.logger.Warn("记录登录审计失败", "error", err)
	}
	if !success && userID != nil && s.bus != nil {
		n, err := s.store.CountRecentLoginFailures(r.Context(), *userID, time.Now().Add(-10*time.Minute))
		if err == nil && n >= 5 {
			_ = s.store.CreateUserNotification(r.Context(), 0, *userID, "alert", "异常登录", "检测到多次登录失败", "")
			s.bus.Publish(events.Event{Type: events.TypeLoginAlert, UserID: *userID})
		}
	}
	if !success && s.metrics != nil {
		s.metrics.Inc("mawt_auth_failures_total", "登录认证失败次数(密码错误/动态码错误等)")
	}
}

// ipInFence 检查 IP 是否在地理围栏允许的 CIDR 段内(安全管家)。
// fenceJSON 为 JSON 数组(如 ["192.168.0.0/16","10.0.0.0/8"]);空数组或解析失败表示不限。
func ipInFence(ipStr, fenceJSON string) bool {
	var cidrs []string
	if err := json.Unmarshal([]byte(fenceJSON), &cidrs); err != nil {
		return true // 解析失败时不拦截(容错)
	}
	if len(cidrs) == 0 {
		return true // 空列表=不限
	}
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return false // IP 无效时拒绝
	}
	for _, cidr := range cidrs {
		_, network, err := net.ParseCIDR(cidr)
		if err != nil {
			continue
		}
		if network.Contains(ip) {
			return true
		}
	}
	return false
}
