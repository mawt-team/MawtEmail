package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/mawtemail/mawtemail/internal/domain"
)

// GetUserPrefs 返回用户偏好;无记录时返回默认(全部关闭)。
func (s *Store) GetUserPrefs(ctx context.Context, userID int64) (*domain.UserPrefs, error) {
	p := &domain.UserPrefs{UserID: userID}
	err := s.pool.QueryRow(ctx, `
		SELECT user_id, auto_reply_enabled, auto_reply_subject, auto_reply_body,
		       forward_enabled, forward_address, archive_enabled, archive_days,
		       notify_enabled, notify_sound, undo_send_seconds, load_remote_images,
		       list_density, reply_prefix, trash_auto_purge_days, quota_warn_percent, compose_font_size, avatar,
		       appearance_mode, appearance_accent, appearance_font, appearance_font_size, appearance_radius,
		       appearance_custom_accent, appearance_custom_bg,
		       hide_sender_detail, read_show_forward_detail, no_auto_load_attach, quick_views_hidden, quick_views,
		       task_remind_minutes, task_duration_minutes, task_show_weeks, task_week_start, delay_send_minutes,
		       always_receipt,
		       account_notes, account_order, account_calendar, blacklist, whitelist,
		       account_delay_send, account_blacklist, account_whitelist, account_auto_reply, account_forward, lock_hash,
		       login_geo_fence, mfa_policy, mfa_trust_days,
		       thread_aggregate_enabled, show_sender_avatar, promo_aggregate_enabled,
		       mark_read_after_open, show_quick_folders,
		       folder_visibility, show_large_attachments,
		       imap_enabled, pop3_enabled, thread_default_expanded, account_default_collapsed,
		       organize_auto_filter_important, organize_auto_classify_label
		FROM user_prefs WHERE user_id = $1 AND NOT is_deleted`, userID).
		Scan(&p.UserID, &p.AutoReplyEnabled, &p.AutoReplySubject, &p.AutoReplyBody,
			&p.ForwardEnabled, &p.ForwardAddress, &p.ArchiveEnabled, &p.ArchiveDays,
			&p.NotifyEnabled, &p.NotifySound, &p.UndoSendSeconds, &p.LoadRemoteImages,
			&p.ListDensity, &p.ReplyPrefix, &p.TrashAutoPurgeDays, &p.QuotaWarnPercent, &p.ComposeFontSize, &p.Avatar,
			&p.AppearanceMode, &p.AppearanceAccent, &p.AppearanceFont, &p.AppearanceFontSize, &p.AppearanceRadius,
			&p.AppearanceCustomAccent, &p.AppearanceCustomBg,
			&p.HideSenderDetail, &p.ReadShowForward, &p.NoAutoLoadAttach, &p.QuickViewsHidden, &p.QuickViews,
			&p.TaskRemindMinutes, &p.TaskDurationMinutes, &p.TaskShowWeeks, &p.TaskWeekStart, &p.DelaySendMinutes,
			&p.AlwaysReceipt,
			&p.AccountNotes, &p.AccountOrder, &p.AccountCalendar, &p.Blacklist, &p.Whitelist,
			&p.AccountDelaySend, &p.AccountBlacklist, &p.AccountWhitelist, &p.AccountAutoReply, &p.AccountForward, &p.LockHash,
			&p.LoginGeoFence, &p.MfaPolicy, &p.MfaTrustDays,
			&p.ThreadAggregateEnabled, &p.ShowSenderAvatar, &p.PromoAggregateEnabled,
			&p.MarkReadAfterOpen, &p.ShowQuickFolders,
			&p.FolderVisibility, &p.ShowLargeAttachments,
			&p.ImapEnabled, &p.Pop3Enabled, &p.ThreadDefaultExpanded, &p.AccountDefaultCollapsed,
			&p.OrganizeAutoFilterImportant, &p.OrganizeAutoClassifyLabel)
	if err == pgx.ErrNoRows {
		return &domain.UserPrefs{UserID: userID, ListDensity: "compact", ReplyPrefix: "language",
			QuotaWarnPercent: 90, ComposeFontSize: 14, UndoSendSeconds: 10,
			TaskRemindMinutes: 10, TaskDurationMinutes: 60, TaskWeekStart: "mon",
			MfaPolicy: "off", MfaTrustDays: 30,
			ThreadAggregateEnabled: true, ShowSenderAvatar: true, PromoAggregateEnabled: true,
			MarkReadAfterOpen: true, ShowQuickFolders: true,
			FolderVisibility: "{}", ShowLargeAttachments: true,
			ImapEnabled: true, Pop3Enabled: true}, nil
	}
	if err != nil {
		return nil, err
	}
	return p, nil
}

// UpsertUserPrefs 保存用户偏好。actor 为操作人。
func (s *Store) UpsertUserPrefs(ctx context.Context, actor int64, p *domain.UserPrefs) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO user_prefs (user_id, auto_reply_enabled, auto_reply_subject, auto_reply_body,
		                        forward_enabled, forward_address, archive_enabled, archive_days,
		                        notify_enabled, notify_sound, undo_send_seconds, load_remote_images,
		                        list_density, reply_prefix, trash_auto_purge_days, quota_warn_percent, compose_font_size, avatar,
		                        appearance_mode, appearance_accent, appearance_font, appearance_font_size, appearance_radius,
		                        appearance_custom_accent, appearance_custom_bg,
		                        hide_sender_detail, read_show_forward_detail, no_auto_load_attach, quick_views_hidden, quick_views,
		                        task_remind_minutes, task_duration_minutes, task_show_weeks, task_week_start, delay_send_minutes,
		                        always_receipt,
		                        account_notes, account_order, account_calendar, blacklist, whitelist,
		                        account_delay_send, account_blacklist, account_whitelist, account_auto_reply, account_forward, lock_hash,
		                        login_geo_fence, mfa_policy, mfa_trust_days,
		                        thread_aggregate_enabled, show_sender_avatar, promo_aggregate_enabled,
		                        mark_read_after_open, show_quick_folders,
		                        folder_visibility, show_large_attachments,
		                        imap_enabled, pop3_enabled, thread_default_expanded, account_default_collapsed,
		                        organize_auto_filter_important, organize_auto_classify_label,
		                        created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23,
		        $24, $25, $26, $27, $28, $29, $30, $31, $32, $33, $34, $35, $36, $37, $38, $39, $40, $41, $42, $43, $44, $45, $46, $47,
		        $48, $49, $50, $51, $52, $53, $54, $55, $56, $57, $58, $59, $60, $61, $62, $63, $64, $65)
		ON CONFLICT (user_id) DO UPDATE SET
			auto_reply_enabled = EXCLUDED.auto_reply_enabled,
			auto_reply_subject = EXCLUDED.auto_reply_subject,
			auto_reply_body    = EXCLUDED.auto_reply_body,
			forward_enabled    = EXCLUDED.forward_enabled,
			forward_address    = EXCLUDED.forward_address,
			archive_enabled    = EXCLUDED.archive_enabled,
			archive_days       = EXCLUDED.archive_days,
			notify_enabled     = EXCLUDED.notify_enabled,
			notify_sound       = EXCLUDED.notify_sound,
			undo_send_seconds  = EXCLUDED.undo_send_seconds,
			load_remote_images = EXCLUDED.load_remote_images,
			list_density       = EXCLUDED.list_density,
			reply_prefix       = EXCLUDED.reply_prefix,
			trash_auto_purge_days = EXCLUDED.trash_auto_purge_days,
			quota_warn_percent = EXCLUDED.quota_warn_percent,
			compose_font_size  = EXCLUDED.compose_font_size,
			avatar             = EXCLUDED.avatar,
			appearance_mode    = EXCLUDED.appearance_mode,
			appearance_accent  = EXCLUDED.appearance_accent,
			appearance_font    = EXCLUDED.appearance_font,
			appearance_font_size = EXCLUDED.appearance_font_size,
			appearance_radius  = EXCLUDED.appearance_radius,
			appearance_custom_accent = EXCLUDED.appearance_custom_accent,
			appearance_custom_bg    = EXCLUDED.appearance_custom_bg,
			hide_sender_detail = EXCLUDED.hide_sender_detail,
			read_show_forward_detail = EXCLUDED.read_show_forward_detail,
			no_auto_load_attach = EXCLUDED.no_auto_load_attach,
			quick_views_hidden = EXCLUDED.quick_views_hidden,
			quick_views        = EXCLUDED.quick_views,
			task_remind_minutes = EXCLUDED.task_remind_minutes,
			task_duration_minutes = EXCLUDED.task_duration_minutes,
			task_show_weeks    = EXCLUDED.task_show_weeks,
			task_week_start    = EXCLUDED.task_week_start,
			delay_send_minutes = EXCLUDED.delay_send_minutes,
			always_receipt     = EXCLUDED.always_receipt,
			account_notes      = EXCLUDED.account_notes,
			account_order      = EXCLUDED.account_order,
			account_calendar   = EXCLUDED.account_calendar,
			blacklist          = EXCLUDED.blacklist,
			whitelist          = EXCLUDED.whitelist,
			account_delay_send = EXCLUDED.account_delay_send,
			account_blacklist  = EXCLUDED.account_blacklist,
			account_whitelist  = EXCLUDED.account_whitelist,
			account_auto_reply = EXCLUDED.account_auto_reply,
			account_forward    = EXCLUDED.account_forward,
			lock_hash          = EXCLUDED.lock_hash,
			login_geo_fence    = EXCLUDED.login_geo_fence,
			mfa_policy         = EXCLUDED.mfa_policy,
			mfa_trust_days     = EXCLUDED.mfa_trust_days,
			thread_aggregate_enabled = EXCLUDED.thread_aggregate_enabled,
			show_sender_avatar       = EXCLUDED.show_sender_avatar,
			promo_aggregate_enabled  = EXCLUDED.promo_aggregate_enabled,
			mark_read_after_open     = EXCLUDED.mark_read_after_open,
			show_quick_folders       = EXCLUDED.show_quick_folders,
			folder_visibility        = EXCLUDED.folder_visibility,
			show_large_attachments   = EXCLUDED.show_large_attachments,
			imap_enabled             = EXCLUDED.imap_enabled,
			pop3_enabled             = EXCLUDED.pop3_enabled,
			thread_default_expanded  = EXCLUDED.thread_default_expanded,
			account_default_collapsed = EXCLUDED.account_default_collapsed,
			organize_auto_filter_important = EXCLUDED.organize_auto_filter_important,
			organize_auto_classify_label   = EXCLUDED.organize_auto_classify_label,
			updated_by         = EXCLUDED.updated_by,
			updated_at         = now(),
			is_deleted         = FALSE,
			deleted_by         = 0,
			deleted_at         = NULL`,
		p.UserID, p.AutoReplyEnabled, p.AutoReplySubject, p.AutoReplyBody,
		p.ForwardEnabled, p.ForwardAddress, p.ArchiveEnabled, p.ArchiveDays,
		p.NotifyEnabled, p.NotifySound, p.UndoSendSeconds, p.LoadRemoteImages,
		p.ListDensity, p.ReplyPrefix, p.TrashAutoPurgeDays, p.QuotaWarnPercent, p.ComposeFontSize, p.Avatar,
		p.AppearanceMode, p.AppearanceAccent, p.AppearanceFont, p.AppearanceFontSize, p.AppearanceRadius,
		p.AppearanceCustomAccent, p.AppearanceCustomBg,
		p.HideSenderDetail, p.ReadShowForward, p.NoAutoLoadAttach, p.QuickViewsHidden, p.QuickViews,
		p.TaskRemindMinutes, p.TaskDurationMinutes, p.TaskShowWeeks, p.TaskWeekStart, p.DelaySendMinutes,
		p.AlwaysReceipt,
		p.AccountNotes, p.AccountOrder, p.AccountCalendar, p.Blacklist, p.Whitelist,
		p.AccountDelaySend, p.AccountBlacklist, p.AccountWhitelist, p.AccountAutoReply, p.AccountForward, p.LockHash,
		p.LoginGeoFence, p.MfaPolicy, p.MfaTrustDays,
		p.ThreadAggregateEnabled, p.ShowSenderAvatar, p.PromoAggregateEnabled,
		p.MarkReadAfterOpen, p.ShowQuickFolders,
		p.FolderVisibility, p.ShowLargeAttachments,
		p.ImapEnabled, p.Pop3Enabled, p.ThreadDefaultExpanded, p.AccountDefaultCollapsed,
		p.OrganizeAutoFilterImportant, p.OrganizeAutoClassifyLabel,
		actor, actor) // $65=updated_by(占位符共 65 个)
	return err
}

// ListFilters 返回指定账号下的全部过滤规则。accountID=0 表示本地账号。
func (s *Store) ListFilters(ctx context.Context, userID, accountID int64) ([]domain.MailFilter, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, account_id, field, pattern, action, folder, value, active
		FROM mail_filters WHERE user_id = $1 AND account_id = $2 AND NOT is_deleted ORDER BY id`, userID, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.MailFilter{} // 空结果返回空数组而非 null
	for rows.Next() {
		var f domain.MailFilter
		if err := rows.Scan(&f.ID, &f.UserID, &f.AccountID, &f.Field, &f.Pattern, &f.Action, &f.Folder, &f.Value, &f.Active); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// CreateFilter 创建过滤规则。actor 为操作人。
func (s *Store) CreateFilter(ctx context.Context, actor int64, f *domain.MailFilter) (*domain.MailFilter, error) {
	err := s.pool.QueryRow(ctx, `
		INSERT INTO mail_filters (user_id, account_id, field, pattern, action, folder, value, active, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)
		RETURNING id, user_id, account_id, field, pattern, action, folder, value, active`,
		f.UserID, f.AccountID, f.Field, f.Pattern, f.Action, f.Folder, f.Value, f.Active, actor).
		Scan(&f.ID, &f.UserID, &f.AccountID, &f.Field, &f.Pattern, &f.Action, &f.Folder, &f.Value, &f.Active)
	if err != nil {
		return nil, translateErr(err)
	}
	return f, nil
}

// DeleteFilter 软删除过滤规则,校验归属。actor 为操作人。
func (s *Store) DeleteFilter(ctx context.Context, actor, userID, id int64) error {
	res, err := s.pool.Exec(ctx,
		`UPDATE mail_filters SET is_deleted = TRUE, deleted_by = $1, deleted_at = now(), updated_by = $1, updated_at = now()
		WHERE id = $2 AND user_id = $3 AND NOT is_deleted`, actor, id, userID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetFilterActive 更新过滤规则的启停状态,返回更新后的规则。actor 为操作人。
func (s *Store) SetFilterActive(ctx context.Context, actor, userID, id int64, active bool) (*domain.MailFilter, error) {
	var f domain.MailFilter
	err := s.pool.QueryRow(ctx, `
		UPDATE mail_filters SET active = $3, updated_by = $4, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted
		RETURNING id, user_id, account_id, field, pattern, action, folder, value, active`,
		id, userID, active, actor).
		Scan(&f.ID, &f.UserID, &f.AccountID, &f.Field, &f.Pattern, &f.Action, &f.Folder, &f.Value, &f.Active)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, translateErr(err)
	}
	return &f, nil
}

// GetLockHash 返回用户安全锁哈希(空=未设置)。
func (s *Store) GetLockHash(ctx context.Context, userID int64) (string, error) {
	var hash string
	err := s.pool.QueryRow(ctx,
		`SELECT lock_hash FROM user_prefs WHERE user_id = $1 AND NOT is_deleted`, userID).Scan(&hash)
	if err == pgx.ErrNoRows {
		return "", nil
	}
	return hash, err
}

// SetLockHash 更新用户安全锁哈希(hash 为空=清除)。actor 为操作人。
func (s *Store) SetLockHash(ctx context.Context, actor, userID int64, hash string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE user_prefs SET lock_hash = $3, updated_by = $2, updated_at = now()
		WHERE user_id = $1 AND NOT is_deleted`, userID, actor, hash)
	return err
}

// ListArchiveUsers 返回启用了自动归档的用户及其策略(定时归档任务用)。
func (s *Store) ListArchiveUsers(ctx context.Context) ([]domain.ArchiveUser, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT p.user_id, u.local_part, d.name, p.archive_days
		FROM user_prefs p
		JOIN users u ON u.id = p.user_id
		JOIN domains d ON d.id = u.domain_id
		WHERE p.archive_enabled AND p.archive_days > 0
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
