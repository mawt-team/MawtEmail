package store

import (
	"context"

	"github.com/mawtemail/mawtemail/internal/domain"
)

// ListMailLockRules 返回用户的敏感邮件加锁规则(按创建时间排序)。
func (s *Store) ListMailLockRules(ctx context.Context, userID int64) ([]domain.MailLockRule, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, match_type, match_value, created_at
		FROM mail_lock_rules WHERE user_id = $1 AND NOT is_deleted
		ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.MailLockRule{} // 空结果返回空数组而非 null
	for rows.Next() {
		var r domain.MailLockRule
		if err := rows.Scan(&r.ID, &r.UserID, &r.MatchType, &r.MatchValue, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CreateMailLockRule 创建敏感邮件加锁规则。actor 为操作人。
func (s *Store) CreateMailLockRule(ctx context.Context, actor int64, r *domain.MailLockRule) (*domain.MailLockRule, error) {
	err := s.pool.QueryRow(ctx, `
		INSERT INTO mail_lock_rules (user_id, match_type, match_value, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $4)
		RETURNING id, user_id, match_type, match_value, created_at`,
		r.UserID, r.MatchType, r.MatchValue, actor).
		Scan(&r.ID, &r.UserID, &r.MatchType, &r.MatchValue, &r.CreatedAt)
	if err != nil {
		return nil, translateErr(err)
	}
	return r, nil
}

// DeleteMailLockRule 软删除加锁规则,校验归属。actor 为操作人。
func (s *Store) DeleteMailLockRule(ctx context.Context, actor, userID, id int64) error {
	res, err := s.pool.Exec(ctx,
		`UPDATE mail_lock_rules SET is_deleted = TRUE, deleted_by = $1, deleted_at = now(), updated_by = $1, updated_at = now()
		WHERE id = $2 AND user_id = $3 AND NOT is_deleted`, actor, id, userID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// CheckMailLockRules 检查邮件是否命中加锁规则(读信前校验)。
// value 为邮件实际值(发件人地址/主题/标签 ID),服务端按规则类型匹配:
// sender=忽略大小写精确匹配,subject=忽略大小写子串匹配,label=精确匹配。
// 返回 true 表示命中,需安全锁二次验证。
func (s *Store) CheckMailLockRules(ctx context.Context, userID int64, value string) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM mail_lock_rules
			WHERE user_id = $1 AND NOT is_deleted AND (
				(match_type = 'sender' AND lower(match_value) = lower($2))
			 OR (match_type = 'subject' AND $2 ILIKE '%' || match_value || '%')
			 OR (match_type = 'label' AND match_value = $2)
			))`, userID, value).Scan(&exists)
	return exists, err
}

// MailRequiresUnlock checks rules against authoritative mail fields and labels.
func (s *Store) MailRequiresUnlock(ctx context.Context, userID, mailID int64) (bool, error) {
	var locked bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1
			FROM mail_messages m
			JOIN mail_lock_rules r ON r.user_id = m.user_id AND NOT r.is_deleted
			WHERE m.id = $2 AND m.user_id = $1 AND NOT m.is_deleted AND (
				(r.match_type = 'sender' AND lower(r.match_value) = lower(m.from_address))
				OR (r.match_type = 'subject' AND m.subject ILIKE '%' || r.match_value || '%')
				OR (r.match_type = 'label' AND EXISTS (
					SELECT 1 FROM mail_label_links lk
					JOIN mail_labels l ON l.id = lk.label_id AND NOT l.is_deleted
					WHERE lk.mail_id = m.id AND NOT lk.is_deleted
					  AND (r.match_value = l.id::text OR lower(r.match_value) = lower(l.name))
				))
			)
		)`, userID, mailID).Scan(&locked)
	return locked, err
}
