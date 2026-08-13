package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// ListMailboxMails 返回某用户某文件夹的全部邮件(按 id 升序,即 IMAP 序号顺序)。
// 与分页版 ListMails 不同,IMAP 需要完整快照以支持 FETCH/STORE/EXPUNGE。
func (s *Store) ListMailboxMails(ctx context.Context, userID int64, folder string) ([]MailMessage, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, folder, maildir_rel, message_id, in_reply_to, "references", subject, from_address, from_name,
		       to_addresses, cc_addresses, date, size_bytes, is_read, answered, starred, pinned, important, priority, snooze_until, muted, body_text, html_body, note, created_at,
		       receipt_requested, receipt_received, invite_uid, invite_organizer
		FROM mail_messages
		WHERE user_id = $1 AND folder = $2 AND NOT is_deleted
		ORDER BY id`, userID, folder)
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

// MailboxUIDNext 返回用户下一个可用的 IMAP UID(全部邮件 max(id)+1,无邮件时 1)。
// 注:有意不过滤 is_deleted——UID 必须单调递增,软删行也占用序号(IMAP UID 语义)。
func (s *Store) MailboxUIDNext(ctx context.Context, userID int64) (int64, error) {
	var next int64
	if err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(MAX(id), 0) + 1 FROM mail_messages WHERE user_id = $1`, userID).Scan(&next); err != nil {
		return 0, err
	}
	return next, nil
}

// EnsureUIDValidity 确保 imap_state 中有该文件夹的记录并返回 UIDVALIDITY。
// 首访时插入记录(UIDVALIDITY 取当前 Unix 秒时间戳,须在 32 位无符号范围内,
// 数据库重建后自动失效,客户端全量重同步)。
func (s *Store) EnsureUIDValidity(ctx context.Context, userID int64, folder string) (int64, error) {
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO imap_state (user_id, folder, uid_validity, created_by, updated_by)
		VALUES ($1, $2, EXTRACT(EPOCH FROM now())::bigint, $1, $1)
		ON CONFLICT (user_id, folder) WHERE NOT is_deleted DO NOTHING`, userID, folder); err != nil {
		return 0, err
	}
	var v int64
	if err := s.pool.QueryRow(ctx,
		`SELECT uid_validity FROM imap_state WHERE user_id = $1 AND folder = $2 AND NOT is_deleted`,
		userID, folder).Scan(&v); err != nil {
		return 0, err
	}
	return v, nil
}

// ListImapMailboxes 列出用户通过 IMAP CREATE 注册的自定义文件夹(不含内置文件夹)。
func (s *Store) ListImapMailboxes(ctx context.Context, userID int64) ([]string, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT folder FROM imap_state WHERE user_id = $1 AND NOT is_deleted ORDER BY folder`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var f string
		if err := rows.Scan(&f); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// CreateImapMailbox 注册一个 IMAP 自定义文件夹,返回其 UIDVALIDITY。
func (s *Store) CreateImapMailbox(ctx context.Context, userID int64, folder string) (int64, error) {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO imap_state (user_id, folder, uid_validity, created_by, updated_by)
		VALUES ($1, $2, EXTRACT(EPOCH FROM now())::bigint, $1, $1)
		ON CONFLICT (user_id, folder) WHERE NOT is_deleted DO NOTHING`, userID, folder)
	if err != nil {
		return 0, err
	}
	var v int64
	if err := s.pool.QueryRow(ctx,
		`SELECT uid_validity FROM imap_state WHERE user_id = $1 AND folder = $2 AND NOT is_deleted`,
		userID, folder).Scan(&v); err != nil {
		return 0, err
	}
	return v, nil
}

// DeleteImapMailbox 软注销一个 IMAP 自定义文件夹。actor 为操作人。
func (s *Store) DeleteImapMailbox(ctx context.Context, actor, userID int64, folder string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE imap_state SET is_deleted = TRUE, deleted_by = $3, deleted_at = now(),
		 updated_by = $3, updated_at = now()
		 WHERE user_id = $1 AND folder = $2 AND NOT is_deleted`, userID, folder, actor)
	return err
}

// RenameImapMailbox 重命名 IMAP 文件夹(imap_state 与 mail_messages 中的 folder 同步)。actor 为操作人。
func (s *Store) RenameImapMailbox(ctx context.Context, actor, userID int64, from, to string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx,
		`UPDATE imap_state SET folder = $3, updated_by = $4, updated_at = now()
		 WHERE user_id = $1 AND folder = $2 AND NOT is_deleted`,
		userID, from, to, actor); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE mail_messages SET folder = $3, updated_by = $4, updated_at = now()
		 WHERE user_id = $1 AND folder = $2 AND NOT is_deleted`,
		userID, from, to, actor); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ListSubscriptions 返回用户订阅的文件夹列表(RFC 3501 LSUB)。
func (s *Store) ListSubscriptions(ctx context.Context, userID int64) ([]string, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT folder FROM imap_subscriptions WHERE user_id = $1 AND NOT is_deleted ORDER BY folder`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var f string
		if err := rows.Scan(&f); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// SubscribeMailbox 持久化一条订阅(重复订阅幂等)。actor 为操作人。
func (s *Store) SubscribeMailbox(ctx context.Context, actor, userID int64, folder string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO imap_subscriptions (user_id, folder, created_by, updated_by)
		VALUES ($1, $2, $3, $3)
		ON CONFLICT (user_id, folder) DO UPDATE SET is_deleted = FALSE, deleted_at = NULL, updated_by = $3, updated_at = now()`,
		userID, folder, actor)
	return err
}

// UnsubscribeMailbox 软删除一条订阅(未订阅时幂等成功)。actor 为操作人。
func (s *Store) UnsubscribeMailbox(ctx context.Context, actor, userID int64, folder string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE imap_subscriptions SET is_deleted = TRUE, deleted_by = $3, deleted_at = now(),
		 updated_by = $3, updated_at = now()
		 WHERE user_id = $1 AND folder = $2 AND NOT is_deleted`, userID, folder, actor)
	return err
}

// MailboxExists 判断文件夹是否存在(内置四文件夹或已注册的自定义文件夹)。
func (s *Store) MailboxExists(ctx context.Context, userID int64, folder string) (bool, error) {
	switch folder {
	case "inbox", "sent", "trash", "drafts", "archive":
		return true, nil
	}
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM imap_state WHERE user_id = $1 AND folder = $2 AND NOT is_deleted`,
		userID, folder).Scan(&n)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}
	return n > 0, nil
}
