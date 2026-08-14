// Package store 提供 PostgreSQL 数据访问:域、用户、别名的持久化。
package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mawtemail/mawtemail/internal/domain"
)

// ErrNotFound 表示记录不存在。
var ErrNotFound = errors.New("记录不存在")

// ErrConflict 表示唯一约束冲突(如重复的用户名)。
var ErrConflict = errors.New("记录已存在")

// ErrLastAdmin prevents removal of the final active administrator account.
var ErrLastAdmin = errors.New("cannot delete the last active administrator")

// Store 封装 PostgreSQL 连接池。
var ErrQuotaExceeded = errors.New("quota exceeded")

// ErrMailListMemberLimit 表示邮件群成员数达到群主账户配置的上限。
var ErrMailListMemberLimit = errors.New("mail list member limit exceeded")

type Store struct {
	pool *pgxpool.Pool
}

// Open 建立数据库连接池并验证连通性。
func Open(ctx context.Context, dsn string) (*Store, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("创建连接池: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("数据库连接失败: %w", err)
	}
	return &Store{pool: pool}, nil
}

// Close 释放连接池。
func (s *Store) Close() {
	s.pool.Close()
}

// Pool 返回底层连接池(供队列等模块复用)。
func (s *Store) Pool() *pgxpool.Pool {
	return s.pool
}

// Migrate 执行 migrations 目录下未应用的 SQL 迁移。
func (s *Store) Migrate(ctx context.Context, dir string) error {
	return s.migrate(ctx, dir)
}

// ---------------------------------------------------------------------------
// 域
// ---------------------------------------------------------------------------

// CreateDomain 创建域名。若设为主域,先清除其他主域标记。actor 为操作人(0=系统)。
func (s *Store) CreateDomain(ctx context.Context, actor int64, d *domain.Domain) (*domain.Domain, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if d.IsPrimary {
		if _, err := tx.Exec(ctx,
			`UPDATE domains SET is_primary = FALSE, updated_by = $1, updated_at = now() WHERE is_primary AND NOT is_deleted`,
			actor); err != nil {
			return nil, err
		}
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO domains (name, is_primary, dkim_private_key, dkim_public_key, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $5)
		RETURNING id, name, is_primary, dkim_private_key, dkim_public_key, created_at`,
		d.Name, d.IsPrimary, d.DKIMPrivateKey, d.DKIMPublicKey, actor,
	).Scan(&d.ID, &d.Name, &d.IsPrimary, &d.DKIMPrivateKey, &d.DKIMPublicKey, &d.CreatedAt)
	if err != nil {
		return nil, translateErr(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return d, nil
}

// GetDomainByName 按域名查询,不区分大小写。
func (s *Store) GetDomainByName(ctx context.Context, name string) (*domain.Domain, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	d := &domain.Domain{}
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, is_primary, dkim_private_key, dkim_public_key, created_at
		FROM domains WHERE name = $1 AND NOT is_deleted`, name).
		Scan(&d.ID, &d.Name, &d.IsPrimary, &d.DKIMPrivateKey, &d.DKIMPublicKey, &d.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return d, nil
}

// GetPrimaryDomain 返回主域名名称;无主域时返回空串。
func (s *Store) GetPrimaryDomain(ctx context.Context) string {
	var name string
	err := s.pool.QueryRow(ctx, `
		SELECT name FROM domains WHERE is_primary AND NOT is_deleted LIMIT 1`).Scan(&name)
	if err != nil {
		return ""
	}
	return name
}

// EnsureDomain 确保域名存在(幂等):已存在则原样返回,不存在则创建。
// 供启动时根据配置自动 bootstrap 主域使用,避免容器首启后还需手工建域。
func (s *Store) EnsureDomain(ctx context.Context, name string, primary bool) (*domain.Domain, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	d, err := s.GetDomainByName(ctx, name)
	if err == nil {
		return d, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	return s.CreateDomain(ctx, 0, &domain.Domain{Name: name, IsPrimary: primary})
}

// ListDomains 返回全部域名。
func (s *Store) ListDomains(ctx context.Context) ([]domain.Domain, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, is_primary, dkim_private_key, dkim_public_key, created_at
		FROM domains WHERE NOT is_deleted ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Domain
	for rows.Next() {
		var d domain.Domain
		if err := rows.Scan(&d.ID, &d.Name, &d.IsPrimary, &d.DKIMPrivateKey, &d.DKIMPublicKey, &d.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// GetDomainByID 按 ID 查询域名(域范围校验/DNS 指引用)。
func (s *Store) GetDomainByID(ctx context.Context, id int64) (*domain.Domain, error) {
	d := &domain.Domain{}
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, is_primary, dkim_private_key, dkim_public_key, created_at
		FROM domains WHERE id = $1 AND NOT is_deleted`, id).
		Scan(&d.ID, &d.Name, &d.IsPrimary, &d.DKIMPrivateKey, &d.DKIMPublicKey, &d.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return d, nil
}

// UpdateDomainDKIM 保存域的 DKIM 密钥对。actor 为操作人(0=系统)。
func (s *Store) UpdateDomainDKIM(ctx context.Context, actor, id int64, priv, pub string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE domains SET dkim_private_key = $2, dkim_public_key = $3, updated_by = $4, updated_at = now()
		 WHERE id = $1 AND NOT is_deleted`,
		id, priv, pub, actor)
	return err
}

// DeleteDomain 软删除域,并级联软删其下用户、别名、邮件组与成员。actor 为操作人。
func (s *Store) DeleteDomain(ctx context.Context, actor, id int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	softDel := func(table, where string) error {
		_, err := tx.Exec(ctx,
			`UPDATE `+table+` SET is_deleted = TRUE, deleted_by = $2, deleted_at = now(),
			 updated_by = $2, updated_at = now() WHERE `+where+` AND NOT is_deleted`, id, actor)
		return err
	}
	// 先软删邮件组成员(经 mail_lists 关联),再删组/别名/用户,最后删域本身
	if err := softDel("mail_list_members",
		`list_id IN (SELECT id FROM mail_lists WHERE domain_id = $1)`); err != nil {
		return err
	}
	if err := softDel("mail_lists", `domain_id = $1`); err != nil {
		return err
	}
	if err := softDel("aliases", `domain_id = $1`); err != nil {
		return err
	}
	if err := softDel("users", `domain_id = $1`); err != nil {
		return err
	}
	res, err := tx.Exec(ctx,
		`UPDATE domains SET is_deleted = TRUE, deleted_by = $2, deleted_at = now(),
		 updated_by = $2, updated_at = now() WHERE id = $1 AND NOT is_deleted`, id, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return tx.Commit(ctx)
}

// ---------------------------------------------------------------------------
// 用户
// ---------------------------------------------------------------------------

// CreateUser 创建邮箱用户。QuotaBytes 为 0 表示不限制容量(负值归一为 0),
// 默认值由调用方按 limits.default_user_quota_bytes 传入。actor 为操作人。
func (s *Store) CreateUser(ctx context.Context, actor int64, u *domain.User) (*domain.User, error) {
	if u.QuotaBytes < 0 {
		u.QuotaBytes = 0
	}
	err := s.pool.QueryRow(ctx, `
		INSERT INTO users (domain_id, local_part, password_hash, display_name, quota_bytes, is_admin, is_active, trusted_email, status, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)
		RETURNING id, domain_id, local_part, password_hash, display_name,
		          quota_bytes, used_bytes, is_admin, is_active, trusted_email, status, totp_secret, totp_enabled, created_at`,
		u.DomainID, u.LocalPart, u.PasswordHash, u.DisplayName, u.QuotaBytes, u.IsAdmin, u.IsActive, u.TrustedEmail, u.Status, actor,
	).Scan(&u.ID, &u.DomainID, &u.LocalPart, &u.PasswordHash, &u.DisplayName,
		&u.QuotaBytes, &u.UsedBytes, &u.IsAdmin, &u.IsActive, &u.TrustedEmail, &u.Status, &u.TotpSecret, &u.TotpEnabled, &u.CreatedAt)
	if err != nil {
		return nil, translateErr(err)
	}
	return u, nil
}

// GetUserByEmail 按完整邮箱地址查询用户,并返回所属域名。
func (s *Store) GetUserByEmail(ctx context.Context, email string) (*domain.User, string, error) {
	at := strings.LastIndex(email, "@")
	if at <= 0 || at == len(email)-1 {
		return nil, "", fmt.Errorf("无效的邮箱地址: %q", email)
	}
	local := email[:at]
	dom := strings.ToLower(email[at+1:])

	u := &domain.User{}
	var domainName string
	err := s.pool.QueryRow(ctx, `
		SELECT u.id, u.domain_id, u.local_part, u.password_hash, u.display_name,
		       u.quota_bytes, u.used_bytes, u.is_admin, u.is_active, u.trusted_email, u.status, u.totp_secret, u.totp_enabled, u.created_at,
		       u.max_mails, u.cloud_max_file_bytes, u.max_group_recipients, u.cloud_retain_days, u.cloud_quota_bytes,
		       u.cloud_ttl_days, u.max_filter_rules, u.max_aggregate_rules, u.max_contact_groups, u.max_mail_list_members, u.max_mail_templates,
		       u.max_devices, u.max_external_accounts, u.max_notes, u.mail_recovery_days, u.trash_retention_days,
		       d.name
		FROM users u JOIN domains d ON d.id = u.domain_id
		WHERE d.name = $1 AND u.local_part = $2 AND NOT u.is_deleted AND NOT d.is_deleted`, dom, local).
		Scan(&u.ID, &u.DomainID, &u.LocalPart, &u.PasswordHash, &u.DisplayName,
			&u.QuotaBytes, &u.UsedBytes, &u.IsAdmin, &u.IsActive, &u.TrustedEmail, &u.Status, &u.TotpSecret, &u.TotpEnabled, &u.CreatedAt,
			&u.MaxMails, &u.CloudMaxFileBytes, &u.MaxGroupRecipients, &u.CloudRetainDays, &u.CloudQuotaBytes,
			&u.CloudTTLDays, &u.MaxFilterRules, &u.MaxAggregateRules, &u.MaxContactGroups, &u.MaxMailListMembers, &u.MaxMailTemplates,
			&u.MaxDevices, &u.MaxExternalAccounts, &u.MaxNotes, &u.MailRecoveryDays, &u.TrashRetentionDays, &domainName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	return u, domainName, nil
}

// ListUsersByDomain 返回指定域下全部用户。
func (s *Store) ListUsersByDomain(ctx context.Context, domainID int64) ([]domain.User, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, domain_id, local_part, password_hash, display_name,
		       quota_bytes, used_bytes, is_admin, is_active, trusted_email, status, totp_secret, totp_enabled, created_at,
		       max_mails, cloud_max_file_bytes, max_group_recipients, cloud_retain_days, cloud_quota_bytes,
		       cloud_ttl_days, max_filter_rules, max_aggregate_rules, max_contact_groups, max_mail_list_members, max_mail_templates,
		       max_devices, max_external_accounts, max_notes, mail_recovery_days, trash_retention_days
		FROM users WHERE domain_id = $1 AND NOT is_deleted ORDER BY local_part`, domainID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.User
	for rows.Next() {
		var u domain.User
		if err := rows.Scan(&u.ID, &u.DomainID, &u.LocalPart, &u.PasswordHash, &u.DisplayName,
			&u.QuotaBytes, &u.UsedBytes, &u.IsAdmin, &u.IsActive, &u.TrustedEmail, &u.Status, &u.TotpSecret, &u.TotpEnabled, &u.CreatedAt,
			&u.MaxMails, &u.CloudMaxFileBytes, &u.MaxGroupRecipients, &u.CloudRetainDays, &u.CloudQuotaBytes,
			&u.CloudTTLDays, &u.MaxFilterRules, &u.MaxAggregateRules, &u.MaxContactGroups, &u.MaxMailListMembers, &u.MaxMailTemplates,
			&u.MaxDevices, &u.MaxExternalAccounts, &u.MaxNotes, &u.MailRecoveryDays, &u.TrashRetentionDays); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// ListUsersByDomainPaged 分页返回指定域下用户(管理端列表,total 为总数)。
func (s *Store) ListUsersByDomainPaged(ctx context.Context, domainID int64, page, size int) ([]domain.User, int64, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 50
	}
	var total int64
	if err := s.pool.QueryRow(ctx, `
		SELECT count(*) FROM users WHERE domain_id = $1 AND NOT is_deleted`, domainID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, domain_id, local_part, password_hash, display_name,
		       quota_bytes, used_bytes, is_admin, is_active, trusted_email, status, totp_secret, totp_enabled, created_at,
		       max_mails, cloud_max_file_bytes, max_group_recipients, cloud_retain_days, cloud_quota_bytes,
		       cloud_ttl_days, max_filter_rules, max_aggregate_rules, max_contact_groups, max_mail_list_members, max_mail_templates,
		       max_devices, max_external_accounts, max_notes, mail_recovery_days, trash_retention_days
		FROM users WHERE domain_id = $1 AND NOT is_deleted ORDER BY local_part
		LIMIT $2 OFFSET $3`, domainID, size, (page-1)*size)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []domain.User
	for rows.Next() {
		var u domain.User
		if err := rows.Scan(&u.ID, &u.DomainID, &u.LocalPart, &u.PasswordHash, &u.DisplayName,
			&u.QuotaBytes, &u.UsedBytes, &u.IsAdmin, &u.IsActive, &u.TrustedEmail, &u.Status, &u.TotpSecret, &u.TotpEnabled, &u.CreatedAt,
			&u.MaxMails, &u.CloudMaxFileBytes, &u.MaxGroupRecipients, &u.CloudRetainDays, &u.CloudQuotaBytes,
			&u.CloudTTLDays, &u.MaxFilterRules, &u.MaxAggregateRules, &u.MaxContactGroups, &u.MaxMailListMembers, &u.MaxMailTemplates,
			&u.MaxDevices, &u.MaxExternalAccounts, &u.MaxNotes, &u.MailRecoveryDays, &u.TrashRetentionDays); err != nil {
			return nil, 0, err
		}
		out = append(out, u)
	}
	return out, total, rows.Err()
}

// SetUserTOTP 设置用户的 TOTP 密钥与启用状态。actor 为操作人。
func (s *Store) SetUserTOTP(ctx context.Context, actor, id int64, secret string, enabled bool) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE users SET totp_secret = $2, totp_enabled = $3, updated_by = $4, updated_at = now()
		 WHERE id = $1 AND NOT is_deleted`, id, secret, enabled, actor)
	return err
}

// UpdateUserPassword 更新用户密码哈希。actor 为操作人。
func (s *Store) UpdateUserPassword(ctx context.Context, actor, id int64, hash []byte) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE users SET password_hash = $2, updated_by = $3, updated_at = now()
		 WHERE id = $1 AND NOT is_deleted`, id, hash, actor)
	return err
}

// UpdateUserQuota 更新用户配额与使用量。actor 为操作人。
func (s *Store) UpdateUserQuota(ctx context.Context, actor, id, quota, used int64) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE users SET quota_bytes = $2, used_bytes = $3, updated_by = $4, updated_at = now()
		 WHERE id = $1 AND NOT is_deleted`, id, quota, used, actor)
	return err
}

// AdjustUsedBytes 增减用户已用配额(投递增加、永久删除减少),结果不为负。actor 为操作人(0=系统)。
func (s *Store) AdjustUsedBytes(ctx context.Context, actor, id, delta int64) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE users SET used_bytes = GREATEST(used_bytes + $2, 0), updated_by = $3, updated_at = now()
		 WHERE id = $1 AND NOT is_deleted`, id, delta, actor)
	return err
}

// TryReserveUsedBytes 原子预扣配额:仅当剩余配额足够时增加 used_bytes,
// 避免多封邮件并发投递同时通过快照检查(TOCTOU)。
// 返回 ErrQuotaExceeded 表示超出配额,其他错误为数据库错误。
func (s *Store) TryReserveUsedBytes(ctx context.Context, id, delta int64) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE users SET used_bytes = used_bytes + $2, updated_by = $3, updated_at = now()
		 WHERE id = $1 AND NOT is_deleted AND (quota_bytes = 0 OR used_bytes + $2 <= quota_bytes)`,
		id, delta, 0)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrQuotaExceeded
	}
	return nil
}

// GetQuota 返回用户配额用量(字节)。
func (s *Store) GetQuota(ctx context.Context, userID int64) (used, quota int64, err error) {
	err = s.pool.QueryRow(ctx,
		`SELECT used_bytes, quota_bytes FROM users WHERE id = $1 AND NOT is_deleted`, userID).Scan(&used, &quota)
	return
}

// GetUserWithDomain 按 ID 返回用户及其域名(自动清理等后台任务用)。
func (s *Store) GetUserWithDomain(ctx context.Context, userID int64) (string, *domain.User, error) {
	u, err := s.GetUserByID(ctx, userID)
	if err != nil {
		return "", nil, err
	}
	var name string
	if err := s.pool.QueryRow(ctx,
		`SELECT name FROM domains WHERE id = $1 AND NOT is_deleted`, u.DomainID).Scan(&name); err != nil {
		return "", nil, err
	}
	return name, u, nil
}

// ListFolderExpired 返回某文件夹中早于 before 的邮件(垃圾箱/垃圾邮件自动清理用,单批上限 limit)。
func (s *Store) ListFolderExpired(ctx context.Context, folder string, before time.Time, limit int) ([]MailMessage, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, folder, maildir_rel, message_id, in_reply_to, "references", subject, from_address, from_name,
		       to_addresses, cc_addresses, date, size_bytes, is_read, answered, starred, pinned, important, priority, snooze_until, muted, body_text, html_body, note, created_at,
		       receipt_requested, receipt_received, invite_uid, invite_organizer
		FROM mail_messages
		WHERE folder = $1 AND date < $2 AND NOT is_deleted
		ORDER BY date
		LIMIT $3`, folder, before, limit)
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

// UpdateUserDisplayName 更新用户显示名。actor 为操作人。
func (s *Store) UpdateUserDisplayName(ctx context.Context, actor, id int64, name string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE users SET display_name = $2, updated_by = $3, updated_at = now()
		 WHERE id = $1 AND NOT is_deleted`, id, name, actor)
	return err
}

// SetUserActive 启用/禁用用户。actor 为操作人。
func (s *Store) SetUserActive(ctx context.Context, actor, id int64, active bool) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE users SET is_active = $2, updated_by = $3, updated_at = now()
		 WHERE id = $1 AND NOT is_deleted`, id, active, actor)
	return err
}

// userCascadeTables 是 DeleteUser/RestoreUser 级联处理(软删/恢复)的用户私有业务表清单。
// 均为含 user_id 列且具备标准 8 字段的业务表;追加型日志/队列表(login_audit 等)不入清单。
var userCascadeTables = []string{
	"mail_messages", "user_prefs", "mail_filters", "contacts", "calendar_events", "imap_state",
	"external_accounts", "mail_templates", "signatures", "tasks", "notes",
	"mail_auto_rules", "mail_aggregate_rules", "contact_groups", "cloud_files", "cloud_folders",
	"mail_labels", "label_groups", "saved_searches", "mail_tracking", "mail_lock_rules",
	"imap_subscriptions", "user_notifications", "alias_requests",
	"mail_list_settings", "mail_list_mentions", "mail_list_join_requests",
}

// DeleteUser 软删除用户,并级联软删其全部私有业务数据(见 userCascadeTables)、撤销会话。actor 为操作人。
func (s *Store) DeleteUser(ctx context.Context, actor, id int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	for _, table := range userCascadeTables {
		if _, err := tx.Exec(ctx,
			`UPDATE `+table+` SET is_deleted = TRUE, deleted_by = $2, deleted_at = now(),
			 updated_by = $2, updated_at = now() WHERE user_id = $1 AND NOT is_deleted`, id, actor); err != nil {
			return err
		}
	}
	// 级联软删无 user_id 列的关联表(按归属路由)
	assoc := []string{
		`UPDATE contact_group_members SET is_deleted = TRUE, deleted_by = $2, deleted_at = now(),
		 updated_by = $2, updated_at = now()
		 WHERE group_id IN (SELECT id FROM contact_groups WHERE user_id = $1) AND NOT is_deleted`,
		`UPDATE mail_label_links SET is_deleted = TRUE, deleted_by = $2, deleted_at = now(),
		 updated_by = $2, updated_at = now()
		 WHERE mail_id IN (SELECT id FROM mail_messages WHERE user_id = $1) AND NOT is_deleted`,
		`UPDATE calendar_shares SET is_deleted = TRUE, deleted_by = $2, deleted_at = now(),
		 updated_by = $2, updated_at = now()
		 WHERE (owner_id = $1 OR sharee_id = $1) AND NOT is_deleted`,
		`UPDATE delegations SET is_deleted = TRUE, deleted_by = $2, deleted_at = now(),
		 updated_by = $2, updated_at = now()
		 WHERE (grantor_id = $1 OR grantee_id = $1) AND NOT is_deleted`,
	}
	for _, q := range assoc {
		if _, err := tx.Exec(ctx, q, id, actor); err != nil {
			return err
		}
	}
	// 撤销全部会话(含 refresh 令牌),与 DeleteOwnAccount 一致
	if _, err := tx.Exec(ctx,
		`UPDATE user_sessions SET revoked_at = now(), updated_by = $2, updated_at = now()
		 WHERE user_id = $1 AND revoked_at IS NULL AND NOT is_deleted`, id, actor); err != nil {
		return err
	}
	res, err := tx.Exec(ctx,
		`UPDATE users SET is_deleted = TRUE, deleted_by = $2, deleted_at = now(),
		 updated_by = $2, updated_at = now() WHERE id = $1 AND NOT is_deleted`, id, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return tx.Commit(ctx)
}

// DeleteOwnAccount disables and soft-deletes an account while retaining mailbox
// data for the configured retention/recovery process. All sessions are revoked
// in the same transaction so existing access and refresh tokens stop working.
func (s *Store) DeleteOwnAccount(ctx context.Context, userID int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		return err
	}
	var isAdmin bool
	if err := tx.QueryRow(ctx,
		`SELECT is_admin FROM users WHERE id = $1 AND NOT is_deleted FOR UPDATE`, userID).Scan(&isAdmin); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if isAdmin {
		var admins int
		if err := tx.QueryRow(ctx,
			`SELECT count(*) FROM users WHERE is_admin AND is_active AND NOT is_deleted`).Scan(&admins); err != nil {
			return err
		}
		if admins <= 1 {
			return ErrLastAdmin
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE user_sessions SET revoked_at = now(), updated_by = $1, updated_at = now()
		WHERE user_id = $1 AND revoked_at IS NULL AND NOT is_deleted`, userID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE users SET is_active = FALSE, is_deleted = TRUE, deleted_by = $1,
			deleted_at = now(), updated_by = $1, updated_at = now()
		WHERE id = $1 AND NOT is_deleted`, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return tx.Commit(ctx)
}

// GetUserByID 按 ID 查询用户。
func (s *Store) GetUserByID(ctx context.Context, id int64) (*domain.User, error) {
	u := &domain.User{}
	err := s.pool.QueryRow(ctx, `
		SELECT id, domain_id, local_part, password_hash, display_name,
		       quota_bytes, used_bytes, is_admin, is_active, trusted_email, status, totp_secret, totp_enabled, created_at,
		       max_mails, cloud_max_file_bytes, max_group_recipients, cloud_retain_days, cloud_quota_bytes,
		       cloud_ttl_days, max_filter_rules, max_aggregate_rules, max_contact_groups, max_mail_list_members, max_mail_templates,
		       max_devices, max_external_accounts, max_notes, mail_recovery_days, trash_retention_days
		FROM users WHERE id = $1 AND NOT is_deleted`, id).
		Scan(&u.ID, &u.DomainID, &u.LocalPart, &u.PasswordHash, &u.DisplayName,
			&u.QuotaBytes, &u.UsedBytes, &u.IsAdmin, &u.IsActive, &u.TrustedEmail, &u.Status, &u.TotpSecret, &u.TotpEnabled, &u.CreatedAt,
			&u.MaxMails, &u.CloudMaxFileBytes, &u.MaxGroupRecipients, &u.CloudRetainDays, &u.CloudQuotaBytes,
			&u.CloudTTLDays, &u.MaxFilterRules, &u.MaxAggregateRules, &u.MaxContactGroups, &u.MaxMailListMembers, &u.MaxMailTemplates,
			&u.MaxDevices, &u.MaxExternalAccounts, &u.MaxNotes, &u.MailRecoveryDays, &u.TrashRetentionDays)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return u, nil
}

// GetUserByIDIncludeDeleted 按 ID 查询用户(含软删除,恢复操作用)。
func (s *Store) GetUserByIDIncludeDeleted(ctx context.Context, id int64) (*domain.User, error) {
	u := &domain.User{}
	err := s.pool.QueryRow(ctx, `
		SELECT id, domain_id, local_part, password_hash, display_name,
		       quota_bytes, used_bytes, is_admin, is_active, trusted_email, status, totp_secret, totp_enabled, created_at,
		       max_mails, cloud_max_file_bytes, max_group_recipients, cloud_retain_days, cloud_quota_bytes,
		       cloud_ttl_days, max_filter_rules, max_aggregate_rules, max_contact_groups, max_mail_list_members, max_mail_templates,
		       max_devices, max_external_accounts, max_notes, mail_recovery_days, trash_retention_days
		FROM users WHERE id = $1`, id).
		Scan(&u.ID, &u.DomainID, &u.LocalPart, &u.PasswordHash, &u.DisplayName,
			&u.QuotaBytes, &u.UsedBytes, &u.IsAdmin, &u.IsActive, &u.TrustedEmail, &u.Status, &u.TotpSecret, &u.TotpEnabled, &u.CreatedAt,
			&u.MaxMails, &u.CloudMaxFileBytes, &u.MaxGroupRecipients, &u.CloudRetainDays, &u.CloudQuotaBytes,
			&u.CloudTTLDays, &u.MaxFilterRules, &u.MaxAggregateRules, &u.MaxContactGroups, &u.MaxMailListMembers, &u.MaxMailTemplates,
			&u.MaxDevices, &u.MaxExternalAccounts, &u.MaxNotes, &u.MailRecoveryDays, &u.TrashRetentionDays)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return u, nil
}

// ---------------------------------------------------------------------------
// 别名
// ---------------------------------------------------------------------------

// CreateAlias 创建邮箱别名。actor 为操作人。
func (s *Store) CreateAlias(ctx context.Context, actor int64, a *domain.Alias) (*domain.Alias, error) {
	err := s.pool.QueryRow(ctx, `
		INSERT INTO aliases (domain_id, local_part, target_address, is_active, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $5)
		RETURNING id, domain_id, local_part, target_address, is_active, created_at`,
		a.DomainID, a.LocalPart, a.TargetAddress, a.IsActive, actor,
	).Scan(&a.ID, &a.DomainID, &a.LocalPart, &a.TargetAddress, &a.IsActive, &a.CreatedAt)
	if err != nil {
		return nil, translateErr(err)
	}
	return a, nil
}

// GetAliasByAddress 按完整别名地址查询,并返回所属域名。
func (s *Store) GetAliasByAddress(ctx context.Context, addr string) (*domain.Alias, error) {
	at := strings.LastIndex(addr, "@")
	if at <= 0 || at == len(addr)-1 {
		return nil, fmt.Errorf("无效的邮箱地址: %q", addr)
	}
	local := addr[:at]
	dom := strings.ToLower(addr[at+1:])

	a := &domain.Alias{}
	err := s.pool.QueryRow(ctx, `
		SELECT a.id, a.domain_id, a.local_part, a.target_address, a.is_active, a.created_at
		FROM aliases a JOIN domains d ON d.id = a.domain_id
		WHERE d.name = $1 AND a.local_part = $2 AND NOT a.is_deleted AND NOT d.is_deleted`, dom, local).
		Scan(&a.ID, &a.DomainID, &a.LocalPart, &a.TargetAddress, &a.IsActive, &a.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return a, nil
}

// GetAliasByID 按 ID 查询别名(域范围校验用)。
func (s *Store) GetAliasByID(ctx context.Context, id int64) (*domain.Alias, error) {
	a := &domain.Alias{}
	err := s.pool.QueryRow(ctx, `
		SELECT id, domain_id, local_part, target_address, is_active, created_at
		FROM aliases WHERE id = $1 AND NOT is_deleted`, id).
		Scan(&a.ID, &a.DomainID, &a.LocalPart, &a.TargetAddress, &a.IsActive, &a.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return a, nil
}

// ListAliasesByDomain 返回指定域下全部别名。
func (s *Store) ListAliasesByDomain(ctx context.Context, domainID int64) ([]domain.Alias, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, domain_id, local_part, target_address, is_active, created_at
		FROM aliases WHERE domain_id = $1 AND NOT is_deleted ORDER BY local_part`, domainID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Alias
	for rows.Next() {
		var a domain.Alias
		if err := rows.Scan(&a.ID, &a.DomainID, &a.LocalPart, &a.TargetAddress, &a.IsActive, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ListAliasesByDomainPaged 分页返回指定域下别名(管理端列表,total 为总数)。
func (s *Store) ListAliasesByDomainPaged(ctx context.Context, domainID int64, page, size int) ([]domain.Alias, int64, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 50
	}
	var total int64
	if err := s.pool.QueryRow(ctx, `
		SELECT count(*) FROM aliases WHERE domain_id = $1 AND NOT is_deleted`, domainID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, domain_id, local_part, target_address, is_active, created_at
		FROM aliases WHERE domain_id = $1 AND NOT is_deleted ORDER BY local_part
		LIMIT $2 OFFSET $3`, domainID, size, (page-1)*size)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []domain.Alias
	for rows.Next() {
		var a domain.Alias
		if err := rows.Scan(&a.ID, &a.DomainID, &a.LocalPart, &a.TargetAddress, &a.IsActive, &a.CreatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, a)
	}
	return out, total, rows.Err()
}

// GetCatchAllAlias 查询域的通配别名(source='*',catch-all),无则 ErrNotFound。
func (s *Store) GetCatchAllAlias(ctx context.Context, domainName string) (*domain.Alias, error) {
	a := &domain.Alias{}
	err := s.pool.QueryRow(ctx, `
		SELECT a.id, a.domain_id, a.local_part, a.target_address, a.is_active, a.created_at
		FROM aliases a JOIN domains d ON d.id = a.domain_id
		WHERE d.name = $1 AND a.local_part = '*' AND a.is_active
		  AND NOT a.is_deleted AND NOT d.is_deleted`, strings.ToLower(domainName)).
		Scan(&a.ID, &a.DomainID, &a.LocalPart, &a.TargetAddress, &a.IsActive, &a.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return a, nil
}

// DeleteAlias 软删除别名。actor 为操作人。
func (s *Store) DeleteAlias(ctx context.Context, actor, id int64) error {
	res, err := s.pool.Exec(ctx,
		`UPDATE aliases SET is_deleted = TRUE, deleted_by = $2, deleted_at = now(),
		 updated_by = $2, updated_at = now() WHERE id = $1 AND NOT is_deleted`, id, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListDeletedUsers 返回全部软删除用户(管理端恢复入口,含其所属域)。
func (s *Store) ListDeletedUsers(ctx context.Context) ([]domain.User, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT u.id, u.domain_id, u.local_part, u.password_hash, u.display_name,
		       u.quota_bytes, u.used_bytes, u.is_admin, u.is_active, u.trusted_email, u.status, u.totp_secret, u.totp_enabled, u.created_at,
		       u.max_mails, u.cloud_max_file_bytes, u.max_group_recipients, u.cloud_retain_days, u.cloud_quota_bytes,
		       u.cloud_ttl_days, u.max_filter_rules, u.max_aggregate_rules, u.max_contact_groups, u.max_mail_list_members, u.max_mail_templates,
		       u.max_devices, u.max_external_accounts, u.max_notes, u.mail_recovery_days, u.trash_retention_days,
		       d.name
		FROM users u JOIN domains d ON d.id = u.domain_id AND NOT d.is_deleted
		WHERE u.is_deleted ORDER BY u.deleted_at DESC, u.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.User
	for rows.Next() {
		var u domain.User
		var domainName string
		if err := rows.Scan(&u.ID, &u.DomainID, &u.LocalPart, &u.PasswordHash, &u.DisplayName,
			&u.QuotaBytes, &u.UsedBytes, &u.IsAdmin, &u.IsActive, &u.TrustedEmail, &u.Status, &u.TotpSecret, &u.TotpEnabled, &u.CreatedAt,
			&u.MaxMails, &u.CloudMaxFileBytes, &u.MaxGroupRecipients, &u.CloudRetainDays, &u.CloudQuotaBytes,
			&u.CloudTTLDays, &u.MaxFilterRules, &u.MaxAggregateRules, &u.MaxContactGroups, &u.MaxMailListMembers, &u.MaxMailTemplates,
			&u.MaxDevices, &u.MaxExternalAccounts, &u.MaxNotes, &u.MailRecoveryDays, &u.TrashRetentionDays, &domainName); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// ListDeletedUsersPaged 分页返回已删除用户(管理端恢复入口,total 为总数)。
func (s *Store) ListDeletedUsersPaged(ctx context.Context, page, size int) ([]domain.User, int64, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 50
	}
	var total int64
	if err := s.pool.QueryRow(ctx, `
		SELECT count(*) FROM users u JOIN domains d ON d.id = u.domain_id AND NOT d.is_deleted
		WHERE u.is_deleted`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT u.id, u.domain_id, u.local_part, u.password_hash, u.display_name,
		       u.quota_bytes, u.used_bytes, u.is_admin, u.is_active, u.trusted_email, u.status, u.totp_secret, u.totp_enabled, u.created_at,
		       u.max_mails, u.cloud_max_file_bytes, u.max_group_recipients, u.cloud_retain_days, u.cloud_quota_bytes,
		       u.cloud_ttl_days, u.max_filter_rules, u.max_aggregate_rules, u.max_contact_groups, u.max_mail_list_members, u.max_mail_templates,
		       u.max_devices, u.max_external_accounts, u.max_notes, u.mail_recovery_days, u.trash_retention_days,
		       d.name
		FROM users u JOIN domains d ON d.id = u.domain_id AND NOT d.is_deleted
		WHERE u.is_deleted ORDER BY u.deleted_at DESC, u.id
		LIMIT $1 OFFSET $2`, size, (page-1)*size)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []domain.User
	for rows.Next() {
		var u domain.User
		var domainName string
		if err := rows.Scan(&u.ID, &u.DomainID, &u.LocalPart, &u.PasswordHash, &u.DisplayName,
			&u.QuotaBytes, &u.UsedBytes, &u.IsAdmin, &u.IsActive, &u.TrustedEmail, &u.Status, &u.TotpSecret, &u.TotpEnabled, &u.CreatedAt,
			&u.MaxMails, &u.CloudMaxFileBytes, &u.MaxGroupRecipients, &u.CloudRetainDays, &u.CloudQuotaBytes,
			&u.CloudTTLDays, &u.MaxFilterRules, &u.MaxAggregateRules, &u.MaxContactGroups, &u.MaxMailListMembers, &u.MaxMailTemplates,
			&u.MaxDevices, &u.MaxExternalAccounts, &u.MaxNotes, &u.MailRecoveryDays, &u.TrashRetentionDays, &domainName); err != nil {
			return nil, 0, err
		}
		out = append(out, u)
	}
	return out, total, rows.Err()
}

// RestoreUser 恢复软删除用户(含其全部私有业务数据,清单与 DeleteUser 对称)。
// 同名活跃用户已存在时返回 ErrConflict。actor 为操作人。
func (s *Store) RestoreUser(ctx context.Context, actor, id int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// 级联恢复各业务表(仅恢复软删行;活跃行保持原状)
	for _, table := range userCascadeTables {
		if _, err := tx.Exec(ctx,
			`UPDATE `+table+` SET is_deleted = FALSE, deleted_by = 0, deleted_at = NULL,
			 updated_by = $2, updated_at = now() WHERE user_id = $1 AND is_deleted`, id, actor); err != nil {
			return err
		}
	}
	res, err := tx.Exec(ctx,
		`UPDATE users SET is_deleted = FALSE, deleted_by = 0, deleted_at = NULL,
		 updated_by = $2, updated_at = now() WHERE id = $1 AND is_deleted`, id, actor)
	if err != nil {
		return translateErr(err) // 同名活跃用户唯一索引冲突
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return tx.Commit(ctx)
}

// ApproveUser 批准待审核用户:置为 active 并启用登录。actor 为操作人。
func (s *Store) ApproveUser(ctx context.Context, actor, id int64) error {
	res, err := s.pool.Exec(ctx,
		`UPDATE users SET status = 'active', is_active = TRUE, updated_by = $2, updated_at = now()
		 WHERE id = $1 AND status = 'pending_review' AND NOT is_deleted`, id, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RejectUser 拒绝待审核用户:软删除,允许同名重建。actor 为操作人。
func (s *Store) RejectUser(ctx context.Context, actor, id int64) error {
	res, err := s.pool.Exec(ctx,
		`UPDATE users SET is_deleted = TRUE, deleted_by = $2, deleted_at = now(),
					 status = 'rejected', updated_by = $2, updated_at = now()
		 WHERE id = $1 AND status = 'pending_review' AND NOT is_deleted`, id, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListPendingUsers 返回全部待审核用户(含所属域名,供管理端审核列表)。
func (s *Store) ListPendingUsers(ctx context.Context) ([]domain.User, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT u.id, u.domain_id, u.local_part, u.password_hash, u.display_name,
		       u.quota_bytes, u.used_bytes, u.is_admin, u.is_active, u.trusted_email, u.status,
		       u.totp_secret, u.totp_enabled, u.created_at,
		       u.max_mails, u.cloud_max_file_bytes, u.max_group_recipients, u.cloud_retain_days, u.cloud_quota_bytes,
		       u.cloud_ttl_days, u.max_filter_rules, u.max_aggregate_rules, u.max_contact_groups, u.max_mail_list_members, u.max_mail_templates,
		       u.max_devices, u.max_external_accounts, u.max_notes, u.mail_recovery_days, u.trash_retention_days,
		       d.name
		FROM users u JOIN domains d ON d.id = u.domain_id AND NOT d.is_deleted
		WHERE u.status = 'pending_review' AND NOT u.is_deleted
		ORDER BY u.created_at DESC, u.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.User
	for rows.Next() {
		var u domain.User
		var domainName string
		if err := rows.Scan(&u.ID, &u.DomainID, &u.LocalPart, &u.PasswordHash, &u.DisplayName,
			&u.QuotaBytes, &u.UsedBytes, &u.IsAdmin, &u.IsActive, &u.TrustedEmail, &u.Status,
			&u.TotpSecret, &u.TotpEnabled, &u.CreatedAt,
			&u.MaxMails, &u.CloudMaxFileBytes, &u.MaxGroupRecipients, &u.CloudRetainDays, &u.CloudQuotaBytes,
			&u.CloudTTLDays, &u.MaxFilterRules, &u.MaxAggregateRules, &u.MaxContactGroups, &u.MaxMailListMembers, &u.MaxMailTemplates,
			&u.MaxDevices, &u.MaxExternalAccounts, &u.MaxNotes, &u.MailRecoveryDays, &u.TrashRetentionDays, &domainName); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// SetAliasActive 启用/禁用别名。actor 为操作人。
func (s *Store) SetAliasActive(ctx context.Context, actor, id int64, active bool) error {
	res, err := s.pool.Exec(ctx,
		`UPDATE aliases SET is_active = $2, updated_by = $3, updated_at = now()
		 WHERE id = $1 AND NOT is_deleted`, id, active, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateUserLimits 批量更新用户的 15 项账户级额度。actor 为操作人。
// 指针字段: nil=不修改(保持原值),非 nil=设置新值(含显式 NULL 恢复默认)。
func (s *Store) UpdateUserLimits(ctx context.Context, actor, id int64, limits map[string]interface{}) error {
	if len(limits) == 0 {
		return nil
	}
	// 列名白名单(纵深防御:即使调用方传入用户可控键也无法注入)
	allowed := map[string]bool{
		"max_mails": true, "cloud_max_file_bytes": true, "max_group_recipients": true,
		"cloud_retain_days": true, "cloud_quota_bytes": true, "cloud_ttl_days": true,
		"max_filter_rules": true, "max_aggregate_rules": true, "max_contact_groups": true,
		"max_mail_list_members": true, "max_mail_templates": true, "max_devices": true,
		"max_external_accounts": true, "max_notes": true, "mail_recovery_days": true,
		"trash_retention_days": true,
	}
	var sets []string
	var args []interface{}
	args = append(args, id, actor) // $1=id, $2=actor
	for col, val := range limits {
		if !allowed[col] {
			continue
		}
		args = append(args, val)
		sets = append(sets, fmt.Sprintf("%s = $%d", col, len(args)))
	}
	if len(sets) == 0 {
		return nil
	}
	args = append(args, time.Now())
	sets = append(sets, fmt.Sprintf("updated_by = $2, updated_at = $%d", len(args)))
	_, err := s.pool.Exec(ctx,
		fmt.Sprintf("UPDATE users SET %s WHERE id = $1 AND NOT is_deleted", strings.Join(sets, ", ")),
		args...)
	return err
}

// translateErr 把 pgx 错误映射为业务错误。
func translateErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrConflict
	}
	return err
}
