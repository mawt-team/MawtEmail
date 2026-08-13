package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mawtemail/mawtemail/internal/auth"
)

// ErrBuiltinProtected 表示内置角色受保护,不可删除。
var ErrBuiltinProtected = errors.New("内置角色不可删除")

// Role 是 RBAC 角色(含聚合权限码)。
type Role struct {
	ID          int64     `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	IsBuiltin   bool      `json:"is_builtin"`
	Permissions []string  `json:"permissions"`
	CreatedAt   time.Time `json:"created_at"`
}

// UserRoleBinding 是用户-角色绑定(domain_id=0 表示全局生效)。
type UserRoleBinding struct {
	ID         int64  `json:"id"`
	UserID     int64  `json:"user_id"`
	RoleID     int64  `json:"role_id"`
	RoleCode   string `json:"role_code"`
	RoleName   string `json:"role_name"`
	DomainID   int64  `json:"domain_id"` // 0=全局;非 0=仅对该域生效
	DomainName string `json:"domain_name,omitempty"`
}

// PermissionBinding 是一次权限授予:permission 授予到 domainID(0=全局)。
type PermissionBinding struct {
	Permission string `json:"permission"`
	DomainID   int64  `json:"domain_id"`
}

// roleRow 是 roles 与聚合权限的查询行。
type roleRow struct {
	ID          int64
	Code        string
	Name        string
	Description string
	IsBuiltin   bool
	Permissions []string
	CreatedAt   time.Time
}

const roleSelect = `
	SELECT r.id, r.code, r.name, r.description, r.is_builtin, r.created_at,
	       COALESCE((SELECT array_agg(rp.permission ORDER BY rp.permission)
	                 FROM role_permissions rp WHERE rp.role_id = r.id AND NOT rp.is_deleted), '{}')
	FROM roles r`

func scanRole(row pgx.Row) (*Role, error) {
	var r roleRow
	if err := row.Scan(&r.ID, &r.Code, &r.Name, &r.Description, &r.IsBuiltin, &r.CreatedAt, &r.Permissions); err != nil {
		return nil, err
	}
	return &Role{
		ID:          r.ID,
		Code:        r.Code,
		Name:        r.Name,
		Description: r.Description,
		IsBuiltin:   r.IsBuiltin,
		Permissions: r.Permissions,
		CreatedAt:   r.CreatedAt,
	}, nil
}

// ListRoles 返回全部角色(内置在前,含聚合权限码)。
func (s *Store) ListRoles(ctx context.Context) ([]Role, error) {
	rows, err := s.pool.Query(ctx, roleSelect+` WHERE NOT r.is_deleted ORDER BY r.is_builtin DESC, r.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Role{} // 空结果返回空数组而非 null
	for rows.Next() {
		r, err := scanRole(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// GetRoleByID 按 ID 查询角色(含聚合权限码)。
func (s *Store) GetRoleByID(ctx context.Context, id int64) (*Role, error) {
	r, err := scanRole(s.pool.QueryRow(ctx, roleSelect+` WHERE r.id = $1 AND NOT r.is_deleted`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return r, nil
}

// GetRoleByCode 按编码查询角色(含聚合权限码)。
func (s *Store) GetRoleByCode(ctx context.Context, code string) (*Role, error) {
	r, err := scanRole(s.pool.QueryRow(ctx, roleSelect+` WHERE r.code = $1 AND NOT r.is_deleted`, code))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return r, nil
}

// CreateRole 创建自定义角色并授予权限点。actor 为操作人。
func (s *Store) CreateRole(ctx context.Context, actor int64, r *Role) (*Role, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	err = tx.QueryRow(ctx, `
		INSERT INTO roles (code, name, description, is_builtin, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $5)
		RETURNING id, code, name, description, is_builtin, created_at`,
		r.Code, r.Name, r.Description, r.IsBuiltin, actor,
	).Scan(&r.ID, &r.Code, &r.Name, &r.Description, &r.IsBuiltin, &r.CreatedAt)
	if err != nil {
		return nil, translateErr(err)
	}
	if err := s.replaceRolePermissions(ctx, tx, r.ID, r.Permissions, actor); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r, nil
}

// UpdateRole 更新角色名称/描述并整体替换权限点(内置角色同样允许调整权限)。
// actor 为操作人。返回是否命中记录。
func (s *Store) UpdateRole(ctx context.Context, actor, id int64, name, description string, perms []string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	res, err := tx.Exec(ctx,
		`UPDATE roles SET name = $2, description = $3, updated_by = $4, updated_at = now()
		 WHERE id = $1 AND NOT is_deleted`, id, name, description, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := s.replaceRolePermissions(ctx, tx, id, perms, actor); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// DeleteRole 软删除角色并级联软删其权限点与用户绑定;内置角色受保护。actor 为操作人。
func (s *Store) DeleteRole(ctx context.Context, actor, id int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var isBuiltin bool
	if err := tx.QueryRow(ctx,
		`SELECT is_builtin FROM roles WHERE id = $1 AND NOT is_deleted`, id).Scan(&isBuiltin); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if isBuiltin {
		return ErrBuiltinProtected
	}
	for _, table := range []string{"role_permissions", "user_roles"} {
		if _, err := tx.Exec(ctx,
			`UPDATE `+table+` SET is_deleted = TRUE, deleted_by = $2, deleted_at = now(),
			 updated_by = $2, updated_at = now() WHERE role_id = $1 AND NOT is_deleted`, id, actor); err != nil {
			return err
		}
	}
	res, err := tx.Exec(ctx,
		`UPDATE roles SET is_deleted = TRUE, deleted_by = $2, deleted_at = now(),
		 updated_by = $2, updated_at = now() WHERE id = $1 AND NOT is_deleted`, id, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return tx.Commit(ctx)
}

// replaceRolePermissions 在事务内软删旧权限点并写入新清单。
func (s *Store) replaceRolePermissions(ctx context.Context, tx pgx.Tx, roleID int64, perms []string, actor int64) error {
	if _, err := tx.Exec(ctx,
		`UPDATE role_permissions SET is_deleted = TRUE, deleted_by = $2, deleted_at = now(),
		 updated_by = $2, updated_at = now() WHERE role_id = $1 AND NOT is_deleted`, roleID, actor); err != nil {
		return err
	}
	for _, p := range perms {
		if _, err := tx.Exec(ctx,
			`INSERT INTO role_permissions (role_id, permission, created_by, updated_by)
			 VALUES ($1, $2, $3, $3)
			 ON CONFLICT (role_id, permission) WHERE NOT is_deleted DO NOTHING`,
			roleID, p, actor); err != nil {
			return err
		}
	}
	return nil
}

// ListUserRoleBindings 返回指定用户的全部角色绑定(含角色与作用域域信息)。
func (s *Store) ListUserRoleBindings(ctx context.Context, userID int64) ([]UserRoleBinding, error) {
	return s.listUserRoleBindings(ctx, true, userID)
}

// ListUserRoleBindingsByDomain 返回指定域下全部用户的角色绑定(用户表角色列用)。
func (s *Store) ListUserRoleBindingsByDomain(ctx context.Context, domainID int64) ([]UserRoleBinding, error) {
	return s.listUserRoleBindings(ctx, false, domainID)
}

// listUserRoleBindings 按用户或按域查询绑定,arg 为对应的 user_id / domain_id。
func (s *Store) listUserRoleBindings(ctx context.Context, byUser bool, arg int64) ([]UserRoleBinding, error) {
	filter := `ur.user_id = $1`
	if !byUser {
		filter = `ur.user_id IN (SELECT id FROM users WHERE domain_id = $1 AND NOT is_deleted)`
	}
	rows, err := s.pool.Query(ctx, `
		SELECT ur.id, ur.user_id, ur.role_id, r.code, r.name, ur.domain_id,
		       COALESCE(d.name, '')
		FROM user_roles ur
		JOIN roles r ON r.id = ur.role_id AND NOT r.is_deleted
		LEFT JOIN domains d ON d.id = ur.domain_id AND NOT d.is_deleted
		WHERE `+filter+` AND NOT ur.is_deleted
		ORDER BY ur.id`, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []UserRoleBinding{} // 空结果返回空数组而非 null
	for rows.Next() {
		var b UserRoleBinding
		if err := rows.Scan(&b.ID, &b.UserID, &b.RoleID, &b.RoleCode, &b.RoleName, &b.DomainID, &b.DomainName); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// AddUserRoleBinding 添加用户-角色绑定;同键软删记录自动复活(幂等)。actor 为操作人。
func (s *Store) AddUserRoleBinding(ctx context.Context, actor, userID, roleID, domainID int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var id int64
	var deleted bool
	err = tx.QueryRow(ctx, `
		SELECT id, is_deleted FROM user_roles
		WHERE user_id = $1 AND role_id = $2 AND domain_id = $3`, userID, roleID, domainID).
		Scan(&id, &deleted)
	switch {
	case err == nil && !deleted:
		return ErrConflict // 绑定已存在
	case err == nil:
		// 复活软删绑定
		if _, err := tx.Exec(ctx,
			`UPDATE user_roles SET is_deleted = FALSE, deleted_by = 0, deleted_at = NULL,
			 updated_by = $2, updated_at = now() WHERE id = $1`, id, actor); err != nil {
			return err
		}
	case errors.Is(err, pgx.ErrNoRows):
		if _, err := tx.Exec(ctx,
			`INSERT INTO user_roles (user_id, role_id, domain_id, created_by, updated_by)
			 VALUES ($1, $2, $3, $4, $4)`, userID, roleID, domainID, actor); err != nil {
			return err
		}
	default:
		return err
	}
	return tx.Commit(ctx)
}

// RemoveUserRoleBinding 软删除用户-角色绑定。actor 为操作人。
func (s *Store) RemoveUserRoleBinding(ctx context.Context, actor, bindingID int64) error {
	res, err := s.pool.Exec(ctx,
		`UPDATE user_roles SET is_deleted = TRUE, deleted_by = $2, deleted_at = now(),
		 updated_by = $2, updated_at = now() WHERE id = $1 AND NOT is_deleted`, bindingID, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// LoadUserPermissions 返回用户经全部角色聚合后的权限授予(permission → domain_id,0=全局)。
func (s *Store) LoadUserPermissions(ctx context.Context, userID int64) ([]PermissionBinding, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT rp.permission, ur.domain_id
		FROM user_roles ur
		JOIN roles r ON r.id = ur.role_id AND NOT r.is_deleted
		JOIN role_permissions rp ON rp.role_id = r.id AND NOT rp.is_deleted
		WHERE ur.user_id = $1 AND NOT ur.is_deleted`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []PermissionBinding{} // 空结果返回空数组而非 null
	for rows.Next() {
		var b PermissionBinding
		if err := rows.Scan(&b.Permission, &b.DomainID); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// SyncBuiltinRoles 启动时同步内置角色(幂等):
//   - 缺失的内置角色按模板补建;
//   - super_admin 强制对齐全量权限(安全不变量,管理员不应收窄超级管理员);
//   - domain_admin / auditor 只补缺失权限,不回收管理员手动的调整。
func (s *Store) SyncBuiltinRoles(ctx context.Context) error {
	for _, bt := range auth.BuiltinRoles() {
		role, err := s.GetRoleByCode(ctx, bt.Code)
		if errors.Is(err, ErrNotFound) {
			role, err = s.CreateRole(ctx, 0, &Role{
				Code:        bt.Code,
				Name:        bt.Name,
				Description: bt.Description,
				IsBuiltin:   true,
				Permissions: bt.Permissions,
			})
		}
		if err != nil {
			return err
		}
		if bt.Code == "super_admin" {
			if err := s.UpdateRole(ctx, 0, role.ID, role.Name, role.Description, bt.Permissions); err != nil {
				return err
			}
			continue
		}
		// 只增不删:补入模板中缺失的权限点
		missing := []string{}
		have := map[string]bool{}
		for _, p := range role.Permissions {
			have[p] = true
		}
		for _, p := range bt.Permissions {
			if !have[p] {
				missing = append(missing, p)
			}
		}
		if len(missing) > 0 {
			all := append(append([]string{}, role.Permissions...), missing...)
			if err := s.UpdateRole(ctx, 0, role.ID, role.Name, role.Description, all); err != nil {
				return err
			}
		}
	}
	return nil
}
