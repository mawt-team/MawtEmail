package auth

import "testing"

// TestAllPermissionModulesUnique 权限码注册表必须全局唯一。
func TestAllPermissionModulesUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, m := range AllPermissionModules() {
		if m.Module == "" {
			t.Fatalf("模块名为空")
		}
		for _, c := range m.Codes {
			if seen[c] {
				t.Fatalf("权限码重复: %s", c)
			}
			seen[c] = true
		}
	}
	if len(seen) != len(AllPermissionCodes()) {
		t.Fatalf("平铺权限码数量不一致")
	}
}

// TestScopedPermissionRegistry 每个权限码要么支持域级作用域,要么为全局权限。
func TestScopedPermissionRegistry(t *testing.T) {
	for _, c := range AllPermissionCodes() {
		if c == "" {
			t.Fatal("存在空权限码")
		}
		// 仅验证分类函数可被调用且不 panic;覆盖关系由各权限码显式列出
		_ = ScopedPermission(c)
	}
}

// TestBuiltinRolesSuperAdmin 超级管理员必须包含全部权限码(安全不变量)。
func TestBuiltinRolesSuperAdmin(t *testing.T) {
	roles := BuiltinRoles()
	all := AllPermissionCodes()
	got := map[string]bool{}
	var super *BuiltinRole
	for i := range roles {
		if roles[i].Code == "super_admin" {
			super = &roles[i]
		}
	}
	if super == nil {
		t.Fatal("缺少 super_admin 内置角色")
	}
	for _, p := range super.Permissions {
		got[p] = true
	}
	for _, c := range all {
		if !got[c] {
			t.Fatalf("super_admin 缺少权限码 %s", c)
		}
	}
}

// TestBuiltinRolesSeedCodes 内置角色编码须与 021_rbac.sql 播种保持一致。
func TestBuiltinRolesSeedCodes(t *testing.T) {
	roles := BuiltinRoles()
	if len(roles) != 3 {
		t.Fatalf("内置角色应为 3 个, got %d", len(roles))
	}
	expected := map[string]bool{"super_admin": true, "domain_admin": true, "auditor": true}
	for _, r := range roles {
		if !expected[r.Code] {
			t.Fatalf("未知内置角色编码 %q", r.Code)
		}
		if r.Name == "" || r.Description == "" {
			t.Fatalf("内置角色 %s 缺少名称或描述", r.Code)
		}
	}
}
