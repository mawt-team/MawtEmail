package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/mawtemail/mawtemail/internal/domain"
)

// LocalPartTaken 检查指定域下某 local_part 是否已被用户/别名/邮件组占用。
func (s *Store) LocalPartTaken(ctx context.Context, domainID int64, localPart string) (bool, error) {
	// 检查用户
	var n1 int
	if err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM users WHERE domain_id = $1 AND local_part = $2 AND NOT is_deleted`,
		domainID, localPart).Scan(&n1); err != nil {
		return false, err
	}
	if n1 > 0 {
		return true, nil
	}
	// 检查别名
	var n2 int
	if err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM aliases WHERE domain_id = $1 AND local_part = $2 AND NOT is_deleted`,
		domainID, localPart).Scan(&n2); err != nil {
		return false, err
	}
	if n2 > 0 {
		return true, nil
	}
	// 检查邮件组(mail_lists.address 为完整邮箱地址,需拼接域名校验)
	var n3 int
	if err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM mail_lists ml
		 JOIN domains d ON d.id = ml.domain_id
		 WHERE ml.domain_id = $1 AND ml.address = LOWER($2 || '@' || d.name) AND NOT ml.is_deleted`,
		domainID, localPart).Scan(&n3); err != nil {
		return false, err
	}
	return n3 > 0, nil
}

// ---------------------------------------------------------------------------
// 靓号别名申请(对标网易 VIP 邮箱,本项目免费)
// ---------------------------------------------------------------------------

// CreateAliasRequest 创建别名申请。actor 为操作人(即申请用户)。
func (s *Store) CreateAliasRequest(ctx context.Context, actor int64, r *domain.AliasRequest) (*domain.AliasRequest, error) {
	err := s.pool.QueryRow(ctx, `
		INSERT INTO alias_requests (user_id, local_part, domain_id, status, reason, created_by, updated_by)
		VALUES ($1, $2, $3, 'pending', $4, $5, $5)
		RETURNING id, user_id, local_part, domain_id, status, reason, review_note, reviewed_at, created_at, updated_at`,
		r.UserID, r.LocalPart, r.DomainID, r.Reason, actor,
	).Scan(&r.ID, &r.UserID, &r.LocalPart, &r.DomainID, &r.Status, &r.Reason, &r.ReviewNote, &r.ReviewedAt, &r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		return nil, translateErr(err)
	}
	return r, nil
}

// ListAliasRequestsByUser 返回指定用户的别名申请(按时间倒序)。
func (s *Store) ListAliasRequestsByUser(ctx context.Context, userID int64) ([]domain.AliasRequest, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, local_part, domain_id, status, reason, review_note, reviewed_at, created_at, updated_at
		FROM alias_requests WHERE user_id = $1 AND NOT is_deleted ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.AliasRequest
	for rows.Next() {
		var r domain.AliasRequest
		if err := rows.Scan(&r.ID, &r.UserID, &r.LocalPart, &r.DomainID, &r.Status, &r.Reason, &r.ReviewNote, &r.ReviewedAt, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListAliasRequests 分页返回别名申请列表。status 为空则返回全部(管理端审批列表)。
func (s *Store) ListAliasRequests(ctx context.Context, status string, page, size int) ([]domain.AliasRequest, int64, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 50
	}
	// COUNT
	var total int64
	if status != "" {
		if err := s.pool.QueryRow(ctx, `
			SELECT count(*) FROM alias_requests WHERE status = $1 AND NOT is_deleted`, status).Scan(&total); err != nil {
			return nil, 0, err
		}
	} else {
		if err := s.pool.QueryRow(ctx, `
			SELECT count(*) FROM alias_requests WHERE NOT is_deleted`).Scan(&total); err != nil {
			return nil, 0, err
		}
	}
	var rows pgx.Rows
	var err error
	if status != "" {
		rows, err = s.pool.Query(ctx, `
			SELECT id, user_id, local_part, domain_id, status, reason, review_note, reviewed_at, created_at, updated_at
			FROM alias_requests WHERE status = $1 AND NOT is_deleted ORDER BY created_at DESC
			LIMIT $2 OFFSET $3`, status, size, (page-1)*size)
	} else {
		rows, err = s.pool.Query(ctx, `
			SELECT id, user_id, local_part, domain_id, status, reason, review_note, reviewed_at, created_at, updated_at
			FROM alias_requests WHERE NOT is_deleted ORDER BY created_at DESC
			LIMIT $1 OFFSET $2`, size, (page-1)*size)
	}
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []domain.AliasRequest
	for rows.Next() {
		var r domain.AliasRequest
		if err := rows.Scan(&r.ID, &r.UserID, &r.LocalPart, &r.DomainID, &r.Status, &r.Reason, &r.ReviewNote, &r.ReviewedAt, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

// GetAliasRequestByID 按 ID 查询别名申请。
func (s *Store) GetAliasRequestByID(ctx context.Context, id int64) (*domain.AliasRequest, error) {
	r := &domain.AliasRequest{}
	err := s.pool.QueryRow(ctx, `
		SELECT id, user_id, local_part, domain_id, status, reason, review_note, reviewed_at, created_at, updated_at
		FROM alias_requests WHERE id = $1 AND NOT is_deleted`, id).
		Scan(&r.ID, &r.UserID, &r.LocalPart, &r.DomainID, &r.Status, &r.Reason, &r.ReviewNote, &r.ReviewedAt, &r.CreatedAt, &r.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return r, nil
}

// UpdateAliasRequestStatus 更新别名申请状态。actor 为操作人(管理员)。
// status 只能从 pending 转为 approved 或 rejected;已处理的申请不可再改。
func (s *Store) UpdateAliasRequestStatus(ctx context.Context, actor, id int64, status, reviewNote string) error {
	res, err := s.pool.Exec(ctx,
		`UPDATE alias_requests SET status = $2, review_note = $3, reviewed_at = now(), updated_by = $4, updated_at = now()
		 WHERE id = $1 AND status = 'pending' AND NOT is_deleted`, id, status, reviewNote, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteAliasRequest 用户撤销(软删除)待审批的别名申请。
func (s *Store) DeleteAliasRequest(ctx context.Context, actor, id int64) error {
	res, err := s.pool.Exec(ctx,
		`UPDATE alias_requests SET is_deleted = TRUE, deleted_by = $2, deleted_at = now(), updated_by = $2, updated_at = now()
		 WHERE id = $1 AND user_id = $2 AND status = 'pending' AND NOT is_deleted`, id, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
