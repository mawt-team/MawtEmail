package store

import "context"

// CountMailsByUser 返回用户邮件总数(非软删)。
func (s *Store) CountMailsByUser(ctx context.Context, userID int64) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM mail_messages WHERE user_id = $1 AND NOT is_deleted`, userID).Scan(&n)
	return n, err
}

// CountFiltersByUser 返回指定账号下来信分类规则数。accountID=0 表示本地账号。
func (s *Store) CountFiltersByUser(ctx context.Context, userID, accountID int64) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM mail_filters WHERE user_id = $1 AND account_id = $2 AND active AND NOT is_deleted`, userID, accountID).Scan(&n)
	return n, err
}

// CountTemplatesByUser 返回指定账号下邮件模板数。accountID=0 表示本地账号。
func (s *Store) CountTemplatesByUser(ctx context.Context, userID, accountID int64) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM mail_templates WHERE user_id = $1 AND account_id = $2 AND NOT is_deleted`, userID, accountID).Scan(&n)
	return n, err
}

// CountNotesByUser 返回用户笔记数。
func (s *Store) CountNotesByUser(ctx context.Context, userID int64) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM notes WHERE user_id = $1 AND NOT is_deleted`, userID).Scan(&n)
	return n, err
}

// CountContactGroupsByUser 返回用户联系人群组(邮件群)数。
func (s *Store) CountContactGroupsByUser(ctx context.Context, userID int64) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM contact_groups WHERE user_id = $1 AND NOT is_deleted`, userID).Scan(&n)
	return n, err
}

// CountAggregateRulesByUser 返回用户聚合规则数。
func (s *Store) CountAggregateRulesByUser(ctx context.Context, userID int64) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM mail_aggregate_rules WHERE user_id = $1 AND NOT is_deleted`, userID).Scan(&n)
	return n, err
}

// CountExternalAccountsByUser 返回用户关联外部邮箱数。
func (s *Store) CountExternalAccountsByUser(ctx context.Context, userID int64) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM external_accounts WHERE user_id = $1 AND enabled AND NOT is_deleted`, userID).Scan(&n)
	return n, err
}

// CountSessionsByUser 返回用户活跃会话数(未撤销且未软删)。
func (s *Store) CountSessionsByUser(ctx context.Context, userID int64) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM user_sessions WHERE user_id = $1 AND revoked_at IS NULL AND NOT is_deleted`, userID).Scan(&n)
	return n, err
}
