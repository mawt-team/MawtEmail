package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Delegation 是委托访问关系(被授权人只读查看授权人邮件)。
type Delegation struct {
	ID         int64      `json:"id"`
	GrantorID  int64      `json:"grantor_id"`
	GrantorName string    `json:"grantor_name,omitempty"` // 授权人邮箱(列表接口填充)
	GranteeID  int64      `json:"-"`
	Perm       string     `json:"perm"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

// CreateDelegation 授权(grantor 授权 grantee 查看其邮件)。actor 为操作人(授权人)。
func (s *Store) CreateDelegation(ctx context.Context, actor, grantorID int64, granteeEmail string, expiresAt *time.Time) error {
	var granteeID int64
	err := s.pool.QueryRow(ctx, `
		SELECT u.id FROM users u
		JOIN domains d ON d.id = u.domain_id AND NOT d.is_deleted
		WHERE lower(u.local_part || '@' || d.name) = lower($1) AND u.is_active AND NOT u.is_deleted`,
		granteeEmail).Scan(&granteeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if granteeID == grantorID {
		return errors.New("不能授权给自己")
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO delegations (grantor_id, grantee_id, perm, expires_at, created_by, updated_by)
		VALUES ($1, $2, 'read', $3, $4, $4)
		ON CONFLICT (grantor_id, grantee_id) WHERE NOT is_deleted DO UPDATE SET
			perm = 'read', expires_at = EXCLUDED.expires_at,
			updated_by = EXCLUDED.updated_by, updated_at = now(),
			is_deleted = FALSE, deleted_by = 0, deleted_at = NULL`,
		grantorID, granteeID, expiresAt, actor)
	return err
}

// ListDelegationsBy 返回授权人授权出去的委托列表。
func (s *Store) ListDelegationsBy(ctx context.Context, grantorID int64) ([]Delegation, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT d.id, d.grantor_id, u.local_part || '@' || du.name, d.perm, d.expires_at, d.created_at
		FROM delegations d
		JOIN users u ON u.id = d.grantee_id AND NOT u.is_deleted
		JOIN domains du ON du.id = u.domain_id AND NOT du.is_deleted
		WHERE d.grantor_id = $1 AND NOT d.is_deleted
		ORDER BY d.created_at DESC`, grantorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Delegation{}
	for rows.Next() {
		var d Delegation
		if err := rows.Scan(&d.ID, &d.GrantorID, &d.GrantorName, &d.Perm, &d.ExpiresAt, &d.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ListDelegationsFor 返回授予给该用户的委托列表(授权人邮箱)。
func (s *Store) ListDelegationsFor(ctx context.Context, granteeID int64) ([]Delegation, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT d.id, d.grantor_id, u.local_part || '@' || du.name, d.perm, d.expires_at, d.created_at
		FROM delegations d
		JOIN users u ON u.id = d.grantor_id AND NOT u.is_deleted
		JOIN domains du ON du.id = u.domain_id AND NOT du.is_deleted
		WHERE d.grantee_id = $1 AND NOT d.is_deleted
		  AND (d.expires_at IS NULL OR d.expires_at > now())
		ORDER BY d.created_at DESC`, granteeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Delegation{}
	for rows.Next() {
		var d Delegation
		if err := rows.Scan(&d.ID, &d.GrantorID, &d.GrantorName, &d.Perm, &d.ExpiresAt, &d.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// DeleteDelegation 撤销委托(授权人操作,按被授权人邮箱)。
func (s *Store) DeleteDelegation(ctx context.Context, actor, grantorID int64, granteeEmail string) error {
	res, err := s.pool.Exec(ctx, `
		UPDATE delegations SET is_deleted = TRUE, deleted_by = $3, deleted_at = now(),
		 updated_by = $3, updated_at = now()
		WHERE grantor_id = $1 AND grantee_id = (
			SELECT u.id FROM users u
			JOIN domains d ON d.id = u.domain_id AND NOT d.is_deleted
			WHERE lower(u.local_part || '@' || d.name) = lower($2) AND NOT u.is_deleted
		)
		  AND NOT is_deleted`, grantorID, granteeEmail, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// CanDelegateAccess 校验 grantee 是否有权访问 grantor 的邮件(未过期)。
func (s *Store) CanDelegateAccess(ctx context.Context, granteeID, grantorID int64) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM delegations
			WHERE grantee_id = $1 AND grantor_id = $2 AND perm = 'read'
			  AND NOT is_deleted AND (expires_at IS NULL OR expires_at > now())
		)`, granteeID, grantorID).Scan(&ok)
	return ok, err
}
