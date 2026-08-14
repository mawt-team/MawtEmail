package store

import (
	"context"
	"fmt"
	"time"
)

// MailTracking 是一条邮件追踪记录(按收件人记录已读状态)。
type MailTracking struct {
	Recipient string     `json:"recipient"`
	IsRead    bool       `json:"is_read"`
	ReadAt    *time.Time `json:"read_at"`
}

// TrackingMail 是追踪记录列表中的一行:按收件人展开,同时带出原邮件主题与发信时间。
type TrackingMail struct {
	ID        int64      `json:"id"`
	MailID    int64      `json:"mail_id"`
	MessageID string     `json:"message_id"`
	Subject   string     `json:"subject"`
	Recipient string     `json:"recipient"`
	Date      time.Time  `json:"date"`
	Important bool       `json:"important"`
	IsRead    bool       `json:"is_read"`
	ReadAt    *time.Time `json:"read_at"`
}

// TrackingListFilter 是追踪记录列表的筛选条件。
type TrackingListFilter struct {
	Status    string // all / read / unread
	Important bool   // true=仅重要邮件
	Search    string // 主题或收件人模糊匹配
}

// trackingListWhere 构造 WHERE 子句与参数。
func trackingListWhere(userID int64, f TrackingListFilter) ([]string, []any) {
	conds := []string{"t.user_id = $1", "NOT t.is_deleted", "NOT m.is_deleted"}
	args := []any{userID}
	add := func(format string, vals ...any) {
		start := len(args) + 1
		args = append(args, vals...)
		placeholders := make([]any, 0, len(vals))
		for i := range vals {
			placeholders = append(placeholders, start+i)
		}
		conds = append(conds, fmt.Sprintf(format, placeholders...))
	}
	switch f.Status {
	case "read":
		conds = append(conds, "t.is_read")
	case "unread":
		conds = append(conds, "NOT t.is_read")
	}
	if f.Important {
		conds = append(conds, "m.important")
	}
	if f.Search != "" {
		add(`(m.subject ILIKE $%d OR t.recipient ILIKE $%d)`, "%"+f.Search+"%", "%"+f.Search+"%")
	}
	return conds, args
}

// CreateMailTracking 发信时登记一条邮件追踪记录(幂等:同邮件同收件人已存在则忽略)。
func (s *Store) CreateMailTracking(ctx context.Context, userID int64, messageID, recipient, token string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO mail_tracking (user_id, message_id, recipient, token, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $1, $1)
		ON CONFLICT (user_id, message_id, recipient) WHERE NOT is_deleted DO NOTHING`,
		userID, messageID, recipient, token)
	return err
}

// MarkTrackingRead 收件人加载追踪像素时标记已读(幂等:已读记录保留首次时间)。
func (s *Store) MarkTrackingRead(ctx context.Context, token string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE mail_tracking
		SET is_read = TRUE, read_at = COALESCE(read_at, now()), updated_by = 0, updated_at = now()
		WHERE token = $1 AND NOT is_deleted`, token)
	return err
}

// ListMailTracking 返回某封邮件各收件人的追踪状态(按收件人排序)。
func (s *Store) ListMailTracking(ctx context.Context, userID int64, messageID string) ([]MailTracking, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT recipient, is_read, read_at FROM mail_tracking
		WHERE user_id = $1 AND message_id = $2 AND NOT is_deleted
		ORDER BY id`, userID, messageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []MailTracking{}
	for rows.Next() {
		var it MailTracking
		if err := rows.Scan(&it.Recipient, &it.IsRead, &it.ReadAt); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// CountTrackingMails 返回当前用户追踪记录汇总统计。
func (s *Store) CountTrackingMails(ctx context.Context, userID int64, f TrackingListFilter) (total, read, unread int64, err error) {
	// Summary cards always describe the active search/importance scope, not the
	// selected read/unread page filter.
	f.Status = "all"
	conds, args := trackingListWhere(userID, f)
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + joinConds(conds)
	}
	err = s.pool.QueryRow(ctx, `
		SELECT COUNT(*), COUNT(*) FILTER (WHERE t.is_read), COUNT(*) FILTER (WHERE NOT t.is_read)
		FROM mail_tracking t
		LEFT JOIN mail_messages m ON m.user_id = t.user_id AND m.message_id = t.message_id
		`+where, args...).Scan(&total, &read, &unread)
	return
}

// ListTrackingMails 返回当前用户的追踪记录列表(按发信时间倒序,支持分页)。
func (s *Store) ListTrackingMails(ctx context.Context, userID int64, f TrackingListFilter, page, size int) ([]TrackingMail, int64, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 50
	}

	conds, args := trackingListWhere(userID, f)
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + joinConds(conds)
	}

	var total int64
	if err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM mail_tracking t
		LEFT JOIN mail_messages m ON m.user_id = t.user_id AND m.message_id = t.message_id
		`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	queryArgs := append([]any{}, args...)
	queryArgs = append(queryArgs, size, (page-1)*size)
	offsetIdx := len(args) + 1
	limitIdx := len(args) + 2

	rows, err := s.pool.Query(ctx, `
		SELECT t.id, COALESCE(m.id, 0), t.message_id, COALESCE(m.subject, ''), t.recipient,
		       COALESCE(m.date, t.created_at), COALESCE(m.important, FALSE), t.is_read, t.read_at
		FROM mail_tracking t
		LEFT JOIN mail_messages m ON m.user_id = t.user_id AND m.message_id = t.message_id
		`+where+`
		ORDER BY COALESCE(m.date, t.created_at) DESC
		LIMIT $`+fmt.Sprint(limitIdx)+` OFFSET $`+fmt.Sprint(offsetIdx), queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := []TrackingMail{}
	for rows.Next() {
		var it TrackingMail
		if err := rows.Scan(&it.ID, &it.MailID, &it.MessageID, &it.Subject, &it.Recipient,
			&it.Date, &it.Important, &it.IsRead, &it.ReadAt); err != nil {
			return nil, 0, err
		}
		items = append(items, it)
	}
	return items, total, rows.Err()
}

// joinConds 用 AND 连接条件(辅助函数)。
func joinConds(conds []string) string {
	out := ""
	for i, c := range conds {
		if i > 0 {
			out += " AND "
		}
		out += c
	}
	return out
}
