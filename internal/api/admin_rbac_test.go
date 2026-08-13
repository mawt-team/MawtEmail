package api

import (
	"testing"
	"time"

	"github.com/mawtemail/mawtemail/internal/auth"
)

// TestPermSetHas 权限码命中判断。
func TestPermSetHas(t *testing.T) {
	p := permSet{"users.read": {0}}
	if !p.Has("users.read") {
		t.Fatal("应命中 users.read")
	}
	if p.Has("users.write") {
		t.Fatal("不应命中 users.write")
	}
	if (permSet{}).Has("users.read") {
		t.Fatal("空权限集不应命中")
	}
}

// TestPermSetGlobal 全局作用域判断。
func TestPermSetGlobal(t *testing.T) {
	p := permSet{"outbox.read": {0}, "users.read": {3, 5}}
	if !p.Global("outbox.read") {
		t.Fatal("全局绑定应命中 Global")
	}
	if p.Global("users.read") {
		t.Fatal("仅域级绑定不应命中 Global")
	}
	if p.Global("domains.read") {
		t.Fatal("未授权权限不应命中 Global")
	}
}

// TestPermSetForDomain 域级访问判断:全局绑定或指定域绑定均放行。
func TestPermSetForDomain(t *testing.T) {
	p := permSet{
		"users.write": {0},
		"aliases.write": {3},
	}
	if !p.ForDomain("users.write", 7) {
		t.Fatal("全局绑定应放行任意域")
	}
	if !p.ForDomain("aliases.write", 3) {
		t.Fatal("绑定域应放行")
	}
	if p.ForDomain("aliases.write", 5) {
		t.Fatal("未绑定域不应放行")
	}
	if p.ForDomain("lists.write", 3) {
		t.Fatal("未授权权限不应放行")
	}
}

// TestPermCacheSetGet 缓存命中与失效。
func TestPermCacheSetGet(t *testing.T) {
	c := newPermCache()
	perms := permSet{"system.read": {0}}
	c.set(1, perms)

	got, ok := c.get(1)
	if !ok || !got.Has("system.read") {
		t.Fatal("缓存应命中")
	}
	if _, ok := c.get(2); ok {
		t.Fatal("未缓存的用户不应命中")
	}
}

// TestPermCacheTTLExpiry 超过 TTL 的缓存条目自动失效。
func TestPermCacheTTLExpiry(t *testing.T) {
	c := newPermCache()
	c.set(1, permSet{"system.read": {0}})

	// 回拨 loadedAt 模拟过期
	c.mu.Lock()
	e := c.entries[1]
	e.loadedAt = time.Now().Add(-permTTL - time.Second)
	c.entries[1] = e
	c.mu.Unlock()

	if _, ok := c.get(1); ok {
		t.Fatal("过期缓存应失效")
	}
}

// TestPermCacheInvalidateAll 角色/绑定变更后整表失效。
func TestPermCacheInvalidateAll(t *testing.T) {
	c := newPermCache()
	c.set(1, permSet{"users.read": {0}})
	c.set(2, permSet{"users.read": {0}})
	c.invalidateAll()
	if _, ok := c.get(1); ok {
		t.Fatal("失效后不应命中用户 1")
	}
	if _, ok := c.get(2); ok {
		t.Fatal("失效后不应命中用户 2")
	}
}

// TestValidPermissionCodes 权限码白名单校验。
func TestValidPermissionCodes(t *testing.T) {
	if !validPermissionCodes([]string{"users.read", "roles.write"}) {
		t.Fatal("合法权限码应通过")
	}
	if !validPermissionCodes(nil) {
		t.Fatal("空清单应通过")
	}
	if validPermissionCodes([]string{"users.read", "hack.perm"}) {
		t.Fatal("未知权限码应拒绝")
	}
}

// TestAllPermsGlobal 全量全局权限集应覆盖注册表全部权限码。
func TestAllPermsGlobal(t *testing.T) {
	p := allPermsGlobal()
	for _, code := range auth.AllPermissionCodes() {
		if !p.Global(code) {
			t.Fatalf("全量权限集缺少 %s", code)
		}
	}
}
