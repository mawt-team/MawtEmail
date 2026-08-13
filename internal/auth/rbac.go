package auth

// RBAC 权限点注册表(代码内静态清单)。
// 权限点不落库:新增功能只需在此追加常量,无需数据库迁移;
// 动态性体现在角色(roles)与用户-角色绑定(user_roles)完全可配。
// 权限码约定:模块名.操作(read=查看 / write=管理 / 其他语义后缀)。

const (
	PermDomainsRead    = "domains.read"
	PermDomainsWrite   = "domains.write"
	PermUsersRead      = "users.read"
	PermUsersWrite     = "users.write"
	PermUsersLifecycle = "users.lifecycle" // 恢复软删用户、禁用 2FA 等生命周期操作
	PermAliasesRead    = "aliases.read"
	PermAliasesWrite   = "aliases.write"
	PermListsRead      = "lists.read"
	PermListsWrite     = "lists.write"
	PermOutboxRead     = "outbox.read"
	PermOutboxWrite    = "outbox.write" // 重试/撤回/批量操作
	PermDMARCRead      = "dmarc.read"
	PermAuditRead      = "audit.read"
	PermAuditUnlock    = "audit.unlock" // 解锁被限流锁定的 IP
	PermSystemRead     = "system.read"  // 系统状态与指标
	PermSystemWrite    = "system.write" // 系统设置(注册/人机验证/通知模板)
	PermRolesRead      = "roles.read"
	PermRolesWrite     = "roles.write" // 角色与授权管理
	PermReviewRead     = "review.read" // 邮件审查(读前仍强制写审查审计)
)

// PermissionModule 是权限注册表中的一个模块分组(供管理端按模块渲染勾选矩阵)。
type PermissionModule struct {
	Module string   `json:"module"`
	Codes  []string `json:"codes"`
}

// AllPermissionModules 返回全部权限点(按模块分组,顺序即管理端展示顺序)。
func AllPermissionModules() []PermissionModule {
	return []PermissionModule{
		{Module: "domains", Codes: []string{PermDomainsRead, PermDomainsWrite}},
		{Module: "users", Codes: []string{PermUsersRead, PermUsersWrite, PermUsersLifecycle}},
		{Module: "aliases", Codes: []string{PermAliasesRead, PermAliasesWrite}},
		{Module: "lists", Codes: []string{PermListsRead, PermListsWrite}},
		{Module: "outbox", Codes: []string{PermOutboxRead, PermOutboxWrite}},
		{Module: "dmarc", Codes: []string{PermDMARCRead}},
		{Module: "audit", Codes: []string{PermAuditRead, PermAuditUnlock}},
		{Module: "system", Codes: []string{PermSystemRead, PermSystemWrite}},
		{Module: "roles", Codes: []string{PermRolesRead, PermRolesWrite}},
		{Module: "review", Codes: []string{PermReviewRead}},
	}
}

// AllPermissionCodes 返回全部权限码(平铺)。
func AllPermissionCodes() []string {
	var codes []string
	for _, m := range AllPermissionModules() {
		codes = append(codes, m.Codes...)
	}
	return codes
}

// ScopedPermission 判断权限码是否支持域级作用域:
// 支持时,绑定中的 domain_id>0 对该权限有效(数据范围隔离);
// 不支持时,域级绑定一律忽略,仅全局绑定(domain_id=0)生效。
func ScopedPermission(code string) bool {
	switch code {
	case PermDomainsRead, PermUsersRead, PermUsersWrite, PermUsersLifecycle,
		PermAliasesRead, PermAliasesWrite, PermListsRead, PermListsWrite,
		PermReviewRead:
		return true
	}
	return false
}

// BuiltinRole 是内置角色模板(名称/描述与 migrations/021_rbac.sql 播种保持一致)。
type BuiltinRole struct {
	Code        string
	Name        string
	Description string
	Permissions []string
}

// BuiltinRoles 返回内置角色定义。super_admin 恒为全量权限;
// domain_admin 与 auditor 为模板,管理员可调整其权限(启动同步只增不删)。
func BuiltinRoles() []BuiltinRole {
	all := AllPermissionCodes()
	return []BuiltinRole{
		{
			Code:        "super_admin",
			Name:        "超级管理员",
			Description: "全局全部权限,由旧 is_admin 管理员自动迁移",
			Permissions: all,
		},
		{
			Code:        "domain_admin",
			Name:        "域管理员",
			Description: "仅管理绑定域的用户/别名/邮件组",
			Permissions: []string{
				PermDomainsRead, PermUsersRead, PermUsersWrite, PermUsersLifecycle,
				PermAliasesRead, PermAliasesWrite, PermListsRead, PermListsWrite,
			},
		},
		{
			Code:        "auditor",
			Name:        "审计员",
			Description: "全局只读与审计权限",
			Permissions: []string{
				PermDomainsRead, PermUsersRead, PermOutboxRead, PermDMARCRead,
				PermAuditRead, PermReviewRead,
			},
		},
	}
}
