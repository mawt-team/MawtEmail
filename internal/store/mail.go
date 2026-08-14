package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mawtemail/mawtemail/internal/domain"
)

// MailMessage 是一封邮件的索引元数据。
type MailMessage struct {
	ID               int64      `json:"id"`
	UserID           int64      `json:"user_id"`
	Folder           string     `json:"folder"`
	MaildirRel       string     `json:"-"`
	MessageID        string     `json:"message_id"`
	InReplyTo        string     `json:"-"`
	References       string     `json:"-"`
	Subject          string     `json:"subject"`
	FromAddress      string     `json:"from"`
	FromName         string     `json:"from_name"`
	ToAddresses      string     `json:"to"`
	CcAddresses      string     `json:"cc"`
	Date             time.Time  `json:"date"`
	SizeBytes        int64      `json:"size"`
	IsRead           bool       `json:"is_read"`
	Answered         bool       `json:"answered"` // 已回复(RFC 3501 \Answered 标志,IMAP 用)
	Starred          bool       `json:"starred"`
	Pinned           bool       `json:"pinned"`
	Important        bool       `json:"important"`
	Priority         bool       `json:"priority"`          // 紧急邮件(发件方标记高优先级)
	SnoozeUntil      *time.Time `json:"snooze_until,omitempty"`
	Muted            bool       `json:"muted"`
	ReceiptRequested bool       `json:"receipt_requested"` // 发件方请求已读回执
	ReceiptReceived  bool       `json:"receipt_received"`  // 已收到该邮件的回执
	InviteUID        string     `json:"invite_uid"`        // 会议邀请 UID(空=非邀请)
	InviteOrganizer  string     `json:"invite_organizer"`  // 邀请发起人
	BodyText         string     `json:"-"`
	HTMLBody         string     `json:"-"`
	Snippet          string     `json:"snippet"`
	Note             string     `json:"note"`
	CreatedAt        time.Time  `json:"created_at"`
}

// IndexMail 写入一封邮件的索引(投递/发信时调用)。actor 为操作人(0=系统投递)。
func (s *Store) IndexMail(ctx context.Context, actor int64, m *domain.MailIndex) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO mail_messages
			(user_id, folder, maildir_rel, message_id, in_reply_to, "references", subject, from_address, from_name,
			 to_addresses, cc_addresses, date, size_bytes, body_text, html_body, has_attachment, attachment_names, receipt_requested, priority, external_account_id, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, NULLIF($20, 0), $21, $21)`,
		m.UserID, m.Folder, m.MaildirRel, m.MessageID, m.InReplyTo, m.References, m.Subject, m.FromAddress, m.FromName,
		m.ToAddresses, m.CcAddresses, m.Date, m.SizeBytes, m.BodyText, m.HTMLBody, m.HasAttachment, m.AttachmentNames, m.ReceiptRequested, m.Priority, m.ExternalAccountID, actor)
	return translateErr(err)
}

// ListMails 分页列出某用户某文件夹的邮件(可按字段排序)。
// sortField: date/from/subject/size(空=按日期);sortDir: asc/desc(空=desc)。置顶邮件始终排最前。
func (s *Store) ListMails(ctx context.Context, userID int64, folder string, page, size int, sortField, sortDir string, externalID int64) ([]MailMessage, int64, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 50
	}
	if sortDir != "asc" {
		sortDir = "desc"
	}
	var order string
	switch sortField {
	case "from":
		order = "pinned DESC, from_address " + sortDir + ", date DESC"
	case "subject":
		order = "pinned DESC, subject " + sortDir + ", date DESC"
	case "size":
		order = "pinned DESC, size_bytes " + sortDir + ", date DESC"
	default:
		order = "pinned DESC, date " + sortDir
	}
	var total int64
	extWhere := ""
	countArgs := []any{userID, folder}
	if externalID > 0 {
		extWhere = " AND external_account_id = $3"
		countArgs = append(countArgs, externalID)
	}
	if err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM mail_messages WHERE user_id = $1 AND folder = $2 AND NOT is_deleted`+extWhere,
		countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listWhere := ""
	listArgs := []any{userID, folder}
	if externalID > 0 {
		listWhere = " AND external_account_id = $3"
		listArgs = append(listArgs, externalID)
	}
	listArgs = append(listArgs, size, (page-1)*size)
	limitP, offP := len(listArgs)-1, len(listArgs)
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, folder, maildir_rel, message_id, in_reply_to, "references", subject, from_address, from_name,
		       to_addresses, cc_addresses, date, size_bytes, is_read, answered, starred, pinned, important, priority, snooze_until, muted, body_text, html_body, note, created_at,
		       		       receipt_requested, receipt_received, invite_uid, invite_organizer
		FROM mail_messages
		WHERE user_id = $1 AND folder = $2 AND NOT is_deleted`+listWhere+`
		ORDER BY `+order+`
		LIMIT $`+strconv.Itoa(limitP)+` OFFSET $`+strconv.Itoa(offP), listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []MailMessage
	for rows.Next() {
		m, err := scanMail(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, m)
	}
	return out, total, rows.Err()
}

// listMailPage 通用分页查询:where 必须包含 $1(user_id) 占位,按置顶/日期倒序。
func (s *Store) listMailPage(ctx context.Context, userID int64, where string, page, size int) ([]MailMessage, int64, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 50
	}
	var total int64
	if err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM mail_messages WHERE `+where, userID).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, folder, maildir_rel, message_id, in_reply_to, "references", subject, from_address, from_name,
		       to_addresses, cc_addresses, date, size_bytes, is_read, answered, starred, pinned, important, priority, snooze_until, muted, body_text, html_body, note, created_at,
		       		       receipt_requested, receipt_received, invite_uid, invite_organizer
		FROM mail_messages WHERE `+where+`
		ORDER BY pinned DESC, date DESC
		LIMIT $2 OFFSET $3`, userID, size, (page-1)*size)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []MailMessage
	for rows.Next() {
		m, err := scanMail(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, m)
	}
	return out, total, rows.Err()
}

// ListUnread 列出收件箱未读邮件(「未读」虚拟视图)。
func (s *Store) ListUnread(ctx context.Context, userID int64, page, size int) ([]MailMessage, int64, error) {
	return s.listMailPage(ctx, userID, `user_id = $1 AND folder = 'inbox' AND NOT is_read AND NOT is_deleted`, page, size)
}

// ListStarred 列出跨文件夹星标邮件(「星标」虚拟视图,排除垃圾箱/草稿)。
func (s *Store) ListStarred(ctx context.Context, userID int64, page, size int) ([]MailMessage, int64, error) {
	return s.listMailPage(ctx, userID, `user_id = $1 AND starred AND folder NOT IN ('trash', 'drafts') AND NOT is_deleted`, page, size)
}

// ListRecent 列出近 7 天邮件(「最近」虚拟视图,排除垃圾箱/草稿)。
func (s *Store) ListRecent(ctx context.Context, userID int64, page, size int) ([]MailMessage, int64, error) {
	return s.listMailPage(ctx, userID, `user_id = $1 AND date >= now() - interval '7 days' AND folder NOT IN ('trash', 'drafts') AND NOT is_deleted`, page, size)
}

// ListSnoozed 列出稍后提醒中的邮件(「稍后处理」虚拟视图,snooze_until 未到点)。
func (s *Store) ListSnoozed(ctx context.Context, userID int64, page, size int) ([]MailMessage, int64, error) {
	return s.listMailPage(ctx, userID, `user_id = $1 AND snooze_until > now() AND folder NOT IN ('trash', 'drafts') AND NOT is_deleted`, page, size)
}

// ClearExpiredSnooze 清除已到点的稍后提醒标记(前端定时轮询或列表查询时调用,幂等;系统操作,操作人 0)。
func (s *Store) ClearExpiredSnooze(ctx context.Context, userID int64) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE mail_messages SET snooze_until = NULL, updated_by = 0, updated_at = now()
		WHERE user_id = $1 AND snooze_until IS NOT NULL AND snooze_until <= now() AND NOT is_deleted`, userID)
	return err
}

// IsThreadMuted 判断某会话链是否已被用户静音:链上任意邮件(muted=TRUE)命中即返回 true。
// inReplyTo 为新邮件的 In-Reply-To Message-ID(链上最年轻的可见节点)。
func (s *Store) IsThreadMuted(ctx context.Context, userID int64, inReplyTo string) (bool, error) {
	if inReplyTo == "" {
		return false, nil
	}
	var muted bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM mail_messages
			WHERE user_id = $1 AND muted AND NOT is_deleted
			  AND (message_id = $2 OR in_reply_to = $2 OR "references" LIKE '%' || $2 || '%')
		)`, userID, inReplyTo).Scan(&muted)
	return muted, err
}

// TrashPurgeUser 是启用垃圾箱自动清理的用户及其策略(定时清理任务用)。
// 复用 domain.ArchiveUser 字段结构:Days 为清理天数阈值。
// 注:查询豁免 is_deleted 语义见 ListArchiveUsers(用户表软删过滤仍生效)。
func (s *Store) ListTrashPurgeUsers(ctx context.Context) ([]domain.ArchiveUser, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT p.user_id, u.local_part, d.name,
		       COALESCE(p.trash_auto_purge_days, u.trash_retention_days, 0)
		FROM user_prefs p
		JOIN users u ON u.id = p.user_id
		JOIN domains d ON d.id = u.domain_id
		WHERE COALESCE(p.trash_auto_purge_days, u.trash_retention_days, 0) > 0
		  AND u.is_active AND NOT p.is_deleted AND NOT u.is_deleted AND NOT d.is_deleted`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.ArchiveUser
	for rows.Next() {
		var a domain.ArchiveUser
		if err := rows.Scan(&a.UserID, &a.LocalPart, &a.DomainName, &a.ArchiveDays); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ListTrashBefore 返回用户垃圾箱中早于 cutoff 的邮件(索引记录,定时清理任务用,单批上限 500)。
func (s *Store) ListTrashBefore(ctx context.Context, userID int64, cutoff time.Time) ([]MailMessage, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, folder, maildir_rel, message_id, in_reply_to, "references", subject, from_address, from_name,
		       to_addresses, cc_addresses, date, size_bytes, is_read, answered, starred, pinned, important, priority, snooze_until, muted, body_text, html_body, note, created_at,
		       		       receipt_requested, receipt_received, invite_uid, invite_organizer
		FROM mail_messages
		WHERE user_id = $1 AND folder = 'trash' AND date < $2 AND NOT is_deleted
		ORDER BY date ASC
		LIMIT 500`, userID, cutoff)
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

// ListAllSent 分页列出某用户发出的全部邮件(「所有已发送」虚拟视图,不限实际文件夹,排除垃圾箱)。
func (s *Store) ListAllSent(ctx context.Context, userID int64, fromAddr string, page, size int) ([]MailMessage, int64, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 50
	}
	var total int64
	if err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM mail_messages
		 WHERE user_id = $1 AND lower(from_address) = lower($2) AND folder <> 'trash' AND NOT is_deleted`,
		userID, fromAddr).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, folder, maildir_rel, message_id, in_reply_to, "references", subject, from_address, from_name,
		       to_addresses, cc_addresses, date, size_bytes, is_read, answered, starred, pinned, important, priority, snooze_until, muted, body_text, html_body, note, created_at,
		       		       receipt_requested, receipt_received, invite_uid, invite_organizer
		FROM mail_messages
		WHERE user_id = $1 AND lower(from_address) = lower($2) AND folder <> 'trash' AND NOT is_deleted
		ORDER BY date DESC
		LIMIT $3 OFFSET $4`, userID, fromAddr, size, (page-1)*size)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []MailMessage
	for rows.Next() {
		m, err := scanMail(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, m)
	}
	return out, total, rows.Err()
}

// GetMail 按 ID 查询一封邮件,校验归属。
func (s *Store) GetMail(ctx context.Context, userID, id int64) (*MailMessage, error) {
	m := &MailMessage{}
	var note sql.NullString
	err := s.pool.QueryRow(ctx, `
		SELECT id, user_id, folder, maildir_rel, message_id, in_reply_to, "references", subject, from_address, from_name,
		       to_addresses, cc_addresses, date, size_bytes, is_read, answered, starred, pinned, important, priority, snooze_until, muted, body_text, html_body, note, created_at,
		       		       receipt_requested, receipt_received, invite_uid, invite_organizer
		FROM mail_messages WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, id, userID).
		Scan(&m.ID, &m.UserID, &m.Folder, &m.MaildirRel, &m.MessageID, &m.InReplyTo, &m.References, &m.Subject,
			&m.FromAddress, &m.FromName, &m.ToAddresses, &m.CcAddresses, &m.Date, &m.SizeBytes, &m.IsRead, &m.Answered,
			&m.Starred, &m.Pinned, &m.Important, &m.Priority, &m.SnoozeUntil, &m.Muted, &m.BodyText, &m.HTMLBody, &note, &m.CreatedAt, &m.ReceiptRequested, &m.ReceiptReceived,
			&m.InviteUID, &m.InviteOrganizer)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	m.Note = note.String
	return m, nil
}

// GetMailByRel 按 Maildir 相对路径查询邮件(创建后取回完整记录)。
func (s *Store) GetMailByRel(ctx context.Context, userID int64, rel string) (*MailMessage, error) {
	m := &MailMessage{}
	var note sql.NullString
	err := s.pool.QueryRow(ctx, `
		SELECT id, user_id, folder, maildir_rel, message_id, in_reply_to, "references", subject, from_address, from_name,
		       to_addresses, cc_addresses, date, size_bytes, is_read, answered, starred, pinned, important, priority, snooze_until, muted, body_text, html_body, note, created_at,
		       		       receipt_requested, receipt_received, invite_uid, invite_organizer
		FROM mail_messages WHERE user_id = $1 AND maildir_rel = $2 AND NOT is_deleted`, userID, rel).
		Scan(&m.ID, &m.UserID, &m.Folder, &m.MaildirRel, &m.MessageID, &m.InReplyTo, &m.References, &m.Subject,
			&m.FromAddress, &m.FromName, &m.ToAddresses, &m.CcAddresses, &m.Date, &m.SizeBytes, &m.IsRead, &m.Answered,
			&m.Starred, &m.Pinned, &m.Important, &m.Priority, &m.SnoozeUntil, &m.Muted, &m.BodyText, &m.HTMLBody, &note, &m.CreatedAt, &m.ReceiptRequested, &m.ReceiptReceived,
			&m.InviteUID, &m.InviteOrganizer)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	m.Note = note.String
	return m, nil
}

// UpdateMailFlags 更新已读状态。actor 为操作人。
// 置为已读同时写入最近查看时间(「最新查看」类型筛选,打开详情/批量已读/IMAP \Seen 均走此)。
func (s *Store) UpdateMailFlags(ctx context.Context, actor, userID, id int64, isRead bool) error {
	res, err := s.pool.Exec(ctx,
		`UPDATE mail_messages SET is_read = $3, updated_by = $4, updated_at = now(),
		        viewed_at = CASE WHEN $3 THEN now() ELSE viewed_at END
		 WHERE id = $1 AND user_id = $2 AND NOT is_deleted`,
		id, userID, isRead, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetMailAnswered 更新邮件\Answered 标志(RFC 3501,IMAP STORE/SEARCH 用)。actor 为操作人。
// 置为已回复时同时写入最近回复时间(「最新查看」类型筛选)。
func (s *Store) SetMailAnswered(ctx context.Context, actor, userID, id int64, answered bool) error {
	res, err := s.pool.Exec(ctx,
		`UPDATE mail_messages SET answered = $3, updated_by = $4, updated_at = now(),
		        replied_at = CASE WHEN $3 THEN now() ELSE replied_at END
		 WHERE id = $1 AND user_id = $2 AND NOT is_deleted`,
		id, userID, answered, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetMailStar 更新邮件的星标/置顶状态。actor 为操作人。
// 打红旗时写入最近收藏时间,取消红旗时置 NULL(「最新查看」类型筛选)。
func (s *Store) SetMailStar(ctx context.Context, actor, userID, id int64, starred, pinned bool) error {
	res, err := s.pool.Exec(ctx,
		`UPDATE mail_messages SET starred = $3, pinned = $4, updated_by = $5, updated_at = now(),
		        starred_at = CASE WHEN $3 THEN now() ELSE NULL END
		 WHERE id = $1 AND user_id = $2 AND NOT is_deleted`,
		id, userID, starred, pinned, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetMailFlags 更新邮件的重要度/会话静音/稍后提醒状态(任一参数为 nil 表示不修改)。actor 为操作人。
func (s *Store) SetMailFlags(ctx context.Context, actor, userID, id int64, important, muted *bool, snoozeUntil *time.Time) error {
	sets := []string{"updated_by = $3", "updated_at = now()"}
	args := []any{id, userID, actor}
	if important != nil {
		args = append(args, *important)
		sets = append(sets, fmt.Sprintf("important = $%d", len(args)))
	}
	if muted != nil {
		args = append(args, *muted)
		sets = append(sets, fmt.Sprintf("muted = $%d", len(args)))
	}
	if snoozeUntil != nil {
		args = append(args, *snoozeUntil)
		sets = append(sets, fmt.Sprintf("snooze_until = $%d", len(args)))
	}
	res, err := s.pool.Exec(ctx,
		`UPDATE mail_messages SET `+strings.Join(sets, ", ")+`
		 WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, args...)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateMailNote 更新邮件备注。actor 为操作人。
func (s *Store) UpdateMailNote(ctx context.Context, actor, userID, id int64, note string) error {
	res, err := s.pool.Exec(ctx,
		`UPDATE mail_messages SET note = $3, updated_by = $4, updated_at = now()
		 WHERE id = $1 AND user_id = $2 AND NOT is_deleted`,
		id, userID, note, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateMaildirRel 同步邮件在 Maildir 中的实际路径(如 new→cur 后)。actor 为操作人(0=系统)。
func (s *Store) UpdateMaildirRel(ctx context.Context, actor, userID, id int64, rel string) error {
	res, err := s.pool.Exec(ctx,
		`UPDATE mail_messages SET maildir_rel = $3, updated_by = $4, updated_at = now()
		 WHERE id = $1 AND user_id = $2 AND NOT is_deleted`,
		id, userID, rel, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateMailContent 更新邮件索引内容(草稿保存/重新编辑时调用)。actor 为操作人。
// 草稿保存/重新编辑同时写入最近编辑时间(「最新查看」类型筛选)。
func (s *Store) UpdateMailContent(ctx context.Context, actor, userID, id int64, m *domain.MailIndex) error {
	res, err := s.pool.Exec(ctx, `
		UPDATE mail_messages
		SET message_id = $3, in_reply_to = $4, "references" = $5, subject = $6, from_address = $7, from_name = $8,
		    to_addresses = $9, date = $10, size_bytes = $11, body_text = $12, html_body = $13,
		    maildir_rel = $14, has_attachment = $15, attachment_names = $16, priority = $17, edited_at = now(), updated_by = $18, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted`,
		id, userID, m.MessageID, m.InReplyTo, m.References, m.Subject, m.FromAddress, m.FromName,
		m.ToAddresses, m.Date, m.SizeBytes, m.BodyText, m.HTMLBody, m.MaildirRel, m.HasAttachment, m.AttachmentNames, m.Priority, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// TouchMailActivity 记录邮件的最近活动时间(「最新查看」类型筛选)。
// kind 白名单:viewed_at/replied_at/forwarded_at/edited_at;starred_at 由 SetMailStar 维护。
// actor 为操作人。同列总是更新为最新操作时间(最近一次查看/回复/转发/编辑)。
func (s *Store) TouchMailActivity(ctx context.Context, actor, userID, id int64, kind string) error {
	switch kind {
	case "viewed_at", "replied_at", "forwarded_at", "edited_at":
	default:
		return fmt.Errorf("未知的活动类型: %s", kind)
	}
	res, err := s.pool.Exec(ctx,
		fmt.Sprintf(`UPDATE mail_messages SET %s = now(), updated_by = $3, updated_at = now()
		 WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, kind),
		id, userID, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// MoveMail 移动邮件到其他文件夹(如收件箱→垃圾箱)。actor 为操作人。
func (s *Store) MoveMail(ctx context.Context, actor, userID, id int64, folder string) (*MailMessage, error) {
	res, err := s.pool.Exec(ctx,
		`UPDATE mail_messages SET folder = $3, updated_by = $4, updated_at = now()
		 WHERE id = $1 AND user_id = $2 AND NOT is_deleted`,
		id, userID, folder, actor)
	if err != nil {
		return nil, err
	}
	if res.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return s.GetMail(ctx, userID, id)
}

// UpdateMailInvite 记录会议邀请标识(投递时解析 text/calendar 后调用)。actor 为操作人(0=系统)。
func (s *Store) UpdateMailInvite(ctx context.Context, actor, userID, id int64, uid, organizer string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE mail_messages SET invite_uid = $3, invite_organizer = $4, updated_by = $5, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, id, userID, uid, organizer, actor)
	return err
}

// MarkReceiptReceivedByMessageID 标记某封已发送邮件已收到回执(按 Message-ID,回执投递时调用)。
// actor 为操作人(0=系统投递)。
func (s *Store) MarkReceiptReceivedByMessageID(ctx context.Context, actor, userID int64, messageID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE mail_messages SET receipt_received = TRUE, updated_by = $3, updated_at = now()
		WHERE user_id = $1 AND message_id = $2 AND NOT is_deleted`, userID, messageID, actor)
	return err
}

// DeleteMail 软删除邮件索引(Maildir 文件由调用方另行物理删除)。actor 为操作人。
func (s *Store) DeleteMail(ctx context.Context, actor, userID, id int64) error {
	res, err := s.pool.Exec(ctx,
		`UPDATE mail_messages SET is_deleted = TRUE, deleted_by = $3, deleted_at = now(),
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

// SearchFilter 是搜索的可选过滤条件(全部可省略)。
// 时间条件按邮件 Date 过滤:Since 含边界,Before 不含。
// 多值字段行内 OR、行间 AND(对标网易高级搜索面板)。
type SearchFilter struct {
	From          []string  // 发件人(子串匹配,多值 OR)
	To            []string  // 收件人(子串匹配,多值 OR)
	Subject       []string  // 主题(子串匹配,多值 OR)
	Body          []string  // 正文(子串匹配,多值 OR)
	Attach        []string  // 附件名(子串匹配,多值 OR)
	LabelIDs      []int64   // 标签(命中任一)
	Since         time.Time // 起始日期(含)
	Before        time.Time // 截止日期(不含)
	HasAttachment *bool     // 是否含附件(nil=不过滤)
	Unread        *bool     // 未读范围(nil=不限;true=仅未读;false=仅已读)
	Important     *bool     // 红旗范围(nil=不限)
	ExternalID    int64     // 账户范围(0=不限;-1=本地账户;>0=外部账户 id)
	Folder        string    // 限定文件夹(空=全部)
}

// SearchMails 按关键字搜索(标题/发件人/收件人/正文):
// 加权 tsvector 命中按 ts_rank_cd 相关度排序(主题 A>发收人 B>正文 C),
// ILIKE 兑底中文等非分词命中(相关度 0,按日期排在加权命中之后)。
// filter 可叠加发件人/收件人/日期区间/附件/文件夹条件。
func (s *Store) SearchMails(ctx context.Context, userID int64, q string, filter SearchFilter, page, size int) ([]MailMessage, int64, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 50
	}
	q = strings.TrimSpace(q)

	// 动态条件:参数从 $1 起顺序编号,追加条件时计数
	// q 为空时支持纯筛选条件查询(如往来邮件按 from/to 过滤)
	args := []any{userID}
	conds := []string{
		`user_id = $1`,
		`NOT is_deleted`,
	}
	if q != "" {
		like := "%" + q + "%"
		args = append(args, q, like)
		conds = append(conds, fmt.Sprintf(`(search_tsv @@ plainto_tsquery('simple', $%d)
			OR subject ILIKE $%d OR from_address ILIKE $%d OR to_addresses ILIKE $%d OR body_text ILIKE $%d)`,
			len(args)-1, len(args), len(args), len(args), len(args)))
	}
	addCond := func(format string, val any) {
		args = append(args, val)
		conds = append(conds, fmt.Sprintf(format, len(args)))
	}
	// 多值子串条件:行内 OR、行间 AND
	addLikeGroup := func(col string, vals []string) {
		if len(vals) == 0 {
			return
		}
		parts := make([]string, len(vals))
		for i, v := range vals {
			args = append(args, "%"+v+"%")
			parts[i] = fmt.Sprintf(col+" ILIKE $%d", len(args))
		}
		conds = append(conds, "("+strings.Join(parts, " OR ")+")")
	}
	addLikeGroup("from_address", filter.From)
	addLikeGroup("to_addresses", filter.To)
	addLikeGroup("subject", filter.Subject)
	addLikeGroup("body_text", filter.Body)
	addLikeGroup("attachment_names", filter.Attach)
	if len(filter.LabelIDs) > 0 {
		args = append(args, filter.LabelIDs)
		conds = append(conds, fmt.Sprintf(
			`EXISTS(SELECT 1 FROM mail_label_links lk WHERE lk.mail_id = mail_messages.id AND NOT lk.is_deleted AND lk.label_id = ANY($%d))`, len(args)))
	}
	if !filter.Since.IsZero() {
		addCond(`date >= $%d`, filter.Since)
	}
	if !filter.Before.IsZero() {
		addCond(`date < $%d`, filter.Before)
	}
	if filter.HasAttachment != nil {
		addCond(`has_attachment = $%d`, *filter.HasAttachment)
	}
	if filter.Unread != nil {
		addCond(`is_read = $%d`, !*filter.Unread)
	}
	if filter.Important != nil {
		addCond(`important = $%d`, *filter.Important)
	}
	if filter.ExternalID > 0 {
		addCond(`external_account_id = $%d`, filter.ExternalID)
	} else if filter.ExternalID == -1 {
		conds = append(conds, `external_account_id IS NULL`)
	}
	if filter.Folder != "" {
		addCond(`folder = $%d`, filter.Folder)
	}
	where := strings.Join(conds, " AND ")

	// 排序:有关键词时按全文相关度,纯筛选(q 为空)时仅按日期(避免引用不存在的 $2)
	orderBy := `ORDER BY date DESC`
	if q != "" {
		orderBy = `ORDER BY ts_rank_cd(search_tsv, plainto_tsquery('simple', $2)) DESC, date DESC`
	}

	// 分页参数编号:追加条件之后的两个参数
	limit := len(args) + 1
	offset := len(args) + 2
	args = append(args, size, (page-1)*size)

	var total int64
	if err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM mail_messages WHERE `+where, args[:len(args)-2]...).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, folder, maildir_rel, message_id, in_reply_to, "references", subject, from_address, from_name,
		       to_addresses, cc_addresses, date, size_bytes, is_read, answered, starred, pinned, important, priority, snooze_until, muted, body_text, html_body, note, created_at,
		       		       receipt_requested, receipt_received, invite_uid, invite_organizer
		FROM mail_messages
		WHERE `+where+`
		`+orderBy+`
		LIMIT $`+strconv.Itoa(limit)+` OFFSET $`+strconv.Itoa(offset),
		args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []MailMessage
	for rows.Next() {
		m, err := scanMail(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, m)
	}
	return out, total, rows.Err()
}

// ListOpts 是列表视图过滤条件(账户页签 + 快捷筛选 + 标签分类,G21–24)。
type ListOpts struct {
	View       string // 虚拟视图:unread/starred/recent/snoozed/all_sent;空=真实文件夹(Folder)
	Folder     string // View 为空时的真实文件夹
	MeAddr     string // 当前账户地址(all_sent 与 @我 用)
	ExternalID int64  // 账户页签:0=全部;-1=本地账户;>0=外部账户 id
	Unread     bool   // 仅未读
	Important  bool   // 仅红旗
	HasAttach  bool   // 含附件
	AtMe       bool   // @我:to_addresses 包含 MeAddr
	LabelIDs   []int64 // 仅含任一指定标签(收件箱分类 chips,对标网易分类筛选)
	NoLabel    bool   // 仅未打任何标签(「未分类」chip)
	RecentType string // 最近查看类型(recent 视图专属):""=全部;viewed/replied/forwarded/edited/starred
}

// ListMailsOpts 按视图+快捷过滤分页列表,返回 条目/总数/视图内未读数(工具栏「N 封未读」)。
func (s *Store) ListMailsOpts(ctx context.Context, userID int64, o ListOpts, page, size int, sortField, sortDir string) ([]MailMessage, int64, int64, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 50
	}
	if sortDir != "asc" {
		sortDir = "desc"
	}
	conds := []string{`user_id = $1`, `NOT is_deleted`}
	args := []any{userID}
	add := func(format string, val any) {
		args = append(args, val)
		conds = append(conds, fmt.Sprintf(format, len(args)))
	}
	switch o.View {
	case "unread":
		conds = append(conds, `folder = 'inbox' AND NOT is_read`)
	case "starred":
		conds = append(conds, `starred AND folder NOT IN ('trash', 'drafts')`)
	case "recent":
		conds = append(conds, `date >= now() - interval '7 days' AND folder NOT IN ('trash', 'drafts')`)
		// 「最新查看」类型筛选(最近查看/回复/转发/编辑/收藏,时间戳由对应操作写入)
		switch o.RecentType {
		case "viewed":
			conds = append(conds, `viewed_at >= now() - interval '7 days'`)
		case "replied":
			conds = append(conds, `replied_at >= now() - interval '7 days'`)
		case "forwarded":
			conds = append(conds, `forwarded_at >= now() - interval '7 days'`)
		case "edited":
			conds = append(conds, `edited_at >= now() - interval '7 days'`)
		case "starred":
			conds = append(conds, `starred_at >= now() - interval '7 days'`)
		}
	case "snoozed":
		conds = append(conds, `snooze_until > now() AND folder NOT IN ('trash', 'drafts')`)
	case "all_sent":
		add(`lower(from_address) = lower($%d)`, o.MeAddr)
		conds = append(conds, `folder <> 'trash'`)
	case "subscriptions":
		// 订阅邮件:基于管理员配置的匹配关键词分类,仅包含收件箱/归档邮件
		conds = append(conds, s.classificationWhere(ctx, "subscription"))
	case "ads":
		// 广告邮件:基于管理员配置的匹配关键词分类,仅包含收件箱/归档邮件
		conds = append(conds, s.classificationWhere(ctx, "ads"))
	default:
		add(`folder = $%d`, o.Folder)
	}
	if o.ExternalID > 0 {
		add(`external_account_id = $%d`, o.ExternalID)
	} else if o.ExternalID == -1 {
		conds = append(conds, `external_account_id IS NULL`)
	}
	if o.Unread {
		conds = append(conds, `NOT is_read`)
	}
	if o.Important {
		conds = append(conds, `important`)
	}
	if o.HasAttach {
		conds = append(conds, `has_attachment`)
	}
	if o.AtMe && o.MeAddr != "" {
		add(`to_addresses ILIKE $%d`, "%"+o.MeAddr+"%")
	}
	// 标签分类(收件箱顶部分类 chips,对标网易「账单/注册/…」):
	// 含任一指定标签用 EXISTS(mail_label_links 软删兼容);「未分类」用 NOT EXISTS
	if len(o.LabelIDs) > 0 {
		add(`EXISTS (SELECT 1 FROM mail_label_links ll WHERE ll.mail_id = mail_messages.id AND ll.label_id = ANY($%d) AND NOT ll.is_deleted)`, o.LabelIDs)
	}
	if o.NoLabel {
		conds = append(conds, `NOT EXISTS (SELECT 1 FROM mail_label_links ll WHERE ll.mail_id = mail_messages.id AND NOT ll.is_deleted)`)
	}
	where := strings.Join(conds, " AND ")
	var order string
	switch sortField {
	case "from":
		order = "pinned DESC, from_address " + sortDir + ", date DESC"
	case "subject":
		order = "pinned DESC, subject " + sortDir + ", date DESC"
	case "size":
		order = "pinned DESC, size_bytes " + sortDir + ", date DESC"
	default:
		order = "pinned DESC, date " + sortDir
	}
	var total, unread int64
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM mail_messages WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, 0, err
	}
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM mail_messages WHERE `+where+` AND NOT is_read`, args...).Scan(&unread); err != nil {
		return nil, 0, 0, err
	}
	args = append(args, size, (page-1)*size)
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, folder, maildir_rel, message_id, in_reply_to, "references", subject, from_address, from_name,
		       to_addresses, cc_addresses, date, size_bytes, is_read, answered, starred, pinned, important, priority, snooze_until, muted, body_text, html_body, note, created_at,
		       				       receipt_requested, receipt_received, invite_uid, invite_organizer
		FROM mail_messages WHERE `+where+`
		ORDER BY `+order+`
		LIMIT $`+strconv.Itoa(len(args)-1)+` OFFSET $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		return nil, 0, 0, err
	}
	defer rows.Close()

	var out []MailMessage
	for rows.Next() {
		m, err := scanMail(rows)
		if err != nil {
			return nil, 0, 0, err
		}
		out = append(out, m)
	}
	return out, total, unread, rows.Err()
}

// MailExternalIDs 批量查询邮件的外部账户来源(账户页签/按备注名分组;本地邮件无条目)。
func (s *Store) MailExternalIDs(ctx context.Context, ids []int64) (map[int64]int64, error) {
	out := map[int64]int64{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, external_account_id FROM mail_messages
		WHERE id = ANY($1) AND external_account_id IS NOT NULL`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, ext int64
		if err := rows.Scan(&id, &ext); err != nil {
			return nil, err
		}
		out[id] = ext
	}
	return out, rows.Err()
}

// MailboxUnread 返回用户各文件夹未读数。
func (s *Store) MailboxUnread(ctx context.Context, userID int64) (map[string]int64, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT folder, count(*) FROM mail_messages
		WHERE user_id = $1 AND NOT is_read AND NOT is_deleted
		GROUP BY folder`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string]int64{}
	for rows.Next() {
		var f string
		var n int64
		if err := rows.Scan(&f, &n); err != nil {
			return nil, err
		}
		out[f] = n
	}
	return out, rows.Err()
}

// MailboxTotals 返回每个文件夹的邮件总数(账户页签封数统计)。
func (s *Store) MailboxTotals(ctx context.Context, userID int64) (map[string]int64, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT folder, count(*) FROM mail_messages
		WHERE user_id = $1 AND NOT is_deleted
		GROUP BY folder`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string]int64{}
	for rows.Next() {
		var f string
		var n int64
		if err := rows.Scan(&f, &n); err != nil {
			return nil, err
		}
		out[f] = n
	}
	return out, rows.Err()
}

// MailboxRecentCount 返回最近查看视图(近 7 天非 trash/drafts)的邮件总数,与 ListMailsOpts 过滤一致.
func (s *Store) MailboxRecentCount(ctx context.Context, userID int64) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx, `
		SELECT count(*) FROM mail_messages
		WHERE user_id = $1 AND NOT is_deleted
		  AND date >= now() - interval '7 days' AND folder NOT IN ('trash', 'drafts')`, userID).Scan(&n)
	return n, err
}

// classificationWhere 根据管理员配置的分类关键词动态生成 SQL WHERE 条件;
// category 为 "subscription" 或 "ads";数据库无规则时回退到硬编码默认值。
func (s *Store) classificationWhere(ctx context.Context, category string) string {
	fields := s.LoadClassificationKeywords(ctx, category)
	var parts []string
	for field, keywords := range fields {
		// 仅允许白名单字段名,防止注入
		col := ""
		switch field {
		case "from_address":
			col = "from_address"
		case "subject":
			col = "subject"
		case "body":
			col = "body_text"
		case "header":
			// 邮件原文不入库;在已索引的常用头字段中匹配。
			col = "concat_ws(' ', subject, from_address, to_addresses, cc_addresses, message_id)"
		default:
			continue
		}
		for _, kw := range keywords {
			// 转义 LIKE 通配符、反斜杠与单引号(防 SQL 注入与语法破坏);
			// 必须先转义反斜杠,否则后续 \% / \_ 的转义序列会被二次转义
			escaped := strings.ReplaceAll(kw, `\`, `\\`)
			escaped = strings.ReplaceAll(strings.ReplaceAll(escaped, `%`, `\%`), `_`, `\_`)
			escaped = strings.ReplaceAll(escaped, `'`, `''`)
			parts = append(parts, `lower(`+col+`) LIKE '%`+escaped+`%' ESCAPE '\'`)
		}
	}
	if len(parts) == 0 {
		// 无关键词时返回永假条件,避免语法错误
		return `folder IN ('inbox', 'archive') AND FALSE`
	}
	return `folder IN ('inbox', 'archive') AND (` + strings.Join(parts, " OR ") + `)`
}

// MailboxSubscriptionCount 返回订阅邮件虚拟视图的总数与未读数.
func (s *Store) MailboxSubscriptionCount(ctx context.Context, userID int64) (total, unread int64, err error) {
	where := s.classificationWhere(ctx, "subscription")
	err = s.pool.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE NOT is_read)
		FROM mail_messages
		WHERE user_id = $1 AND NOT is_deleted AND `+where, userID).Scan(&total, &unread)
	return
}

// MailboxAdsCount 返回广告邮件虚拟视图的总数与未读数.
func (s *Store) MailboxAdsCount(ctx context.Context, userID int64) (total, unread int64, err error) {
	where := s.classificationWhere(ctx, "ads")
	err = s.pool.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE NOT is_read)
		FROM mail_messages
		WHERE user_id = $1 AND NOT is_deleted AND `+where, userID).Scan(&total, &unread)
	return
}

// MailboxSizes 返回用户各文件夹邮件占用的字节数(按 mail_messages.size_bytes 汇总).
func (s *Store) MailboxSizes(ctx context.Context, userID int64) (map[string]int64, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT folder, COALESCE(SUM(size_bytes), 0) FROM mail_messages
		WHERE user_id = $1 AND NOT is_deleted
		GROUP BY folder`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string]int64{}
	for rows.Next() {
		var f string
		var n int64
		if err := rows.Scan(&f, &n); err != nil {
			return nil, err
		}
		out[f] = n
	}
	return out, rows.Err()
}

// scanMail 从行中扫描 MailMessage。
func scanMail(rows pgx.Rows) (MailMessage, error) {
	var m MailMessage
	var note sql.NullString
	err := rows.Scan(&m.ID, &m.UserID, &m.Folder, &m.MaildirRel, &m.MessageID, &m.InReplyTo, &m.References, &m.Subject,
		&m.FromAddress, &m.FromName, &m.ToAddresses, &m.CcAddresses, &m.Date, &m.SizeBytes, &m.IsRead, &m.Answered,
		&m.Starred, &m.Pinned, &m.Important, &m.Priority, &m.SnoozeUntil, &m.Muted, &m.BodyText, &m.HTMLBody, &note, &m.CreatedAt, &m.ReceiptRequested, &m.ReceiptReceived,
		&m.InviteUID, &m.InviteOrganizer)
	if err != nil {
		return m, err
	}
	m.Note = note.String
	return m, nil
}

// ListOldInbox 返回收件箱中早于 cutoff 的邮件(自动归档任务用,单批上限 500)。
func (s *Store) ListOldInbox(ctx context.Context, userID int64, cutoff time.Time) ([]MailMessage, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, folder, maildir_rel, message_id, in_reply_to, "references", subject, from_address, from_name,
		       to_addresses, cc_addresses, date, size_bytes, is_read, answered, starred, pinned, important, priority, snooze_until, muted, body_text, html_body, note, created_at,
		       		       receipt_requested, receipt_received, invite_uid, invite_organizer
		FROM mail_messages
		WHERE user_id = $1 AND folder = 'inbox' AND date < $2 AND NOT is_deleted
		ORDER BY date DESC
		LIMIT 500`, userID, cutoff)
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

// GetMailByMessageID 按 Message-ID 查询邮件(供回复时取 References 链)。
func (s *Store) GetMailByMessageID(ctx context.Context, userID int64, messageID string) (*MailMessage, error) {
	m := &MailMessage{}
	var note sql.NullString
	err := s.pool.QueryRow(ctx, `
		SELECT id, user_id, folder, maildir_rel, message_id, in_reply_to, "references", subject, from_address, from_name,
		       to_addresses, cc_addresses, date, size_bytes, is_read, answered, starred, pinned, important, priority, snooze_until, muted, body_text, html_body, note, created_at,
		       		       receipt_requested, receipt_received, invite_uid, invite_organizer
		FROM mail_messages WHERE user_id = $1 AND message_id = $2 AND NOT is_deleted`, userID, messageID).
		Scan(&m.ID, &m.UserID, &m.Folder, &m.MaildirRel, &m.MessageID, &m.InReplyTo, &m.References, &m.Subject,
			&m.FromAddress, &m.FromName, &m.ToAddresses, &m.CcAddresses, &m.Date, &m.SizeBytes, &m.IsRead, &m.Answered,
			&m.Starred, &m.Pinned, &m.Important, &m.Priority, &m.SnoozeUntil, &m.Muted, &m.BodyText, &m.HTMLBody, &note, &m.CreatedAt, &m.ReceiptRequested, &m.ReceiptReceived,
			&m.InviteUID, &m.InviteOrganizer)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	m.Note = note.String
	return m, nil
}

// MailThreadInfo 是列表响应中一封信的线程归属。
// ThreadID 为线程根邮件 id(References 链最老可见邮件),ThreadSize 为组内总数。
type MailThreadInfo struct {
	ThreadID   int64 `json:"thread_id"`
	ThreadSize int64 `json:"thread_size"`
}

// ResolveThreads 为一批邮件解析线程归属:沿 References 链(按出现顺序)
// 找第一个已入库的 Message-ID 作为线程根;链上均不可见时以自身为根。
// 返回 map[mailID]MailThreadInfo。
func (s *Store) ResolveThreads(ctx context.Context, userID int64, mails []MailMessage) (map[int64]MailThreadInfo, error) {
	out := make(map[int64]MailThreadInfo, len(mails))
	if len(mails) == 0 {
		return out, nil
	}

	// 收集所有 References 中出现的 Message-ID 作为候选根
	candidates := map[string]bool{}
	for _, m := range mails {
		for _, ref := range strings.Fields(m.References) {
			candidates[ref] = true
		}
	}
	if len(candidates) == 0 {
		for _, m := range mails {
			out[m.ID] = MailThreadInfo{ThreadID: m.ID, ThreadSize: 1}
		}
		return out, nil
	}
	ids := make([]string, 0, len(candidates))
	for id := range candidates {
		ids = append(ids, id)
	}

	// 查询候选根在本用户邮箱中的邮件 id
	rootIDs := map[string]int64{}
	rows, err := s.pool.Query(ctx,
		`SELECT message_id, id FROM mail_messages WHERE user_id = $1 AND message_id = ANY($2) AND NOT is_deleted`,
		userID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var mid string
		var id int64
		if err := rows.Scan(&mid, &id); err != nil {
			return nil, err
		}
		rootIDs[mid] = id
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// 每封邮件:References 链上第一个可见的 Message-ID 即线程根
	roots := map[int64]bool{} // 线程根邮件 id 集合
	for _, m := range mails {
		tid := m.ID
		for _, ref := range strings.Fields(m.References) {
			if id, ok := rootIDs[ref]; ok {
				tid = id
				break
			}
		}
		out[m.ID] = MailThreadInfo{ThreadID: tid, ThreadSize: 1}
		roots[tid] = true
	}

	// 统计每个线程根的消息总数(含跨页:message_id 或 references 命中根)。
	// 单条批量聚合查询替代逐根 COUNT(N+1);根不在本页的线程保持按本页计数。
	rootMIDs := make([]string, 0, len(roots))
	for _, m := range mails {
		if roots[m.ID] && m.MessageID != "" {
			rootMIDs = append(rootMIDs, m.MessageID)
		}
	}
	if len(rootMIDs) > 0 {
		counts := map[string]int64{}
		crows, err := s.pool.Query(ctx, `
			SELECT t.mid, count(m.id)
			FROM unnest($2::text[]) AS t(mid)
			LEFT JOIN mail_messages m
			       ON m.user_id = $1 AND NOT m.is_deleted
			      AND (m.message_id = t.mid OR m."references" LIKE '%' || t.mid || '%')
			GROUP BY t.mid`, userID, rootMIDs)
		if err != nil {
			return nil, err
		}
		for crows.Next() {
			var mid string
			var n int64
			if err := crows.Scan(&mid, &n); err != nil {
				crows.Close()
				return nil, err
			}
			counts[mid] = n
		}
		if err := crows.Err(); err != nil {
			crows.Close()
			return nil, err
		}
		crows.Close()
		for _, m := range mails {
			if roots[m.ID] {
				out[m.ID] = MailThreadInfo{ThreadID: m.ID, ThreadSize: counts[m.MessageID]}
			}
		}
	}
	return out, nil
}
