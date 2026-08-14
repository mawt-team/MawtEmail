package store

import (
	"context"
	"time"
)

// Task 是一条待办任务。
type Task struct {
	ID          int64      `json:"id"`
	UserID      int64      `json:"-"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	DueAt       *time.Time `json:"due_at"`
	RemindAt    *time.Time `json:"remind_at"` // 提醒时间(NULL=不提醒)
	Priority    int        `json:"priority"`  // 0=普通,1=重要,2=紧急
	Done        bool       `json:"done"`
	MailRef     int64      `json:"mail_ref"`
	Pinned      bool       `json:"pinned"` // 置顶(标为待办后自动置顶)
}

const taskColumns = `id, user_id, title, description, due_at, remind_at, priority, done, mail_ref, pinned`

// scanTask 从行扫描出一条任务。
func scanTask(row interface{ Scan(...any) error }, t *Task) error {
	return row.Scan(&t.ID, &t.UserID, &t.Title, &t.Description, &t.DueAt,
		&t.RemindAt, &t.Priority, &t.Done, &t.MailRef, &t.Pinned)
}

// ListTasks 返回用户任务,未完成在前,置顶其次,再按优先级高→低与截止时间排序。
// all=true 时包含已完成。
func (s *Store) ListTasks(ctx context.Context, userID int64, all bool) ([]Task, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+taskColumns+`
		FROM tasks WHERE user_id = $1 AND NOT is_deleted AND ($2 OR NOT done)
		ORDER BY done, pinned DESC, priority DESC, due_at NULLS LAST, id DESC`, userID, all)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Task{} // 空结果返回空数组而非 null
	for rows.Next() {
		var t Task
		if err := scanTask(rows, &t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// CreateTask 创建任务(可从邮件详情带入 mail_ref)。actor 为操作人。
func (s *Store) CreateTask(ctx context.Context, actor, userID int64, t *Task) (*Task, error) {
	err := scanTask(s.pool.QueryRow(ctx, `
		INSERT INTO tasks (user_id, title, description, due_at, remind_at, priority, mail_ref, pinned, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)
		RETURNING `+taskColumns,
		userID, t.Title, t.Description, t.DueAt, t.RemindAt, t.Priority, t.MailRef, t.Pinned, actor), t)
	if err != nil {
		return nil, translateErr(err)
	}
	return t, nil
}

// UpdateTask 更新任务(标题/描述/截止/提醒/优先级/完成状态)。
// 修改提醒时间会重置推送标记,便于重新提醒。actor 为操作人。
func (s *Store) UpdateTask(ctx context.Context, actor, userID, id int64, t *Task) (*Task, error) {
	err := scanTask(s.pool.QueryRow(ctx, `
		UPDATE tasks SET title = $3, description = $4, due_at = $5, remind_at = $6, priority = $7, done = $8,
		       remind_sent = CASE WHEN remind_at IS DISTINCT FROM $6 THEN FALSE ELSE remind_sent END,
		       updated_by = $9, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted
		RETURNING `+taskColumns,
		id, userID, t.Title, t.Description, t.DueAt, t.RemindAt, t.Priority, t.Done, actor), t)
	if err != nil {
		return nil, translateErr(err)
	}
	return t, nil
}

// ToggleTaskDone 切换任务完成状态。actor 为操作人。
func (s *Store) ToggleTaskDone(ctx context.Context, actor, userID, id int64, done bool) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE tasks SET done = $3, updated_by = $4, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, id, userID, done, actor)
	return translateErr(err)
}

// SetTaskPinned 设置置顶。actor 为操作人。
func (s *Store) SetTaskPinned(ctx context.Context, actor, userID, id int64, pinned bool) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE tasks SET pinned = $3, updated_by = $4, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, id, userID, pinned, actor)
	return translateErr(err)
}

// DeleteTask 删除任务。actor 为操作人。
func (s *Store) DeleteTask(ctx context.Context, actor, userID, id int64) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE tasks SET is_deleted = TRUE, deleted_by = $3, deleted_at = now(),
		       updated_by = $3, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, id, userID, actor)
	return translateErr(err)
}

// DueTaskReminder 是到点待提醒的任务(提醒循环用)。
type DueTaskReminder struct {
	ID     int64
	UserID int64
	Title  string
}

// ListDueTaskReminders 返回提醒时间已到、未完成且未推送的任务(单批上限 limit)。
func (s *Store) ListDueTaskReminders(ctx context.Context, now time.Time, limit int) ([]DueTaskReminder, error) {
	if limit < 1 || limit > 500 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, title FROM tasks
		WHERE NOT is_deleted AND NOT done AND NOT remind_sent
		  AND remind_at IS NOT NULL AND remind_at <= $1
		ORDER BY remind_at LIMIT $2`, now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []DueTaskReminder
	for rows.Next() {
		var d DueTaskReminder
		if err := rows.Scan(&d.ID, &d.UserID, &d.Title); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// MarkTaskRemindSent 标记任务提醒已推送(防重复;系统操作,操作人 0)。
func (s *Store) MarkTaskRemindSent(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE tasks SET remind_sent = TRUE, updated_by = 0, updated_at = now() WHERE id = $1 AND NOT is_deleted`, id)
	return err
}
