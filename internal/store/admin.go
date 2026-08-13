package store

import (
	"context"
)

// CountArchiveUsers 返回启用自动归档的用户数(管理端归档策略概览用)。
func (s *Store) CountArchiveUsers(ctx context.Context) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx, `
		SELECT count(*) FROM user_prefs p
		JOIN users u ON u.id = p.user_id AND NOT u.is_deleted
		WHERE p.archive_enabled AND NOT p.is_deleted`).Scan(&n)
	return n, err
}
