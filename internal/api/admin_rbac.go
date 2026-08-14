package api

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/mawtemail/mawtemail/internal/auth"
	"github.com/mawtemail/mawtemail/internal/store"
)

// permCtxKey 是请求上下文中权限集键。
const permCtxKey ctxKey = 1

// permTTL 是权限缓存有效期(角色变更接口会主动失效整表,单实例部署前提)。
const permTTL = 30 * time.Second

// roleCodeRe 校验角色编码:小写字母/数字/下划线,2-32 位。
var roleCodeRe = regexp.MustCompile(`^[a-z][a-z0-9_]{1,31}$`)

// permSet 是当前请求的权限集:权限码 → 授权域 ID 列表(含 0=全局)。
type permSet map[string][]int64

// Has 是否拥有该权限(任意作用域)。
func (p permSet) Has(code string) bool {
	_, ok := p[code]
	return ok
}

// Global 是否以全局作用域(domain_id=0)拥有该权限。
func (p permSet) Global(code string) bool {
	for _, d := range p[code] {
		if d == 0 {
			return true
		}
	}
	return false
}

// ForDomain 是否拥有该权限且可访问指定域(全局绑定或该域绑定)。
func (p permSet) ForDomain(code string, domainID int64) bool {
	for _, d := range p[code] {
		if d == 0 || d == domainID {
			return true
		}
	}
	return false
}

// permCacheEntry 是单个用户的权限缓存项。
type permCacheEntry struct {
	perms    permSet
	loadedAt time.Time
}

// permCache 是权限集的内存缓存(单实例,TTL 30s)。
type permCache struct {
	mu      sync.Mutex
	entries map[int64]permCacheEntry
}

func newPermCache() *permCache {
	return &permCache{entries: make(map[int64]permCacheEntry)}
}

func (c *permCache) get(userID int64) (permSet, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[userID]
	if !ok || time.Since(e.loadedAt) > permTTL {
		delete(c.entries, userID)
		return nil, false
	}
	return e.perms, true
}

func (c *permCache) set(userID int64, perms permSet) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[userID] = permCacheEntry{perms: perms, loadedAt: time.Now()}
}

// invalidateAll 清空全部缓存(角色/绑定变更后调用,保证变更立即生效)。
func (c *permCache) invalidateAll() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = make(map[int64]permCacheEntry)
}

// loadPerms 加载当前用户权限集到请求上下文(管理端路由入口)。
func (s *Server) loadPerms(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		perms := s.getPerms(r.Context(), currentUserID(r))
		ctx := context.WithValue(r.Context(), permCtxKey, perms)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// requirePerm 校验权限码,无权限返回 403。用法:路由外包 requirePerm("users.write", handler)。
func (s *Server) requirePerm(code string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !permsFrom(r).Has(code) {
			writeErr(w, http.StatusForbidden, "无权限执行该操作")
			return
		}
		next(w, r)
	}
}

// permsFrom 从请求上下文取出权限集,未加载时返回空集。
func permsFrom(r *http.Request) permSet {
	if p, ok := r.Context().Value(permCtxKey).(permSet); ok {
		return p
	}
	return permSet{}
}

// requireDomainAccess 校验对指定域的访问权(全局绑定或绑定域),越权返回 403。
func (s *Server) requireDomainAccess(w http.ResponseWriter, r *http.Request, code string, domainID int64) bool {
	if permsFrom(r).ForDomain(code, domainID) {
		return true
	}
	writeErr(w, http.StatusForbidden, "无权访问该域的数据")
	return false
}

// getPerms 取用户权限集(带缓存);无任何绑定但 is_admin 的存量账号按超级管理员兼容回退。
func (s *Server) getPerms(ctx context.Context, userID int64) permSet {
	if p, ok := s.permCache.get(userID); ok {
		return p
	}
	bs, err := s.store.LoadUserPermissions(ctx, userID)
	perms := make(permSet)
	if err == nil {
		for _, b := range bs {
			// 不支持域级作用域的权限仅认可全局绑定,域级绑定忽略
			if b.DomainID != 0 && !auth.ScopedPermission(b.Permission) {
				continue
			}
			perms[b.Permission] = append(perms[b.Permission], b.DomainID)
		}
	}
	// 兼容回退:旧 is_admin 账号(迁移播种遗漏或绑定被移除)按超级管理员处理
	if len(perms) == 0 {
		u, uerr := s.store.GetUserByID(ctx, userID)
		if uerr == nil && u.IsAdmin {
			perms = allPermsGlobal()
		}
	}
	s.permCache.set(userID, perms)
	return perms
}

// allPermsGlobal 返回全部权限码 × 全局作用域。
func allPermsGlobal() permSet {
	p := make(permSet, 19)
	for _, code := range auth.AllPermissionCodes() {
		p[code] = []int64{0}
	}
	return p
}

// handleMyPermissions 返回当前用户的权限码与可访问域列表(管理端导航裁剪用)。
func (s *Server) handleMyPermissions(w http.ResponseWriter, r *http.Request) {
	perms := s.getPerms(r.Context(), currentUserID(r))
	codes := []string{}
	domains := []int64{}
	seen := map[int64]bool{}
	for code, ds := range perms {
		codes = append(codes, code)
		for _, d := range ds {
			if d != 0 && !seen[d] {
				seen[d] = true
				domains = append(domains, d)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"permissions": codes,
		"domains":     domains,
	})
}

// handleAdminListRoles 返回全部角色(含聚合权限码)。
func (s *Server) handleAdminListRoles(w http.ResponseWriter, r *http.Request) {
	roles, err := s.store.ListRoles(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询角色失败")
		return
	}
	writeList(w, roles)
}

// handleAdminListPermissions 返回权限点注册表(按模块分组,角色编辑勾选矩阵用)。
func (s *Server) handleAdminListPermissions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"modules": auth.AllPermissionModules(),
	})
}

// handleAdminCreateRole 创建自定义角色。
func (s *Server) handleAdminCreateRole(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code        string   `json:"code"`
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Permissions []string `json:"permissions"`
	}
	if err := decodeJSON(r, &req); err != nil || !roleCodeRe.MatchString(req.Code) || req.Name == "" {
		writeErr(w, http.StatusBadRequest, "角色编码需为小写字母/数字/下划线且名称不能为空")
		return
	}
	if !validPermissionCodes(req.Permissions) {
		writeErr(w, http.StatusBadRequest, "包含未知权限码")
		return
	}
	role, err := s.store.CreateRole(r.Context(), currentUserID(r), &store.Role{
		Code:        req.Code,
		Name:        req.Name,
		Description: req.Description,
		Permissions: req.Permissions,
	})
	if err == store.ErrConflict {
		writeErr(w, http.StatusConflict, "角色编码已存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建角色失败")
		return
	}
	s.permCache.invalidateAll()
	writeJSON(w, http.StatusOK, role)
}

// handleAdminUpdateRole 更新角色名称/描述与权限点(内置角色同样允许调权限,不可删)。
func (s *Server) handleAdminUpdateRole(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的角色 ID")
		return
	}
	var req struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Permissions []string `json:"permissions"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Name == "" {
		writeErr(w, http.StatusBadRequest, "角色名称不能为空")
		return
	}
	if !validPermissionCodes(req.Permissions) {
		writeErr(w, http.StatusBadRequest, "包含未知权限码")
		return
	}
	if err := s.store.UpdateRole(r.Context(), currentUserID(r), id, req.Name, req.Description, req.Permissions); err != nil {
		if err == store.ErrNotFound {
			writeErr(w, http.StatusNotFound, "角色不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "更新角色失败")
		return
	}
	s.permCache.invalidateAll()
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}

// handleAdminDeleteRole 删除自定义角色(内置角色受保护)。
func (s *Server) handleAdminDeleteRole(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的角色 ID")
		return
	}
	if err := s.store.DeleteRole(r.Context(), currentUserID(r), id); err != nil {
		switch err {
		case store.ErrNotFound:
			writeErr(w, http.StatusNotFound, "角色不存在")
		case store.ErrBuiltinProtected:
			writeErr(w, http.StatusForbidden, "内置角色不可删除")
		default:
			writeErr(w, http.StatusInternalServerError, "删除角色失败")
		}
		return
	}
	s.permCache.invalidateAll()
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// handleAdminListUserRoles 返回指定用户的角色绑定。
func (s *Server) handleAdminListUserRoles(w http.ResponseWriter, r *http.Request) {
	userID, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的用户 ID")
		return
	}
	bs, err := s.store.ListUserRoleBindings(r.Context(), userID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询角色绑定失败")
		return
	}
	writeItems(w, bs)
}

// handleAdminAddUserRole 为用户添加角色绑定(可带域级作用域)。
// 提权防护:被授予角色的权限集必须是授予者自身权限集的子集,且作用域受授予者作用域约束,
// 防止 roles.write 持有者自我提权到 super_admin(与 admin.go 创建用户的 is_admin 防护对齐)。
func (s *Server) handleAdminAddUserRole(w http.ResponseWriter, r *http.Request) {
	userID, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的用户 ID")
		return
	}
	var req struct {
		RoleID   int64 `json:"role_id"`
		DomainID int64 `json:"domain_id"` // 0=全局
	}
	if err := decodeJSON(r, &req); err != nil || req.RoleID <= 0 || req.DomainID < 0 {
		writeErr(w, http.StatusBadRequest, "请提供角色与作用域")
		return
	}
	// 提权防护:目标角色权限必须是授予者权限的子集(含作用域)
	role, err := s.store.GetRoleByID(r.Context(), req.RoleID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "角色不存在")
		return
	}
	actorPerms := permsFrom(r)
	for _, code := range role.Permissions {
		if req.DomainID == 0 {
			if !actorPerms.Global(code) {
				writeErr(w, http.StatusForbidden, "无权授予超出自身权限范围的全局角色")
				return
			}
		} else if !actorPerms.ForDomain(code, req.DomainID) {
			writeErr(w, http.StatusForbidden, "无权授予超出自身权限范围的角色")
			return
		}
	}
	if err := s.store.AddUserRoleBinding(r.Context(), currentUserID(r), userID, req.RoleID, req.DomainID); err != nil {
		switch err {
		case store.ErrConflict:
			writeErr(w, http.StatusConflict, "该绑定已存在")
		case store.ErrNotFound:
			writeErr(w, http.StatusNotFound, "角色或用户不存在")
		default:
			writeErr(w, http.StatusInternalServerError, "添加绑定失败")
		}
		return
	}
	s.permCache.invalidateAll()
	writeJSON(w, http.StatusOK, map[string]bool{"added": true})
}

// handleAdminRemoveUserRole 解除用户角色绑定。
func (s *Server) handleAdminRemoveUserRole(w http.ResponseWriter, r *http.Request) {
	bindingID, err := parseID(r, "bindingId")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的绑定 ID")
		return
	}
	if err := s.store.RemoveUserRoleBinding(r.Context(), currentUserID(r), bindingID); err != nil {
		if err == store.ErrNotFound {
			writeErr(w, http.StatusNotFound, "绑定不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "解除绑定失败")
		return
	}
	s.permCache.invalidateAll()
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// validPermissionCodes 校验权限码清单均为注册表中的合法码。
func validPermissionCodes(codes []string) bool {
	valid := map[string]bool{}
	for _, c := range auth.AllPermissionCodes() {
		valid[c] = true
	}
	for _, c := range codes {
		if !valid[c] {
			return false
		}
	}
	return true
}

// parseID 解析路径参数为 int64。
func parseID(r *http.Request, name string) (int64, error) {
	return strconv.ParseInt(r.PathValue(name), 10, 64)
}
