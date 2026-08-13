package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// CalendarEvent 是日历中的一个事件。
type CalendarEvent struct {
	ID            int64      `json:"id"`
	UserID        int64      `json:"-"`
	Title         string     `json:"title"`
	Description   string     `json:"description"`
	StartAt       time.Time  `json:"start_at"`
	EndAt         time.Time  `json:"end_at"`
	AllDay        bool       `json:"all_day"`
	RemindMinutes int        `json:"remind_minutes"` // 提前提醒分钟数(0=不提醒)
	RemindedAt    *time.Time `json:"reminded_at"`    // 最近一次提醒时间(防重复)
	CreatedAt     time.Time  `json:"created_at"`
}

// eventColumns 是日历事件查询列,与 scanEvent 对应。
const eventColumns = `id, user_id, title, description, start_at, end_at, all_day, remind_minutes, reminded_at, created_at`

// scanEvent 从行扫描出一个日历事件。
func scanEvent(row interface{ Scan(...any) error }, e *CalendarEvent) error {
	return row.Scan(&e.ID, &e.UserID, &e.Title, &e.Description, &e.StartAt, &e.EndAt, &e.AllDay,
		&e.RemindMinutes, &e.RemindedAt, &e.CreatedAt)
}

// CreateCalendarEvent 创建日历事件。actor 为操作人。
func (s *Store) CreateCalendarEvent(ctx context.Context, actor int64, e *CalendarEvent) (*CalendarEvent, error) {
	err := scanEvent(s.pool.QueryRow(ctx, `
		INSERT INTO calendar_events (user_id, title, description, start_at, end_at, all_day, remind_minutes, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
		RETURNING `+eventColumns,
		e.UserID, e.Title, e.Description, e.StartAt, e.EndAt, e.AllDay, e.RemindMinutes, actor), e)
	if err != nil {
		return nil, err
	}
	return e, nil
}

// CreateCalendarEventAt 以指定 ID 创建日历事件(CalDAV PUT 语义:在客户端指定的 URL 处创建)。
// 若该 ID 上存在已软删的行则复活并覆盖(客户端删除后重建同名资源);创建后同步序列最大值。actor 为操作人。
func (s *Store) CreateCalendarEventAt(ctx context.Context, actor, id int64, e *CalendarEvent) (*CalendarEvent, error) {
	err := scanEvent(s.pool.QueryRow(ctx, `
		INSERT INTO calendar_events (id, user_id, title, description, start_at, end_at, all_day, remind_minutes, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)
		ON CONFLICT (id) DO UPDATE
		SET user_id = EXCLUDED.user_id, title = EXCLUDED.title, description = EXCLUDED.description,
		 start_at = EXCLUDED.start_at, end_at = EXCLUDED.end_at, all_day = EXCLUDED.all_day,
		 remind_minutes = EXCLUDED.remind_minutes, reminded_at = NULL,
		 is_deleted = FALSE, deleted_by = 0, deleted_at = NULL,
		 updated_by = EXCLUDED.updated_by, updated_at = now()
		WHERE calendar_events.is_deleted
		RETURNING `+eventColumns,
		id, e.UserID, e.Title, e.Description, e.StartAt, e.EndAt, e.AllDay, e.RemindMinutes, actor), e)
	if errors.Is(err, pgx.ErrNoRows) {
		// 冲突行未被软删(属于任何用户的存活行):不可覆盖
		return nil, ErrConflict
	}
	if err != nil {
		return nil, translateErr(err)
	}
	if _, err := s.pool.Exec(ctx,
		`SELECT setval(pg_get_serial_sequence('calendar_events', 'id'), (SELECT MAX(id) FROM calendar_events))`); err != nil {
		return nil, err
	}
	return e, nil
}

// UpdateCalendarEvent 更新日历事件;提醒状态重置(重新计时)。actor 为操作人。
func (s *Store) UpdateCalendarEvent(ctx context.Context, actor, userID, id int64, e *CalendarEvent) (*CalendarEvent, error) {
	err := scanEvent(s.pool.QueryRow(ctx, `
		UPDATE calendar_events
		SET title = $3, description = $4, start_at = $5, end_at = $6, all_day = $7,
		    remind_minutes = $8, reminded_at = NULL, updated_by = $9, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted
		RETURNING `+eventColumns,
		id, userID, e.Title, e.Description, e.StartAt, e.EndAt, e.AllDay, e.RemindMinutes, actor), e)
	if err != nil {
		return nil, translateErr(err)
	}
	return e, nil
}

// DeleteCalendarEvent 软删除日历事件。actor 为操作人。
func (s *Store) DeleteCalendarEvent(ctx context.Context, actor, userID, id int64) error {
	res, err := s.pool.Exec(ctx,
		`UPDATE calendar_events SET is_deleted = TRUE, deleted_by = $3, deleted_at = now(),
		 updated_by = $3, updated_at = now()
		 WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, id, userID, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// GetCalendarEvent 按 ID 查询日历事件(校验归属)。
func (s *Store) GetCalendarEvent(ctx context.Context, userID, id int64) (*CalendarEvent, error) {
	e := &CalendarEvent{}
	err := scanEvent(s.pool.QueryRow(ctx, `
		SELECT `+eventColumns+`
		FROM calendar_events WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, id, userID), e)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return e, nil
}

// ListCalendarEvents 返回时间区间内的日历事件(含跨区间的事件)。
func (s *Store) ListCalendarEvents(ctx context.Context, userID int64, from, to time.Time) ([]CalendarEvent, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+eventColumns+`
		FROM calendar_events
		WHERE user_id = $1 AND NOT is_deleted AND start_at < $3 AND end_at > $2
		ORDER BY start_at`, userID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []CalendarEvent{} // 空结果返回空数组而非 null
	for rows.Next() {
		var e CalendarEvent
		if err := scanEvent(rows, &e); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListDueReminders 返回提醒到点且未推送过的事件(remind_minutes>0 且未提醒)。
// 供定时任务查询后逐个推送并标记。
func (s *Store) ListDueReminders(ctx context.Context, now time.Time) ([]CalendarEvent, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+eventColumns+`
		FROM calendar_events
		WHERE remind_minutes > 0 AND reminded_at IS NULL AND NOT is_deleted
		  AND start_at - make_interval(mins => remind_minutes) <= $1
		ORDER BY start_at`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []CalendarEvent{}
	for rows.Next() {
		var e CalendarEvent
		if err := scanEvent(rows, &e); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// MarkEventReminded 记录事件已推送提醒(防重复)。actor 为操作人(0=系统)。
func (s *Store) MarkEventReminded(ctx context.Context, actor, id int64) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE calendar_events SET reminded_at = now(), updated_by = $2, updated_at = now()
		 WHERE id = $1 AND NOT is_deleted`, id, actor)
	return err
}
