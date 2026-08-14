// Package store 的协议管理:服务协议(服务条款/隐私政策等)的增删改查。
// 管理端维护,客户端「关于我们」页展示启用中的协议,公开 HTML 页 /agreements/{id} 渲染内容。
package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ServiceAgreement 是服务协议(条款/政策)记录。
type ServiceAgreement struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Content   string    `json:"content"`
	SortOrder int       `json:"sort_order"`
	IsEnabled bool      `json:"is_enabled"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

const agreementColumns = `id, name, content, sort_order, is_enabled, created_at, updated_at`

func scanAgreement(row interface{ Scan(...any) error }, a *ServiceAgreement) error {
	return row.Scan(&a.ID, &a.Name, &a.Content, &a.SortOrder, &a.IsEnabled, &a.CreatedAt, &a.UpdatedAt)
}

// ListAgreements 返回全部协议(含禁用),按显示顺序排序。管理端用。
func (s *Store) ListAgreements(ctx context.Context) ([]ServiceAgreement, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+agreementColumns+` FROM service_agreements
		WHERE NOT is_deleted ORDER BY sort_order, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []ServiceAgreement{}
	for rows.Next() {
		var a ServiceAgreement
		if err := scanAgreement(rows, &a); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) ListAgreementsPaged(ctx context.Context, page, size int) ([]ServiceAgreement, int64, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	var total int64
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM service_agreements WHERE NOT is_deleted`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT `+agreementColumns+` FROM service_agreements
		WHERE NOT is_deleted ORDER BY sort_order, id LIMIT $1 OFFSET $2`, size, (page-1)*size)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []ServiceAgreement{}
	for rows.Next() {
		var a ServiceAgreement
		if err := scanAgreement(rows, &a); err != nil {
			return nil, 0, err
		}
		out = append(out, a)
	}
	return out, total, rows.Err()
}

// ListEnabledAgreements 返回启用中的协议(名称/顺序),客户端关于页用,不含正文。
func (s *Store) ListEnabledAgreements(ctx context.Context) ([]ServiceAgreement, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, sort_order FROM service_agreements
		WHERE NOT is_deleted AND is_enabled ORDER BY sort_order, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []ServiceAgreement{}
	for rows.Next() {
		var a ServiceAgreement
		if err := rows.Scan(&a.ID, &a.Name, &a.SortOrder); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// GetAgreement 返回单个协议(含禁用;软删后返回 ErrNotFound)。
func (s *Store) GetAgreement(ctx context.Context, id int64) (*ServiceAgreement, error) {
	var a ServiceAgreement
	err := s.pool.QueryRow(ctx, `
		SELECT `+agreementColumns+` FROM service_agreements
		WHERE id = $1 AND NOT is_deleted`, id).Scan(&a.ID, &a.Name, &a.Content, &a.SortOrder, &a.IsEnabled, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &a, nil
}

// CreateAgreement 创建协议(同名软删后允许重建)。actor 为操作人。
func (s *Store) CreateAgreement(ctx context.Context, actor int64, a *ServiceAgreement) (*ServiceAgreement, error) {
	err := s.pool.QueryRow(ctx, `
		INSERT INTO service_agreements (name, content, sort_order, is_enabled, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $5)
		ON CONFLICT (name) WHERE NOT is_deleted DO NOTHING
		RETURNING `+agreementColumns,
		a.Name, a.Content, a.SortOrder, a.IsEnabled, actor).
		Scan(&a.ID, &a.Name, &a.Content, &a.SortOrder, &a.IsEnabled, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrConflict
		}
		return nil, translateErr(err)
	}
	return a, nil
}

// UpdateAgreement 更新协议(名称/内容/顺序/启用)。actor 为操作人。
func (s *Store) UpdateAgreement(ctx context.Context, actor, id int64, a *ServiceAgreement) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE service_agreements SET name = $3, content = $4, sort_order = $5, is_enabled = $6,
			updated_by = $2, updated_at = now()
		WHERE id = $1 AND NOT is_deleted`, id, actor, a.Name, a.Content, a.SortOrder, a.IsEnabled)
	if err != nil {
		return translateErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteAgreement 软删除协议。actor 为操作人。
func (s *Store) DeleteAgreement(ctx context.Context, actor, id int64) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE service_agreements SET is_deleted = TRUE, deleted_by = $2, deleted_at = now(),
			updated_by = $2, updated_at = now()
		WHERE id = $1 AND NOT is_deleted`, id, actor)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
