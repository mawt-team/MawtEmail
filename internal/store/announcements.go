// Package store 的通知公告管理:管理员发布的系统公告 CRUD + 可见性查询 + 已读记录。
// 管理端维护公告(标题/内容/类型/置顶/可见范围/有效期/启用),客户端铃铛展示当前用户
// 可见的未读公告并标记已读。已读记录在 announcement_reads(每用户每条公告幂等一行)。
package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Announcement 是一条系统公告记录。
type Announcement struct {
	ID            int64       `json:"id"`
	Title         string      `json:"title"`
	Content       string      `json:"content"`
	Type          string      `json:"type"`                   // notice / announcement / maintenance
	IsPinned      bool        `json:"is_pinned"`              // 是否置顶
	Scope         string      `json:"scope"`                  // all(全员) / specific(指定用户)
	TargetUserIDs []int64     `json:"target_user_ids"`        // scope=specific 时的目标用户ID;scope=all 时为空数组
	TargetUsers   []UserBrief `json:"target_users,omitempty"` // 管理端展示用(scope=specific 时填充对应用户邮箱)
	PublishAt     *time.Time  `json:"publish_at"`             // 生效时间(nil=立即)
	ExpireAt      *time.Time  `json:"expire_at"`              // 过期时间(nil=永不过期)
	IsEnabled     bool        `json:"is_enabled"`
	CreatedAt     time.Time   `json:"created_at"`
	UpdatedAt     time.Time   `json:"updated_at"`
}

// AnnouncementWithRead 含已读状态(客户端查询用,LEFT JOIN announcement_reads)。
type AnnouncementWithRead struct {
	Announcement
	IsRead bool `json:"is_read"`
}

// UserBrief 是用户搜索结果的轻量视图(指定用户选择器用)。
type UserBrief struct {
	ID          int64  `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
}

// announcementColumns 是公告查询列,COALESCE 保证 target_user_ids 不为 NULL 便于扫描。
const announcementColumns = `id, title, content, type, is_pinned, scope, COALESCE(target_user_ids, '{}') AS target_user_ids, publish_at, expire_at, is_enabled, created_at, updated_at`

// scanAnnouncement 从行中扫描公告(不含已读状态)。
func scanAnnouncement(row interface{ Scan(...any) error }, a *Announcement) error {
	err := row.Scan(&a.ID, &a.Title, &a.Content, &a.Type, &a.IsPinned, &a.Scope, &a.TargetUserIDs,
		&a.PublishAt, &a.ExpireAt, &a.IsEnabled, &a.CreatedAt, &a.UpdatedAt)
	if a.TargetUserIDs == nil {
		a.TargetUserIDs = []int64{} // 空数组而非 null,前端友好
	}
	return err
}

// ListAnnouncements 返回全部公告(含禁用/过期,管理端用),置顶在前、新的在前。
func (s *Store) ListAnnouncements(ctx context.Context) ([]Announcement, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+announcementColumns+` FROM announcements
		WHERE NOT is_deleted ORDER BY is_pinned DESC, created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Announcement{}
	for rows.Next() {
		var a Announcement
		if err := scanAnnouncement(rows, &a); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	s.fillAnnouncementTargets(ctx, out)
	return out, rows.Err()
}

// fillAnnouncementTargets 批量填充公告的 TargetUsers(管理端展示用)。
// 单次查询所有目标用户,避免 N+1;scope=all 的公告跳过(无目标用户)。
func (s *Store) fillAnnouncementTargets(ctx context.Context, list []Announcement) {
	idSet := map[int64]bool{}
	for _, a := range list {
		for _, id := range a.TargetUserIDs {
			idSet[id] = true
		}
	}
	if len(idSet) == 0 {
		return
	}
	ids := make([]int64, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	rows, err := s.pool.Query(ctx, `
		SELECT u.id, u.local_part || '@' || d.name, u.display_name
		FROM users u JOIN domains d ON d.id = u.domain_id
		WHERE u.id = ANY($1) AND NOT u.is_deleted AND NOT d.is_deleted`, ids)
	if err != nil {
		return
	}
	defer rows.Close()
	users := map[int64]UserBrief{}
	for rows.Next() {
		var u UserBrief
		if err := rows.Scan(&u.ID, &u.Email, &u.DisplayName); err != nil {
			return
		}
		users[u.ID] = u
	}
	for i := range list {
		list[i].TargetUsers = []UserBrief{}
		for _, id := range list[i].TargetUserIDs {
			if u, ok := users[id]; ok {
				list[i].TargetUsers = append(list[i].TargetUsers, u)
			}
		}
	}
}

// GetAnnouncement 返回单条公告(含禁用;软删后返回 ErrNotFound)。
func (s *Store) GetAnnouncement(ctx context.Context, id int64) (*Announcement, error) {
	var a Announcement
	err := scanAnnouncement(s.pool.QueryRow(ctx, `
		SELECT `+announcementColumns+` FROM announcements
		WHERE id = $1 AND NOT is_deleted`, id), &a)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	list := []Announcement{a}
	s.fillAnnouncementTargets(ctx, list)
	return &list[0], nil
}

// CreateAnnouncement 创建公告。actor 为操作人。
func (s *Store) CreateAnnouncement(ctx context.Context, actor int64, a *Announcement) (*Announcement, error) {
	if a.TargetUserIDs == nil {
		a.TargetUserIDs = []int64{}
	}
	err := scanAnnouncement(s.pool.QueryRow(ctx, `
		INSERT INTO announcements (title, content, type, is_pinned, scope, target_user_ids, publish_at, expire_at, is_enabled, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)
		RETURNING `+announcementColumns,
		a.Title, a.Content, a.Type, a.IsPinned, a.Scope, a.TargetUserIDs, a.PublishAt, a.ExpireAt, a.IsEnabled, actor), a)
	if err != nil {
		return nil, translateErr(err)
	}
	return a, nil
}

// UpdateAnnouncement 更新公告全字段。actor 为操作人。
func (s *Store) UpdateAnnouncement(ctx context.Context, actor, id int64, a *Announcement) error {
	if a.TargetUserIDs == nil {
		a.TargetUserIDs = []int64{}
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE announcements SET title = $3, content = $4, type = $5, is_pinned = $6, scope = $7,
			target_user_ids = $8, publish_at = $9, expire_at = $10, is_enabled = $11,
			updated_by = $2, updated_at = now()
		WHERE id = $1 AND NOT is_deleted`, id, actor, a.Title, a.Content, a.Type, a.IsPinned, a.Scope,
		a.TargetUserIDs, a.PublishAt, a.ExpireAt, a.IsEnabled)
	if err != nil {
		return translateErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteAnnouncement 软删除公告。actor 为操作人。
func (s *Store) DeleteAnnouncement(ctx context.Context, actor, id int64) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE announcements SET is_deleted = TRUE, deleted_by = $2, deleted_at = now(),
			updated_by = $2, updated_at = now()
		WHERE id = $1 AND NOT is_deleted`, id, actor)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListVisibleAnnouncements 返回当前用户可见的启用+有效期内公告(含 is_read 标记),客户端用。
// 可见性:scope=all 全员可见;scope=specific 仅 target_user_ids 中的用户可见。
func (s *Store) ListVisibleAnnouncements(ctx context.Context, userID int64) ([]AnnouncementWithRead, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT a.id, a.title, a.content, a.type, a.is_pinned, a.scope,
		       COALESCE(a.target_user_ids, '{}') AS target_user_ids,
		       a.publish_at, a.expire_at, a.is_enabled, a.created_at, a.updated_at,
		       (r.id IS NOT NULL) AS is_read
		FROM announcements a
		LEFT JOIN LATERAL (
			SELECT id, is_deleted FROM announcement_reads
			WHERE announcement_id = a.id AND user_id = $1
			ORDER BY id DESC LIMIT 1
		) r ON TRUE
		WHERE NOT a.is_deleted AND a.is_enabled
		  AND COALESCE(r.is_deleted, FALSE) = FALSE
		  AND (a.publish_at IS NULL OR a.publish_at <= now())
		  AND (a.expire_at IS NULL OR a.expire_at > now())
		  AND (a.scope = 'all' OR (a.scope = 'specific' AND $1 = ANY(a.target_user_ids)))
		ORDER BY a.is_pinned DESC, a.created_at DESC
		LIMIT 50`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []AnnouncementWithRead{}
	for rows.Next() {
		var a AnnouncementWithRead
		if err := rows.Scan(&a.ID, &a.Title, &a.Content, &a.Type, &a.IsPinned, &a.Scope, &a.TargetUserIDs,
			&a.PublishAt, &a.ExpireAt, &a.IsEnabled, &a.CreatedAt, &a.UpdatedAt, &a.IsRead); err != nil {
			return nil, err
		}
		if a.TargetUserIDs == nil {
			a.TargetUserIDs = []int64{}
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// MarkAnnouncementRead 标记公告已读(幂等:已存在则不重复插入)。
func (s *Store) MarkAnnouncementRead(ctx context.Context, userID, announcementID int64) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO announcement_reads (announcement_id, user_id, created_by, updated_by)
		SELECT $1, $2, $2, $2
		WHERE NOT EXISTS (
			SELECT 1 FROM announcement_reads WHERE announcement_id = $1 AND user_id = $2
		)
		ON CONFLICT (announcement_id, user_id) WHERE NOT is_deleted DO NOTHING`, announcementID, userID)
	return err
}

func (s *Store) ListAnnouncementsPaged(ctx context.Context, page, size int) ([]Announcement, int64, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	var total int64
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM announcements WHERE NOT is_deleted`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `SELECT `+announcementColumns+` FROM announcements WHERE NOT is_deleted
		ORDER BY is_pinned DESC, created_at DESC LIMIT $1 OFFSET $2`, size, (page-1)*size)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Announcement{}
	for rows.Next() {
		var a Announcement
		if err := scanAnnouncement(rows, &a); err != nil {
			return nil, 0, err
		}
		out = append(out, a)
	}
	s.fillAnnouncementTargets(ctx, out)
	return out, total, rows.Err()
}

// DeleteAnnouncementForUser 仅软删除当前用户的公告状态,不影响公告本体及其他用户。
func (s *Store) DeleteAnnouncementForUser(ctx context.Context, userID, announcementID int64) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE announcement_reads SET is_deleted = TRUE, deleted_by = $1, deleted_at = now(),
			updated_by = $1, updated_at = now()
		WHERE announcement_id = $2 AND user_id = $1 AND NOT is_deleted`, userID, announcementID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO announcement_reads
			(announcement_id, user_id, created_by, updated_by, is_deleted, deleted_by, deleted_at)
		SELECT $1, $2, $2, $2, TRUE, $2, now()
		WHERE NOT EXISTS (
			SELECT 1 FROM announcement_reads WHERE announcement_id = $1 AND user_id = $2
		)`, announcementID, userID)
	return err
}

// SearchUsersForAnnouncement 按关键字搜索用户(邮箱模糊匹配),指定用户选择器用。
// 邮箱由 local_part || '@' || domain.name 拼接(参照 review.go 的 join 方式)。
func (s *Store) SearchUsersForAnnouncement(ctx context.Context, q string, limit int) ([]UserBrief, error) {
	if limit < 1 || limit > 50 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, `
		SELECT u.id, u.local_part || '@' || d.name, u.display_name
		FROM users u
		JOIN domains d ON d.id = u.domain_id
		WHERE NOT u.is_deleted AND NOT d.is_deleted
		  AND (u.local_part || '@' || d.name) ILIKE '%' || $1 || '%'
		ORDER BY d.name, u.local_part
		LIMIT $2`, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []UserBrief{}
	for rows.Next() {
		var u UserBrief
		if err := rows.Scan(&u.ID, &u.Email, &u.DisplayName); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
