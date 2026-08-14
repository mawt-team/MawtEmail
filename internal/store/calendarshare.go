package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// CalendarShare 是日历共享关系(属主 -> 被共享用户)。
type CalendarShare struct {
	ID        int64     `json:"id"`
	OwnerID   int64     `json:"owner_id"`
	OwnerName string    `json:"owner_name,omitempty"` // 属主显示名/邮箱(列表接口填充)
	Perm      string    `json:"perm"`                 // read / write
	CreatedAt time.Time `json:"created_at"`
}

// CreateCalendarShare 创建共享关系(按属主 id + 被共享人邮箱)。actor 为操作人。
// 返回错误:ErrNotFound=被共享用户不存在,ErrConflict=已共享。
func (s *Store) CreateCalendarShare(ctx context.Context, actor, ownerID int64, shareeEmail, perm string) error {
	var shareeID int64
	err := s.pool.QueryRow(ctx, `
		SELECT u.id FROM users u
		JOIN domains d ON d.id = u.domain_id AND NOT d.is_deleted
		WHERE lower(u.local_part || '@' || d.name) = lower($1) AND u.is_active AND NOT u.is_deleted`,
		shareeEmail).Scan(&shareeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if shareeID == ownerID {
		return errors.New("不能共享给自己")
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO calendar_shares (owner_id, sharee_id, perm, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $4)
		ON CONFLICT (owner_id, sharee_id) WHERE NOT is_deleted DO UPDATE SET
			perm = EXCLUDED.perm, updated_by = EXCLUDED.updated_by, updated_at = now(),
			is_deleted = FALSE, deleted_by = 0, deleted_at = NULL`,
		ownerID, shareeID, perm, actor)
	if err != nil {
		return err
	}
	return nil
}

// ListCalendarSharesFor 返回共享给某用户(被共享人)的日历属主列表。
func (s *Store) ListCalendarSharesFor(ctx context.Context, shareeID int64) ([]CalendarShare, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT cs.id, cs.owner_id, u.display_name, u.local_part || '@' || d.name, cs.perm, cs.created_at
		FROM calendar_shares cs
		JOIN users u ON u.id = cs.owner_id AND NOT u.is_deleted
		JOIN domains d ON d.id = u.domain_id AND NOT d.is_deleted
		WHERE cs.sharee_id = $1 AND NOT cs.is_deleted
		ORDER BY cs.created_at DESC`, shareeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []CalendarShare{}
	for rows.Next() {
		var cs CalendarShare
		var displayName, email string
		if err := rows.Scan(&cs.ID, &cs.OwnerID, &displayName, &email, &cs.Perm, &cs.CreatedAt); err != nil {
			return nil, err
		}
		if displayName != "" {
			cs.OwnerName = displayName + " <" + email + ">"
		} else {
			cs.OwnerName = email
		}
		out = append(out, cs)
	}
	return out, rows.Err()
}

// ListCalendarSharesBy 返回某用户(属主)共享出去的日历列表。
func (s *Store) ListCalendarSharesBy(ctx context.Context, ownerID int64) ([]CalendarShare, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT cs.id, cs.owner_id, u.display_name, u.local_part || '@' || d.name, cs.perm, cs.created_at
		FROM calendar_shares cs
		JOIN users u ON u.id = cs.sharee_id AND NOT u.is_deleted
		JOIN domains d ON d.id = u.domain_id AND NOT d.is_deleted
		WHERE cs.owner_id = $1 AND NOT cs.is_deleted
		ORDER BY cs.created_at DESC`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []CalendarShare{}
	for rows.Next() {
		var cs CalendarShare
		var displayName, email string
		if err := rows.Scan(&cs.ID, &cs.OwnerID, &displayName, &email, &cs.Perm, &cs.CreatedAt); err != nil {
			return nil, err
		}
		if displayName != "" {
			cs.OwnerName = displayName + " <" + email + ">"
		} else {
			cs.OwnerName = email
		}
		out = append(out, cs)
	}
	return out, rows.Err()
}

// DeleteCalendarShare 删除共享关系(属主或本人)。actor 为操作人。
func (s *Store) DeleteCalendarShare(ctx context.Context, actor, ownerID, shareeID int64) error {
	res, err := s.pool.Exec(ctx, `
		UPDATE calendar_shares SET is_deleted = TRUE, deleted_by = $3, deleted_at = now(),
		 updated_by = $3, updated_at = now()
		WHERE owner_id = $1 AND sharee_id = $2 AND NOT is_deleted`, ownerID, shareeID, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
