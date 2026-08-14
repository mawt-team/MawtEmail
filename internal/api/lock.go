package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/auth"
)

// handleLockStatus 返回安全锁启用状态(不返回哈希)。
func (s *Server) handleLockStatus(w http.ResponseWriter, r *http.Request) {
	h, err := s.store.GetLockHash(r.Context(), currentUserID(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询安全锁失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"enabled": h != ""})
}

// handleLockSet 开启安全锁密码(argon2id 哈希存储)。
func (s *Server) handleLockSet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil || len(req.Password) < 6 {
		writeErr(w, http.StatusBadRequest, "密码至少 6 位")
		return
	}
	if err := s.setLockHash(w, r, req.Password); err != nil {
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleLockChange 修改安全锁密码:校验旧密码后设置新哈希。
func (s *Server) handleLockChange(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if err := decodeJSON(r, &req); err != nil || req.OldPassword == "" || len(req.NewPassword) < 6 {
		writeErr(w, http.StatusBadRequest, "请提供旧密码,新密码至少 6 位")
		return
	}
	uid := currentUserID(r)
	h, err := s.store.GetLockHash(r.Context(), uid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询安全锁失败")
		return
	}
	if h == "" {
		writeErr(w, http.StatusBadRequest, "尚未设置安全锁")
		return
	}
	ok, verr := auth.VerifyPassword([]byte(h), req.OldPassword)
	if verr != nil || !ok {
		writeErr(w, http.StatusUnauthorized, "安全锁密码错误")
		return
	}
	if err := s.setLockHash(w, r, req.NewPassword); err != nil {
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleLockReset 忘记安全锁密码:用邮箱账户密码验证身份后重置新锁密码。
func (s *Server) handleLockReset(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email       string `json:"email"`
		Password    string `json:"password"`
		NewPassword string `json:"new_password"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Password == "" || len(req.NewPassword) < 6 {
		writeErr(w, http.StatusBadRequest, "请提供账户密码,新锁密码至少 6 位")
		return
	}
	// 仅允许重置当前登录账号的安全锁:邮箱必须与会话一致
	email := emailFromClaims(r)
	if req.Email != "" && !strings.EqualFold(strings.TrimSpace(req.Email), email) {
		writeErr(w, http.StatusForbidden, "只能重置当前账号的安全锁")
		return
	}
	u, _, err := s.store.GetUserByEmail(r.Context(), email)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "账户验证失败")
		return
	}
	ok, verr := auth.VerifyPassword(u.PasswordHash, req.Password)
	if verr != nil || !ok {
		writeErr(w, http.StatusUnauthorized, "账户密码错误")
		return
	}
	if err := s.setLockHash(w, r, req.NewPassword); err != nil {
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// setLockHash 写入新锁哈希(公共路径:设置/修改/重置;长度校验由各调用方完成)。
func (s *Server) setLockHash(w http.ResponseWriter, r *http.Request, password string) error {
	hash, err := auth.HashPassword(password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "哈希失败")
		return err
	}
	uid := currentUserID(r)
	if err := s.store.SetLockHash(r.Context(), uid, uid, string(hash)); err != nil {
		writeErr(w, http.StatusInternalServerError, "设置安全锁失败")
		return err
	}
	return nil
}

// handleLockVerify 校验安全锁密码(前端解锁层调用)。
func (s *Server) handleLockVerify(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	h, err := s.store.GetLockHash(r.Context(), currentUserID(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询安全锁失败")
		return
	}
	if h == "" {
		s.grantMailUnlock(r)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	ok, err := auth.VerifyPassword([]byte(h), req.Password)
	if err != nil || !ok {
		writeErr(w, http.StatusForbidden, "安全锁密码错误")
		return
	}
	s.grantMailUnlock(r)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

const mailUnlockTTL = 15 * time.Minute

func unlockGrantKey(r *http.Request) string {
	c := claimsFrom(r)
	if c == nil || c.JTI == "" {
		return ""
	}
	return fmt.Sprintf("%d:%s", c.UserID, c.JTI)
}

func (s *Server) grantMailUnlock(r *http.Request) {
	key := unlockGrantKey(r)
	if key == "" {
		return
	}
	s.unlockMu.Lock()
	s.unlockGrants[key] = time.Now().Add(mailUnlockTTL)
	s.unlockMu.Unlock()
}

func (s *Server) hasMailUnlock(r *http.Request) bool {
	key := unlockGrantKey(r)
	if key == "" {
		return false
	}
	now := time.Now()
	s.unlockMu.Lock()
	defer s.unlockMu.Unlock()
	expires, ok := s.unlockGrants[key]
	if !ok || !expires.After(now) {
		delete(s.unlockGrants, key)
		return false
	}
	return true
}

func (s *Server) requireMailUnlock(w http.ResponseWriter, r *http.Request, mailID int64) bool {
	locked, err := s.store.MailRequiresUnlock(r.Context(), currentUserID(r), mailID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "检查邮件安全规则失败")
		return false
	}
	if locked && !s.hasMailUnlock(r) {
		writeErr(w, http.StatusLocked, "邮件已锁定,请先验证安全锁")
		return false
	}
	return true
}

// handleLockClear 关闭安全锁:须校验当前锁密码(忘记密码走 /lock/reset)。
func (s *Server) handleLockClear(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Password == "" {
		writeErr(w, http.StatusBadRequest, "请提供安全锁密码")
		return
	}
	uid := currentUserID(r)
	h, err := s.store.GetLockHash(r.Context(), uid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询安全锁失败")
		return
	}
	if h == "" {
		writeErr(w, http.StatusBadRequest, "尚未设置安全锁")
		return
	}
	ok, verr := auth.VerifyPassword([]byte(h), req.Password)
	if verr != nil || !ok {
		writeErr(w, http.StatusUnauthorized, "安全锁密码错误")
		return
	}
	if err := s.store.SetLockHash(r.Context(), uid, uid, ""); err != nil {
		writeErr(w, http.StatusInternalServerError, "清除安全锁失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
