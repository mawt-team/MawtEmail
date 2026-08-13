package store

import "context"

// Note 是一条笔记。
type Note struct {
	ID      int64  `json:"id"`
	UserID  int64  `json:"-"`
	Title   string `json:"title"`
	Body    string `json:"body"`
}

const noteColumns = `id, user_id, title, body`

// ListNotes 返回用户全部笔记(按更新时间倒序)。
func (s *Store) ListNotes(ctx context.Context, userID int64) ([]Note, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+noteColumns+`
		FROM notes WHERE user_id = $1 AND NOT is_deleted ORDER BY updated_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Note{} // 空结果返回空数组而非 null
	for rows.Next() {
		var n Note
		if err := rows.Scan(&n.ID, &n.UserID, &n.Title, &n.Body); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// CreateNote 创建笔记。actor 为操作人。
func (s *Store) CreateNote(ctx context.Context, actor, userID int64, n *Note) (*Note, error) {
	err := s.pool.QueryRow(ctx, `
		INSERT INTO notes (user_id, title, body, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $4)
		RETURNING `+noteColumns,
		userID, n.Title, n.Body, actor).
		Scan(&n.ID, &n.UserID, &n.Title, &n.Body)
	if err != nil {
		return nil, translateErr(err)
	}
	return n, nil
}

// UpdateNote 更新笔记。actor 为操作人。
func (s *Store) UpdateNote(ctx context.Context, actor, userID, id int64, n *Note) (*Note, error) {
	err := s.pool.QueryRow(ctx, `
		UPDATE notes SET title = $3, body = $4, updated_by = $5, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted
		RETURNING `+noteColumns,
		id, userID, n.Title, n.Body, actor).
		Scan(&n.ID, &n.UserID, &n.Title, &n.Body)
	if err != nil {
		return nil, translateErr(err)
	}
	return n, nil
}

// DeleteNote 删除笔记。actor 为操作人。
func (s *Store) DeleteNote(ctx context.Context, actor, userID, id int64) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE notes SET is_deleted = TRUE, deleted_by = $3, deleted_at = now(),
		       updated_by = $3, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, id, userID, actor)
	return translateErr(err)
}
