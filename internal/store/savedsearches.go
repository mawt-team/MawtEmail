package store

import "context"

// SavedSearch 是用户保存的搜索。
type SavedSearch struct {
	ID     int64  `json:"id"`
	UserID int64  `json:"-"`
	Name   string `json:"name"`
	Query  string `json:"query"` // 搜索条件 JSON(与 /search 查询参数一致)
}

const savedSearchColumns = `id, user_id, name, query`

// ListSavedSearches 返回用户保存的搜索。
func (s *Store) ListSavedSearches(ctx context.Context, userID int64) ([]SavedSearch, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+savedSearchColumns+`
		FROM saved_searches WHERE user_id = $1 AND NOT is_deleted ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []SavedSearch{} // 空结果返回空数组而非 null
	for rows.Next() {
		var ss SavedSearch
		if err := rows.Scan(&ss.ID, &ss.UserID, &ss.Name, &ss.Query); err != nil {
			return nil, err
		}
		out = append(out, ss)
	}
	return out, rows.Err()
}

// CreateSavedSearch 保存搜索(重名覆盖)。actor 为操作人。
func (s *Store) CreateSavedSearch(ctx context.Context, actor, userID int64, ss *SavedSearch) (*SavedSearch, error) {
	err := s.pool.QueryRow(ctx, `
		INSERT INTO saved_searches (user_id, name, query, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $4)
		ON CONFLICT (user_id, name) WHERE NOT is_deleted
		DO UPDATE SET query = EXCLUDED.query, updated_by = EXCLUDED.updated_by, updated_at = now()
		RETURNING `+savedSearchColumns,
		userID, ss.Name, ss.Query, actor).
		Scan(&ss.ID, &ss.UserID, &ss.Name, &ss.Query)
	if err != nil {
		return nil, translateErr(err)
	}
	return ss, nil
}

// DeleteSavedSearch 删除保存的搜索。actor 为操作人。
func (s *Store) DeleteSavedSearch(ctx context.Context, actor, userID, id int64) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE saved_searches SET is_deleted = TRUE, deleted_by = $3, deleted_at = now(),
		       updated_by = $3, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, id, userID, actor)
	return translateErr(err)
}
