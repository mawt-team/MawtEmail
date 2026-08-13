package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// MailReviewAudit 是一条邮件审查审计记录(管理员查看用户邮件的行为留痕)。
type MailReviewAudit struct {
	ID           int64     `json:"id"`
	AdminUserID  int64     `json:"admin_user_id"`
	AdminEmail   string    `json:"admin_email"`
	TargetUserID int64     `json:"target_user_id"`
	TargetEmail  string    `json:"target_email"`
	MailID       int64     `json:"mail_id"`
	Action       string    `json:"action"` // list / read
	Reason       string    `json:"reason"`
	CreatedAt    time.Time `json:"created_at"`
}

// RecordMailReview 记录一次邮件审查动作。
// 注:mail_review_audit 为追加型审计表,只入不删,不做 is_deleted 过滤(AGENTS.md §3.1 豁免)。
func (s *Store) RecordMailReview(ctx context.Context, adminID, targetID, mailID int64, action, reason string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO mail_review_audit (admin_user_id, target_user_id, mail_id, action, reason, created_by)
		VALUES ($1, $2, $3, $4, $5, $6)`, adminID, targetID, mailID, action, reason, adminID)
	return err
}

// ListMailReview 分页返回邮件审查审计记录(join 双方邮箱)。
// 注:追加型审计表豁免 is_deleted 过滤,同 RecordMailReview。
func (s *Store) ListMailReview(ctx context.Context, page, size int) ([]MailReviewAudit, int64, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 50
	}
	var total int64
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM mail_review_audit`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT a.id, a.admin_user_id, a.target_user_id, a.mail_id, a.action, a.reason, a.created_at,
		       COALESCE(au.local_part || '@' || ad.name, ''),
		       COALESCE(tu.local_part || '@' || td.name, '')
		FROM mail_review_audit a
		LEFT JOIN users au ON au.id = a.admin_user_id AND NOT au.is_deleted
		LEFT JOIN domains ad ON ad.id = au.domain_id AND NOT ad.is_deleted
		LEFT JOIN users tu ON tu.id = a.target_user_id AND NOT tu.is_deleted
		LEFT JOIN domains td ON td.id = tu.domain_id AND NOT td.is_deleted
		ORDER BY a.created_at DESC
		LIMIT $1 OFFSET $2`, size, (page-1)*size)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := []MailReviewAudit{} // 空结果返回空数组而非 null
	for rows.Next() {
		var a MailReviewAudit
		if err := rows.Scan(&a.ID, &a.AdminUserID, &a.TargetUserID, &a.MailID, &a.Action, &a.Reason, &a.CreatedAt,
			&a.AdminEmail, &a.TargetEmail); err != nil {
			return nil, 0, err
		}
		out = append(out, a)
	}
	return out, total, rows.Err()
}

// MailMeta 是邮件审查列表中的元数据条目(不含正文,防止列表接口泄露内容)。
type MailMeta struct {
	ID           int64      `json:"id"`
	Folder       string     `json:"folder"`
	Subject      string     `json:"subject"`
	FromAddress  string     `json:"from"`
	FromName     string     `json:"from_name"`
	ToAddresses  string     `json:"to"`
	Date         time.Time  `json:"date"`
	SizeBytes    int64      `json:"size"`
	IsRead       bool       `json:"is_read"`
	MessageID    string     `json:"message_id"`
	OutboxStatus string     `json:"outbox_status,omitempty"` // pending/delivered/failed/cancelled(仅 sent;空=无关联队列任务)
	DeliveredAt  *time.Time `json:"delivered_at,omitempty"` // 投递成功时间
	OutboxError  string     `json:"outbox_error,omitempty"` // 最后一次投递错误信息
}

// ListMailMetaByUser 分页返回指定用户的邮件元数据(邮件审查列表用)。
func (s *Store) ListMailMetaByUser(ctx context.Context, userID int64, page, size int) ([]MailMeta, int64, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 50
	}
	var total int64
	if err := s.pool.QueryRow(ctx, `
		SELECT count(*) FROM mail_messages WHERE user_id = $1 AND NOT is_deleted`, userID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT m.id, m.folder, m.subject, m.from_address, m.from_name, m.to_addresses, m.date, m.size_bytes, m.is_read,
		       m.message_id,
		       COALESCE(o.status, '') AS outbox_status,
		       o.delivered_at,
		       COALESCE(o.last_error, '') AS outbox_error
		FROM mail_messages m
		LEFT JOIN LATERAL (
			SELECT status, delivered_at, last_error
			FROM outbox
			WHERE message_id = m.message_id AND m.message_id != ''
			ORDER BY CASE status
				WHEN 'failed' THEN 1
				WHEN 'pending' THEN 2
				WHEN 'cancelled' THEN 3
				WHEN 'delivered' THEN 4
				ELSE 5
			END
			LIMIT 1
		) o ON true
		WHERE m.user_id = $1 AND NOT m.is_deleted
		ORDER BY m.created_at DESC
		LIMIT $2 OFFSET $3`, userID, size, (page-1)*size)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := []MailMeta{} // 空结果返回空数组而非 null
	for rows.Next() {
		var m MailMeta
		if err := rows.Scan(&m.ID, &m.Folder, &m.Subject, &m.FromAddress, &m.FromName, &m.ToAddresses,
			&m.Date, &m.SizeBytes, &m.IsRead, &m.MessageID, &m.OutboxStatus, &m.DeliveredAt, &m.OutboxError); err != nil {
			return nil, 0, err
		}
		out = append(out, m)
	}
	return out, total, rows.Err()
}

// GetMailOwner 返回邮件归属用户 ID(邮件审查越权校验用)。
func (s *Store) GetMailOwner(ctx context.Context, mailID int64) (int64, error) {
	var userID int64
	err := s.pool.QueryRow(ctx, `
		SELECT user_id FROM mail_messages WHERE id = $1 AND NOT is_deleted`, mailID).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	return userID, nil
}
