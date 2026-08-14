package store

import (
	"context"
)

// ContactGroup 是个人联系人组。
type ContactGroup struct {
	ID     int64  `json:"id"`
	UserID int64  `json:"-"`
	Name   string `json:"name"`
}

// ContactGroupMember 是联系人组成员视图(含联系人信息,供收件人选择面板展开)。
type ContactGroupMember struct {
	ContactID int64  `json:"contact_id"`
	Email     string `json:"email"`
	Name      string `json:"name"`
}

// ListContactGroups 返回用户的全部联系人组。
func (s *Store) ListContactGroups(ctx context.Context, userID int64) ([]ContactGroup, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, name FROM contact_groups
		WHERE user_id = $1 AND NOT is_deleted ORDER BY name`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []ContactGroup{} // 空结果返回空数组而非 null
	for rows.Next() {
		var g ContactGroup
		if err := rows.Scan(&g.ID, &g.UserID, &g.Name); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// CreateContactGroup 创建联系人组(重名幂等返回冲突)。actor 为操作人。
func (s *Store) CreateContactGroup(ctx context.Context, actor, userID int64, name string) (*ContactGroup, error) {
	g := &ContactGroup{UserID: userID, Name: name}
	err := s.pool.QueryRow(ctx, `
		INSERT INTO contact_groups (user_id, name, created_by, updated_by)
		VALUES ($1, $2, $3, $3)
		ON CONFLICT (user_id, name) WHERE NOT is_deleted DO NOTHING
		RETURNING id, user_id, name`, userID, name, actor).
		Scan(&g.ID, &g.UserID, &g.Name)
	if err != nil {
		return nil, translateErr(err)
	}
	return g, nil
}

// RenameContactGroup 重命名联系人组。
func (s *Store) RenameContactGroup(ctx context.Context, actor, userID, id int64, name string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE contact_groups SET name = $3, updated_by = $4, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, id, userID, name, actor)
	if err != nil {
		return translateErr(err)
	}
	return nil
}

// DeleteContactGroup 删除联系人组(级联软删成员)。actor 为操作人。
func (s *Store) DeleteContactGroup(ctx context.Context, actor, userID, id int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		UPDATE contact_group_members SET is_deleted = TRUE, deleted_by = $2, deleted_at = now(),
		       updated_by = $2, updated_at = now()
		WHERE group_id = $1 AND NOT is_deleted`, id, actor); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE contact_groups SET is_deleted = TRUE, deleted_by = $3, deleted_at = now(),
		       updated_by = $3, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, id, userID, actor); err != nil {
		return translateErr(err)
	}
	return tx.Commit(ctx)
}

// AddContactToGroup 把联系人加入分组(幂等)。actor 为操作人。
func (s *Store) AddContactToGroup(ctx context.Context, actor, userID, groupID, contactID int64) error {
	// 校验归属:组与联系人必须属于同一用户
	var ok bool
	if err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM contact_groups g JOIN contacts c ON c.id = $3
			WHERE g.id = $1 AND g.user_id = $2 AND c.user_id = $2
			  AND NOT g.is_deleted AND NOT c.is_deleted)`,
		groupID, userID, contactID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO contact_group_members (group_id, contact_id, created_by, updated_by)
		VALUES ($1, $2, $3, $3)
		ON CONFLICT (group_id, contact_id) WHERE NOT is_deleted DO NOTHING`,
		groupID, contactID, actor)
	return err
}

// RemoveContactFromGroup 把联系人移出分组。actor 为操作人。
func (s *Store) RemoveContactFromGroup(ctx context.Context, actor, userID, groupID, contactID int64) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE contact_group_members SET is_deleted = TRUE, deleted_by = $4, deleted_at = now(),
		       updated_by = $4, updated_at = now()
		WHERE group_id = $1 AND contact_id = $2 AND NOT is_deleted
		  AND EXISTS(SELECT 1 FROM contact_groups WHERE id = $1 AND user_id = $3 AND NOT is_deleted)`,
		groupID, contactID, userID, actor)
	return err
}

// ListGroupMembers 返回分组成员(含联系人邮箱/姓名)。
func (s *Store) ListGroupMembers(ctx context.Context, userID, groupID int64) ([]ContactGroupMember, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT c.id, c.email, c.name
		FROM contact_group_members m JOIN contacts c ON c.id = m.contact_id
		WHERE m.group_id = $1 AND NOT m.is_deleted AND NOT c.is_deleted
		ORDER BY c.name, c.email`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []ContactGroupMember{} // 空结果返回空数组而非 null
	for rows.Next() {
		var m ContactGroupMember
		if err := rows.Scan(&m.ContactID, &m.Email, &m.Name); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
