package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// UserNotification 是持久化到客户端铃铛的用户通知。
type UserNotification struct {
	ID        int64      `json:"id"`
	UserID    int64      `json:"user_id"`
	Kind      string     `json:"kind"`
	Title     string     `json:"title"`
	Content   string     `json:"content"`
	ActionURL string     `json:"action_url"`
	ReadAt    *time.Time `json:"read_at"`
	CreatedAt time.Time  `json:"created_at"`
}

func (s *Store) CreateUserNotification(ctx context.Context, actor, userID int64, kind, title, content, actionURL string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO user_notifications (user_id, kind, title, content, action_url, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $6)`, userID, kind, title, content, actionURL, actor)
	return err
}

func (s *Store) ListUserNotifications(ctx context.Context, userID int64, limit int) ([]UserNotification, error) {
	if limit < 1 || limit > 100 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, kind, title, content, action_url, read_at, created_at
		FROM user_notifications
		WHERE user_id = $1 AND NOT is_deleted
		ORDER BY created_at DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UserNotification{}
	for rows.Next() {
		var n UserNotification
		if err := rows.Scan(&n.ID, &n.UserID, &n.Kind, &n.Title, &n.Content, &n.ActionURL, &n.ReadAt, &n.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) MarkUserNotificationRead(ctx context.Context, actor, userID, id int64) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE user_notifications SET read_at = COALESCE(read_at, now()), updated_by = $1, updated_at = now()
		WHERE id = $2 AND user_id = $3 AND NOT is_deleted`, actor, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteUserNotification(ctx context.Context, actor, userID, id int64) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE user_notifications SET is_deleted = TRUE, deleted_by = $1, deleted_at = now(),
			updated_by = $1, updated_at = now()
		WHERE id = $2 AND user_id = $3 AND NOT is_deleted`, actor, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) GetUserNotification(ctx context.Context, userID, id int64) (*UserNotification, error) {
	var n UserNotification
	err := s.pool.QueryRow(ctx, `
		SELECT id, user_id, kind, title, content, action_url, read_at, created_at
		FROM user_notifications WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, id, userID).
		Scan(&n.ID, &n.UserID, &n.Kind, &n.Title, &n.Content, &n.ActionURL, &n.ReadAt, &n.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &n, err
}
