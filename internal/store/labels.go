package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// MailLabel 是用户自定义邮件标签。
type MailLabel struct {
	ID          int64  `json:"id"`
	UserID      int64  `json:"-"`
	AccountID   int64  `json:"account_id"`             // 所属邮箱账号:0=本地账号,>0=外部代收账号ID
	Name        string `json:"name"`
	Color       string `json:"color"`
	Group       string `json:"group"`                  // 所属分组名(空=未分组;由 group_id 关联出的名称)
	GroupID     int64  `json:"group_id"`               // 所属标签组(0=未分组,已废弃;新数据指向真实未分组组ID)
	SortOrder   int    `json:"sort_order"`             // 组内展示顺序
	IsVisible   bool   `json:"is_visible"`             // 是否在侧栏展示
	MailCount   int64  `json:"mail_count,omitempty"`   // 关联邮件总数(列表接口填充)
	UnreadCount int64  `json:"unread_count,omitempty"` // 关联邮件未读数(列表接口填充)
	SizeBytes   int64  `json:"size_bytes,omitempty"`   // 关联邮件占用字节(列表接口填充)
}

// LabelGroup 是标签分组(标签管理中栏)。
type LabelGroup struct {
	ID        int64  `json:"id"`
	UserID    int64  `json:"-"`
	AccountID int64  `json:"account_id"` // 所属邮箱账号:0=本地账号,>0=外部代收账号ID
	Name      string `json:"name"`
	SortOrder int    `json:"sort_order"`
	IsVisible bool   `json:"is_visible"`
}

// LabelInput 是标签写入字段(创建/更新共用)。GroupID 为 0 表示未分组。
type LabelInput struct {
	Name      string
	Color     string
	GroupID   int64
	AccountID int64
	IsVisible bool
}

// ListLabels 返回某邮箱账号下的全部标签(带关联邮件数/未读数/占用空间),按分组顺序、组内顺序、名称排序。
// accountID 为 0 表示本地账号,>0 表示外部代收账号ID。
func (s *Store) ListLabels(ctx context.Context, userID, accountID int64) ([]MailLabel, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT l.id, l.user_id, l.account_id, l.name, l.color, COALESCE(g.name, ''), l.group_id, l.sort_order, l.is_visible,
		       COALESCE(stats.total, 0) AS mail_count,
		       COALESCE(stats.unread, 0) AS unread_count,
		       COALESCE(stats.size, 0) AS size_bytes
		FROM mail_labels l
		LEFT JOIN label_groups g ON g.id = l.group_id AND NOT g.is_deleted
		LEFT JOIN LATERAL (
			SELECT count(*) AS total,
			       count(*) FILTER (WHERE NOT m.is_read) AS unread,
			       COALESCE(SUM(m.size_bytes), 0) AS size
			FROM mail_label_links lk
			JOIN mail_messages m ON m.id = lk.mail_id
			WHERE lk.label_id = l.id AND NOT lk.is_deleted AND NOT m.is_deleted
		) stats ON TRUE
		WHERE l.user_id = $1 AND l.account_id = $2 AND NOT l.is_deleted
		ORDER BY (l.group_id = 0), COALESCE(g.sort_order, 0), COALESCE(g.name, ''), l.sort_order, l.name`, userID, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []MailLabel{}
	for rows.Next() {
		var l MailLabel
		if err := rows.Scan(&l.ID, &l.UserID, &l.AccountID, &l.Name, &l.Color, &l.Group,
			&l.GroupID, &l.SortOrder, &l.IsVisible, &l.MailCount, &l.UnreadCount, &l.SizeBytes); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// GetLabel 按 ID 查询标签,校验归属。accountID 用于校验标签所属账号。
func (s *Store) GetLabel(ctx context.Context, userID, accountID, id int64) (*MailLabel, error) {
	var l MailLabel
	err := s.pool.QueryRow(ctx, `
		SELECT l.id, l.user_id, l.account_id, l.name, l.color, COALESCE(g.name, ''), l.group_id, l.sort_order, l.is_visible
		FROM mail_labels l
		LEFT JOIN label_groups g ON g.id = l.group_id AND NOT g.is_deleted
		WHERE l.id = $1 AND l.user_id = $2 AND l.account_id = $3 AND NOT l.is_deleted`, id, userID, accountID).
		Scan(&l.ID, &l.UserID, &l.AccountID, &l.Name, &l.Color, &l.Group, &l.GroupID, &l.SortOrder, &l.IsVisible)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &l, nil
}

// CreateLabel 创建标签(同名软删后允许重建),排序值取组内末位。actor 为操作人。
func (s *Store) CreateLabel(ctx context.Context, actor, userID int64, in LabelInput) (*MailLabel, error) {
	var l MailLabel
	err := s.pool.QueryRow(ctx, `
		INSERT INTO mail_labels (user_id, account_id, name, color, group_id, is_visible, sort_order, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6,
		        COALESCE((SELECT max(sort_order) + 1 FROM mail_labels
		                   WHERE user_id = $1 AND account_id = $2 AND group_id = $5 AND NOT is_deleted), 0),
		        $7, $7)
		ON CONFLICT (user_id, account_id, lower(name)) WHERE NOT is_deleted DO NOTHING
		RETURNING id, user_id, account_id, name, color, group_id, sort_order, is_visible`,
		userID, in.AccountID, in.Name, in.Color, in.GroupID, in.IsVisible, actor).
		Scan(&l.ID, &l.UserID, &l.AccountID, &l.Name, &l.Color, &l.GroupID, &l.SortOrder, &l.IsVisible)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrConflict
		}
		return nil, translateErr(err)
	}
	return &l, nil
}

// UpdateLabel 更新标签名称/颜色/所属分组/可见性。actor 为操作人。
func (s *Store) UpdateLabel(ctx context.Context, actor, userID, id int64, in LabelInput) error {
	res, err := s.pool.Exec(ctx, `
		UPDATE mail_labels SET name = $3, color = $4, group_id = $5, is_visible = $6,
		       updated_by = $7, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND account_id = $8 AND NOT is_deleted`,
		id, userID, in.Name, in.Color, in.GroupID, in.IsVisible, actor, in.AccountID)
	if err != nil {
		return translateErr(err)
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ReorderLabels 按传入 id 顺序重排标签,并可整体移动到目标分组(groupID < 0 表示不改分组)。
// actor 为操作人。accountID 限定标签所属账号。
func (s *Store) ReorderLabels(ctx context.Context, actor, userID, accountID, groupID int64, ids []int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	for i, id := range ids {
		if groupID < 0 {
			if _, err := tx.Exec(ctx, `
				UPDATE mail_labels SET sort_order = $3, updated_by = $4, updated_at = now()
				WHERE id = $1 AND user_id = $2 AND account_id = $5 AND NOT is_deleted`, id, userID, i, actor, accountID); err != nil {
				return err
			}
			continue
		}
		if _, err := tx.Exec(ctx, `
			UPDATE mail_labels SET sort_order = $3, group_id = $4, updated_by = $5, updated_at = now()
			WHERE id = $1 AND user_id = $2 AND account_id = $6 AND NOT is_deleted`, id, userID, i, groupID, actor, accountID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// ---------------------------------------------------------------------------
// 标签分组
// ---------------------------------------------------------------------------

// accountIDForMail 返回邮件所属的邮箱账号:external_account_id IS NULL 或 0 视为本地账号(0)。
func accountIDForMail(extID *int64) int64 {
	if extID == nil || *extID == 0 {
		return 0
	}
	return *extID
}

// ungroupedGroupID 查找某账号下名为「未分组」的标签组ID;不存在则自动创建。
func (s *Store) ungroupedGroupID(ctx context.Context, actor, userID, accountID int64) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `
		SELECT id FROM label_groups
		WHERE user_id = $1 AND account_id = $2 AND lower(name) = '未分组' AND NOT is_deleted`, userID, accountID).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}
	err = s.pool.QueryRow(ctx, `
		INSERT INTO label_groups (user_id, account_id, name, sort_order, created_by, updated_by)
		VALUES ($1, $2, '未分组', 0, $3, $3)
		ON CONFLICT (user_id, account_id, lower(name)) WHERE NOT is_deleted DO NOTHING
		RETURNING id`, userID, accountID, actor).Scan(&id)
	if err != nil {
		return 0, translateErr(err)
	}
	return id, nil
}

// ListLabelGroups 返回某邮箱账号下的标签分组(按展示顺序)。
func (s *Store) ListLabelGroups(ctx context.Context, userID, accountID int64) ([]LabelGroup, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, account_id, name, sort_order, is_visible FROM label_groups
		WHERE user_id = $1 AND account_id = $2 AND NOT is_deleted
		ORDER BY sort_order, name`, userID, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []LabelGroup{}
	for rows.Next() {
		var g LabelGroup
		if err := rows.Scan(&g.ID, &g.UserID, &g.AccountID, &g.Name, &g.SortOrder, &g.IsVisible); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// GetLabelGroup 按 ID 查询标签分组,校验归属。
func (s *Store) GetLabelGroup(ctx context.Context, userID, id int64) (*LabelGroup, error) {
	var g LabelGroup
	err := s.pool.QueryRow(ctx, `
		SELECT id, user_id, account_id, name, sort_order, is_visible FROM label_groups
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, id, userID).
		Scan(&g.ID, &g.UserID, &g.AccountID, &g.Name, &g.SortOrder, &g.IsVisible)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &g, nil
}

// CreateLabelGroup 创建标签分组,排序值取末位。actor 为操作人。
func (s *Store) CreateLabelGroup(ctx context.Context, actor, userID, accountID int64, name string) (*LabelGroup, error) {
	var g LabelGroup
	err := s.pool.QueryRow(ctx, `
		INSERT INTO label_groups (user_id, account_id, name, sort_order, created_by, updated_by)
		VALUES ($1, $2, $3,
		        COALESCE((SELECT max(sort_order) + 1 FROM label_groups WHERE user_id = $1 AND account_id = $2 AND NOT is_deleted), 0),
		        $4, $4)
		ON CONFLICT (user_id, account_id, lower(name)) WHERE NOT is_deleted DO NOTHING
		RETURNING id, user_id, account_id, name, sort_order, is_visible`, userID, accountID, name, actor).
		Scan(&g.ID, &g.UserID, &g.AccountID, &g.Name, &g.SortOrder, &g.IsVisible)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrConflict
		}
		return nil, translateErr(err)
	}
	return &g, nil
}

// UpdateLabelGroup 重命名分组并设置可见性。actor 为操作人。
func (s *Store) UpdateLabelGroup(ctx context.Context, actor, userID, accountID, id int64, name string, visible bool) error {
	res, err := s.pool.Exec(ctx, `
		UPDATE label_groups SET name = $4, is_visible = $5, updated_by = $6, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND account_id = $3 AND NOT is_deleted`, id, userID, accountID, name, visible, actor)
	if err != nil {
		return translateErr(err)
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteLabelGroup 软删除分组,组内标签落回该账号的「未分组」(标签本身保留)。actor 为操作人。
// 若删除的是该账号最后一个非未分组组,仍然保留未分组作为默认归宿。
func (s *Store) DeleteLabelGroup(ctx context.Context, actor, userID, accountID, id int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	res, err := tx.Exec(ctx, `
		UPDATE label_groups SET is_deleted = TRUE, deleted_by = $4, deleted_at = now(),
		 updated_by = $4, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND account_id = $3 AND NOT is_deleted`, id, userID, accountID, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	ungrouped, err := s.ungroupedGroupID(ctx, actor, userID, accountID)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE mail_labels SET group_id = $4, updated_by = $5, updated_at = now()
		WHERE user_id = $2 AND account_id = $3 AND group_id = $1 AND NOT is_deleted`, id, userID, accountID, ungrouped, actor); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ReorderLabelGroups 按传入 id 顺序重排分组。actor 为操作人。
func (s *Store) ReorderLabelGroups(ctx context.Context, actor, userID, accountID int64, ids []int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	for i, id := range ids {
		if _, err := tx.Exec(ctx, `
			UPDATE label_groups SET sort_order = $3, updated_by = $4, updated_at = now()
			WHERE id = $1 AND user_id = $2 AND account_id = $5 AND NOT is_deleted`, id, userID, i, actor, accountID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// DeleteLabel 软删除标签,同时软删关联。actor 为操作人。
func (s *Store) DeleteLabel(ctx context.Context, actor, userID, accountID, id int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	res, err := tx.Exec(ctx, `
		UPDATE mail_labels SET is_deleted = TRUE, deleted_by = $4, deleted_at = now(),
		 updated_by = $4, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND account_id = $3 AND NOT is_deleted`, id, userID, accountID, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, `
		UPDATE mail_label_links SET is_deleted = TRUE, deleted_by = $2, deleted_at = now(),
		 updated_by = $2, updated_at = now()
		WHERE label_id = $1 AND NOT is_deleted`, id, actor); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// SetMailLabels 全量设置一封邮件的标签集(替换式):返回最终标签列表。actor 为操作人。
// 先软删旧关联,再按需恢复或新建关联,保持幂等。
// 标签必须与邮件归属同一邮箱账号(本地账号或同一外部代收账号)。
func (s *Store) SetMailLabels(ctx context.Context, actor, userID, mailID int64, labelIDs []int64) ([]MailLabel, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// 校验邮件归属并获取邮箱账号
	var extID *int64
	if err := tx.QueryRow(ctx,
		`SELECT external_account_id FROM mail_messages WHERE id = $1 AND user_id = $2 AND NOT is_deleted`,
		mailID, userID).Scan(&extID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	mailAccountID := accountIDForMail(extID)

	// 校验标签归属并收集有效标签(必须属于同一账号)
	valid := map[int64]MailLabel{}
	if len(labelIDs) > 0 {
		rows, err := tx.Query(ctx,
			`SELECT id, account_id, name, color FROM mail_labels WHERE user_id = $1 AND id = ANY($2) AND NOT is_deleted`,
			userID, labelIDs)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var l MailLabel
			if err := rows.Scan(&l.ID, &l.AccountID, &l.Name, &l.Color); err != nil {
				rows.Close()
				return nil, err
			}
			if l.AccountID != mailAccountID {
				rows.Close()
				return nil, errors.New("标签与邮件不属于同一邮箱账号")
			}
			valid[l.ID] = l
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}

	// 软删旧关联
	if _, err := tx.Exec(ctx, `
		UPDATE mail_label_links SET is_deleted = TRUE, deleted_by = $2, deleted_at = now(),
		 updated_by = $2, updated_at = now()
		WHERE mail_id = $1 AND NOT is_deleted`, mailID, actor); err != nil {
		return nil, err
	}

	// 建立新关联:已软删的同 pair 记录恢复,否则新建
	for id := range valid {
		res, err := tx.Exec(ctx, `
			UPDATE mail_label_links SET is_deleted = FALSE, deleted_by = 0, deleted_at = NULL,
			 updated_by = $3, updated_at = now()
			WHERE mail_id = $1 AND label_id = $2 AND is_deleted`, mailID, id, actor)
		if err != nil {
			return nil, err
		}
		if res.RowsAffected() == 0 {
			if _, err := tx.Exec(ctx, `
				INSERT INTO mail_label_links (mail_id, label_id, created_by, updated_by)
				VALUES ($1, $2, $3, $3)`, mailID, id, actor); err != nil {
				return nil, err
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	out := make([]MailLabel, 0, len(valid))
	for _, l := range valid {
		out = append(out, l)
	}
	return out, nil
}

// MailLabelsFor 返回一封邮件的标签列表。
func (s *Store) MailLabelsFor(ctx context.Context, userID, mailID int64) ([]MailLabel, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT l.id, l.user_id, l.name, l.color
		FROM mail_label_links lk
		JOIN mail_labels l ON l.id = lk.label_id
		WHERE lk.mail_id = $1 AND l.user_id = $2 AND NOT lk.is_deleted AND NOT l.is_deleted
		ORDER BY l.name`, mailID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []MailLabel{}
	for rows.Next() {
		var l MailLabel
		if err := rows.Scan(&l.ID, &l.UserID, &l.Name, &l.Color); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// LabelsForMails 批量返回一批邮件的标签映射 mailID -> []MailLabel。
func (s *Store) LabelsForMails(ctx context.Context, userID int64, mailIDs []int64) (map[int64][]MailLabel, error) {
	out := map[int64][]MailLabel{}
	if len(mailIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT lk.mail_id, l.id, l.user_id, l.name, l.color
		FROM mail_label_links lk
		JOIN mail_labels l ON l.id = lk.label_id
		WHERE lk.mail_id = ANY($1) AND l.user_id = $2 AND NOT lk.is_deleted AND NOT l.is_deleted
		ORDER BY l.name`, mailIDs, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var mailID int64
		var l MailLabel
		if err := rows.Scan(&mailID, &l.ID, &l.UserID, &l.Name, &l.Color); err != nil {
			return nil, err
		}
		out[mailID] = append(out[mailID], l)
	}
	return out, rows.Err()
}

// ListMailsByLabel 分页列出打上某标签的邮件(排除垃圾箱/草稿)。
func (s *Store) ListMailsByLabel(ctx context.Context, userID, labelID int64, page, size int) ([]MailMessage, int64, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 50
	}
	// 归属校验:标签必须属于当前用户,防 label_id 存在性枚举
	var ownerID int64
	if err := s.pool.QueryRow(ctx,
		`SELECT user_id FROM mail_labels WHERE id = $1 AND NOT is_deleted`, labelID).Scan(&ownerID); err != nil || ownerID != userID {
		return nil, 0, ErrNotFound
	}
	var total int64
	if err := s.pool.QueryRow(ctx, `
		SELECT count(*) FROM mail_label_links lk
		JOIN mail_messages m ON m.id = lk.mail_id
		WHERE lk.label_id = $1 AND m.user_id = $2 AND m.folder NOT IN ('trash', 'drafts')
		  AND NOT lk.is_deleted AND NOT m.is_deleted`, labelID, userID).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT m.id, m.user_id, m.folder, m.maildir_rel, m.message_id, m.in_reply_to, m."references", m.subject,
		       m.from_address, m.from_name, m.to_addresses, m.date, m.size_bytes, m.is_read, m.starred, m.pinned,
		       m.important, m.snooze_until, m.muted, m.body_text, m.html_body, m.created_at,
		       m.receipt_requested, m.receipt_received, m.invite_uid, m.invite_organizer
		FROM mail_label_links lk
		JOIN mail_messages m ON m.id = lk.mail_id
		WHERE lk.label_id = $1 AND m.user_id = $2 AND m.folder NOT IN ('trash', 'drafts')
		  AND NOT lk.is_deleted AND NOT m.is_deleted
		ORDER BY m.pinned DESC, m.date DESC
		LIMIT $3 OFFSET $4`, labelID, userID, size, (page-1)*size)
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
