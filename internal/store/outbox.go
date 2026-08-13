package store

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// OutboxItem 是外发队列中的一条记录(供用户/管理员查询)。
type OutboxItem struct {
	ID            int64      `json:"id"`
	FromAddress   string     `json:"from_address"`
	RcptAddress   string     `json:"rcpt_address"`
	Subject       string     `json:"subject"`
	MessageID     string     `json:"message_id,omitempty"` // 原始邮件 Message-ID(匹配已发送列表用)
	Status        string     `json:"status"`
	SendAt        *time.Time `json:"send_at,omitempty"`
	Attempts      int        `json:"attempts"`
	LastError     string     `json:"last_error,omitempty"`
	NextAttemptAt time.Time  `json:"next_attempt_at"`
	DeliveredAt   *time.Time `json:"delivered_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

// ListOutboxByUser 分页返回某发件人的队列记录(status 非空时过滤)。
// 注:outbox 为追加型队列表,生命周期由 status 驱动,不做 is_deleted 过滤(AGENTS.md §3.1 豁免)。
func (s *Store) ListOutboxByUser(ctx context.Context, fromAddress, status string, page, size int) ([]OutboxItem, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 50
	}
	where := "from_address = $1"
	args := []any{fromAddress}
	if status != "" {
		where += " AND status = $" + strconv.Itoa(len(args)+1)
		args = append(args, status)
	}
	args = append(args, size, (page-1)*size)
	rows, err := s.pool.Query(ctx, `
		SELECT id, from_address, rcpt_address, data, status, send_at, attempts,
		       last_error, next_attempt_at, delivered_at, created_at
		FROM outbox WHERE `+where+`
		ORDER BY created_at DESC
		LIMIT $` + strconv.Itoa(len(args)-1) + ` OFFSET $` + strconv.Itoa(len(args)),
		args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []OutboxItem{} // 空结果返回空数组而非 null,避免前端崩溃
	for rows.Next() {
		var it OutboxItem
		var data []byte
		if err := rows.Scan(&it.ID, &it.FromAddress, &it.RcptAddress, &data, &it.Status,
			&it.SendAt, &it.Attempts, &it.LastError, &it.NextAttemptAt, &it.DeliveredAt, &it.CreatedAt); err != nil {
			return nil, err
		}
		it.Subject = subjectFromRaw(data)
		it.MessageID = messageIDFromRaw(data)
		out = append(out, it)
	}
	return out, rows.Err()
}

// GetOutboxItemByID 按 ID 查询队列记录(供撤回时取 Message-ID 以删除 Sent 副本)。
func (s *Store) GetOutboxItemByID(ctx context.Context, id int64) (*OutboxItem, error) {
	var it OutboxItem
	var data []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, from_address, rcpt_address, data, status, send_at, attempts,
		       last_error, next_attempt_at, delivered_at, created_at
		FROM outbox WHERE id = $1`, id).
		Scan(&it.ID, &it.FromAddress, &it.RcptAddress, &data, &it.Status,
			&it.SendAt, &it.Attempts, &it.LastError, &it.NextAttemptAt, &it.DeliveredAt, &it.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	it.Subject = subjectFromRaw(data)
	it.MessageID = messageIDFromRaw(data)
	return &it, nil
}

// CancelOutboxItem 取消一条未投递的队列任务(撤回):仅本人 + pending + 未投递可撤。
// 返回是否成功取消(不存在/已投递返回 false)。actor 为操作人。
// 注:outbox 为追加型队列表,生命周期由 status 驱动,不做 is_deleted 过滤(AGENTS.md §3.1 豁免)。
func (s *Store) CancelOutboxItem(ctx context.Context, actor int64, fromAddress string, id int64) (bool, error) {
	res, err := s.pool.Exec(ctx, `
		UPDATE outbox SET status = 'cancelled', updated_by = $3, updated_at = now()
		WHERE id = $1 AND from_address = $2 AND status = 'pending' AND delivered_at IS NULL`,
		id, fromAddress, actor)
	if err != nil {
		return false, err
	}
	return res.RowsAffected() > 0, nil
}

// RetryOutboxItem 把投递失败的任务重新置为 pending 等待重投(管理员操作)。
// 返回是否成功重试(仅 failed 状态可重试)。actor 为操作人。
func (s *Store) RetryOutboxItem(ctx context.Context, actor, id int64) (bool, error) {
	res, err := s.pool.Exec(ctx, `
		UPDATE outbox SET status = 'pending', last_error = '', next_attempt_at = now(),
		 updated_by = $2, updated_at = now()
		WHERE id = $1 AND status = 'failed' AND delivered_at IS NULL`, id, actor)
	if err != nil {
		return false, err
	}
	return res.RowsAffected() > 0, nil
}

// RetryAllFailedOutbox 批量把全部失败任务重新排队重投,返回影响行数。actor 为操作人。
// 注:outbox 为追加型队列表,豁免 is_deleted 过滤,同 ListOutboxByUser。
func (s *Store) RetryAllFailedOutbox(ctx context.Context, actor int64) (int64, error) {
	res, err := s.pool.Exec(ctx, `
		UPDATE outbox SET status = 'pending', last_error = '', next_attempt_at = now(),
		 updated_by = $1, updated_at = now()
		WHERE status = 'failed' AND delivered_at IS NULL`, actor)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected(), nil
}

// CancelAllFailedOutbox 批量取消全部失败任务(不再重试),返回影响行数。actor 为操作人。
// 注:outbox 为追加型队列表,豁免 is_deleted 过滤,同 ListOutboxByUser。
func (s *Store) CancelAllFailedOutbox(ctx context.Context, actor int64) (int64, error) {
	res, err := s.pool.Exec(ctx, `
		UPDATE outbox SET status = 'cancelled', updated_by = $1, updated_at = now()
		WHERE status = 'failed' AND delivered_at IS NULL`, actor)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected(), nil
}

// CountOutboxByStatus 按状态统计队列任务数(管理后台)。
// 注:outbox 为追加型队列表,豁免 is_deleted 过滤,同 ListOutboxByUser。
func (s *Store) CountOutboxByStatus(ctx context.Context) (map[string]int64, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT status, count(*) FROM outbox GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var st string
		var n int64
		if err := rows.Scan(&st, &n); err != nil {
			return nil, err
		}
		out[st] = n
	}
	return out, rows.Err()
}

// ListOutboxAll 分页返回全部队列记录(管理员,status 非空时过滤)。
// 注:outbox 为追加型队列表,豁免 is_deleted 过滤,同 ListOutboxByUser。
func (s *Store) ListOutboxAll(ctx context.Context, status string, page, size int) ([]OutboxItem, int64, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 50
	}
	where := "TRUE"
	args := []any{}
	if status != "" {
		where = "status = $1"
		args = append(args, status)
	}
	// COUNT
	var total int64
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM outbox WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, size, (page-1)*size)
	rows, err := s.pool.Query(ctx, `
		SELECT id, from_address, rcpt_address, data, status, send_at, attempts,
		       last_error, next_attempt_at, delivered_at, created_at
		FROM outbox WHERE `+where+`
		ORDER BY created_at DESC
		LIMIT $` + strconv.Itoa(len(args)-1) + ` OFFSET $` + strconv.Itoa(len(args)),
		args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := []OutboxItem{} // 空结果返回空数组而非 null
	for rows.Next() {
		var it OutboxItem
		var data []byte
		if err := rows.Scan(&it.ID, &it.FromAddress, &it.RcptAddress, &data, &it.Status,
			&it.SendAt, &it.Attempts, &it.LastError, &it.NextAttemptAt, &it.DeliveredAt, &it.CreatedAt); err != nil {
			return nil, 0, err
		}
		it.Subject = subjectFromRaw(data)
		it.MessageID = messageIDFromRaw(data)
		out = append(out, it)
	}
	return out, total, rows.Err()
}

// subjectFromRaw 从原始邮件头部解析 Subject(失败返回空串)。
func subjectFromRaw(data []byte) string {
	head := string(data)
	if i := strings.Index(head, "\r\n\r\n"); i >= 0 {
		head = head[:i]
	}
	for _, line := range strings.Split(head, "\r\n") {
		if len(line) == 0 || line[0] == ' ' || line[0] == '\t' {
			continue
		}
		if strings.HasPrefix(strings.ToLower(line), "subject:") {
			v := strings.TrimSpace(line[len("subject:"):])
			if len(v) > 120 {
				v = v[:120] + "..."
			}
			return v
		}
	}
	return ""
}

// messageIDFromRaw 从原始邮件头部解析 Message-ID(失败返回空串)。
func messageIDFromRaw(data []byte) string {
	head := string(data)
	if i := strings.Index(head, "\r\n\r\n"); i >= 0 {
		head = head[:i]
	}
	for _, line := range strings.Split(head, "\r\n") {
		if len(line) == 0 || line[0] == ' ' || line[0] == '\t' {
			continue
		}
		if strings.HasPrefix(strings.ToLower(line), "message-id:") {
			return strings.TrimSpace(line[len("message-id:"):])
		}
	}
	return ""
}
