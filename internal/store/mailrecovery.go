package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// RecoverableMail 是处于可恢复期的已删除邮件(邮件误删恢复列表用)。
type RecoverableMail struct {
	ID          int64     `json:"id"`
	Subject     string    `json:"subject"`
	FromAddress string    `json:"from"`
	FromName    string    `json:"from_name"`
	Folder      string    `json:"folder"`
	SizeBytes   int64     `json:"size"`
	Date        time.Time `json:"date"`
	PurgedAt    time.Time `json:"purged_at"`
	MaildirRel  string    `json:"-"`
}

// PurgeMailToRecovery 把邮件标记为「已彻底删除但可恢复」:软删索引 + 记录 purged_at,
// 并把 maildir 路径更新为 Recovery 目录下的新路径。actor 为操作人。
func (s *Store) PurgeMailToRecovery(ctx context.Context, actor, userID, id int64, newRel string) error {
	res, err := s.pool.Exec(ctx, `
		UPDATE mail_messages
		SET is_deleted = TRUE, deleted_by = $3, deleted_at = now(), purged_at = now(),
		    maildir_rel = $4, updated_by = $3, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, id, userID, actor, newRel)
	if err != nil {
		return translateErr(err)
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListRecoverableMails 返回用户在保留期内可恢复的邮件(按删除时间倒序)。
// days <= 0 表示不保留,直接返回空列表。
func (s *Store) ListRecoverableMails(ctx context.Context, userID int64, days, limit int) ([]RecoverableMail, error) {
	out := []RecoverableMail{}
	if days <= 0 {
		return out, nil
	}
	if limit < 1 || limit > 500 {
		limit = 200
	}
	cutoff := time.Now().AddDate(0, 0, -days)
	rows, err := s.pool.Query(ctx, `
		SELECT id, subject, from_address, from_name, folder, size_bytes, date, purged_at, maildir_rel
		FROM mail_messages
		WHERE user_id = $1 AND is_deleted AND purged_at IS NOT NULL AND purged_at > $2
		ORDER BY purged_at DESC
		LIMIT $3`, userID, cutoff, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var m RecoverableMail
		if err := rows.Scan(&m.ID, &m.Subject, &m.FromAddress, &m.FromName, &m.Folder,
			&m.SizeBytes, &m.Date, &m.PurgedAt, &m.MaildirRel); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetRecoverableMail 按 ID 取可恢复邮件(校验归属与保留期)。
func (s *Store) GetRecoverableMail(ctx context.Context, userID, id int64, days int) (*RecoverableMail, error) {
	if days <= 0 {
		return nil, ErrNotFound
	}
	cutoff := time.Now().AddDate(0, 0, -days)
	var m RecoverableMail
	err := s.pool.QueryRow(ctx, `
		SELECT id, subject, from_address, from_name, folder, size_bytes, date, purged_at, maildir_rel
		FROM mail_messages
		WHERE id = $1 AND user_id = $2 AND is_deleted AND purged_at IS NOT NULL AND purged_at > $3`,
		id, userID, cutoff).
		Scan(&m.ID, &m.Subject, &m.FromAddress, &m.FromName, &m.Folder,
			&m.SizeBytes, &m.Date, &m.PurgedAt, &m.MaildirRel)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// RecoverMail 恢复误删邮件:取消软删、清空 purged_at,并把路径改回目标文件夹的新路径。
// folder 为恢复后的索引文件夹(默认 trash)。actor 为操作人。
func (s *Store) RecoverMail(ctx context.Context, actor, userID, id int64, folder, newRel string) error {
	res, err := s.pool.Exec(ctx, `
		UPDATE mail_messages
		SET is_deleted = FALSE, deleted_by = 0, deleted_at = NULL, purged_at = NULL,
		    folder = $4, maildir_rel = $5, updated_by = $3, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND is_deleted AND purged_at IS NOT NULL`,
		id, userID, actor, folder, newRel)
	if err != nil {
		return translateErr(err)
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListExpiredRecovery 返回超过保留期的可恢复邮件(后台物理清理用,单批上限 limit)。
func (s *Store) ListExpiredRecovery(ctx context.Context, before time.Time, limit int) ([]MailMessage, error) {
	if limit < 1 || limit > 500 {
		limit = 200
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, folder, maildir_rel, message_id, in_reply_to, "references", subject, from_address, from_name,
		       to_addresses, cc_addresses, date, size_bytes, is_read, answered, starred, pinned, important, priority,
		       snooze_until, muted, body_text, html_body, note, created_at,
		       receipt_requested, receipt_received, invite_uid, invite_organizer
		FROM mail_messages
		WHERE is_deleted AND purged_at IS NOT NULL AND purged_at < $1
		ORDER BY purged_at
		LIMIT $2`, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []MailMessage
	for rows.Next() {
		m, err := scanMail(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ClearMailPurged 清空 purged_at(文件已物理删除后调用,使该行退出可恢复列表;系统操作,操作人 0)。
func (s *Store) ClearMailPurged(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE mail_messages SET purged_at = NULL, updated_by = 0, updated_at = now() WHERE id = $1`, id)
	return err
}
