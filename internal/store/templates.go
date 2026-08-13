package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// MailTemplate 是写信模板(主题+正文+HTML 正文)。
type MailTemplate struct {
	ID        int64  `json:"id"`
	UserID    int64  `json:"-"`
	AccountID int64  `json:"account_id"` // 所属邮箱账号:0=本地账号,>0=外部代收账号
	Name      string `json:"name"`
	Subject   string `json:"subject"`
	Body      string `json:"body"`
	HTML      string `json:"html"`
	DefaultNew     bool `json:"default_new"`     // 写新邮件默认模板
	DefaultReply   bool `json:"default_reply"`   // 回复默认模板
	DefaultForward bool `json:"default_forward"` // 转发默认模板
}

const templateColumns = `id, user_id, account_id, name, subject, body, html, default_new, default_reply, default_forward`

func scanTemplate(row interface{ Scan(...any) error }, t *MailTemplate) error {
	return row.Scan(&t.ID, &t.UserID, &t.AccountID, &t.Name, &t.Subject, &t.Body, &t.HTML, &t.DefaultNew, &t.DefaultReply, &t.DefaultForward)
}

// ListTemplates 返回指定账号下的全部写信模板。accountID=0 表示本地账号。
func (s *Store) ListTemplates(ctx context.Context, userID, accountID int64) ([]MailTemplate, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+templateColumns+` FROM mail_templates
		WHERE user_id = $1 AND account_id = $2 AND NOT is_deleted ORDER BY id`, userID, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []MailTemplate{}
	for rows.Next() {
		var t MailTemplate
		if err := scanTemplate(rows, &t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// CreateTemplate 创建模板(同名软删后允许重建)。actor 为操作人。
func (s *Store) CreateTemplate(ctx context.Context, actor, userID int64, t *MailTemplate) (*MailTemplate, error) {
	err := s.pool.QueryRow(ctx, `
		INSERT INTO mail_templates (user_id, account_id, name, subject, body, html, default_new, default_reply, default_forward, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (user_id, account_id, lower(name)) WHERE NOT is_deleted DO NOTHING
		RETURNING `+templateColumns,
		userID, t.AccountID, t.Name, t.Subject, t.Body, t.HTML, t.DefaultNew, t.DefaultReply, t.DefaultForward, actor).
		Scan(&t.ID, &t.UserID, &t.AccountID, &t.Name, &t.Subject, &t.Body, &t.HTML, &t.DefaultNew, &t.DefaultReply, &t.DefaultForward)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrConflict
		}
		return nil, translateErr(err)
	}
	return s.applyTemplateDefaults(ctx, actor, userID, t)
}

// applyTemplateDefaults 互斥默认标记:同用户同账号同场景只保留一个默认模板。
func (s *Store) applyTemplateDefaults(ctx context.Context, actor, userID int64, t *MailTemplate) (*MailTemplate, error) {
	if _, err := s.pool.Exec(ctx, `
		UPDATE mail_templates SET default_new = (id = $3 AND $4), default_reply = (id = $3 AND $5),
		       default_forward = (id = $3 AND $6), updated_by = $1, updated_at = now()
		WHERE user_id = $1 AND account_id = $2 AND NOT is_deleted`,
		userID, t.AccountID, t.ID, t.DefaultNew, t.DefaultReply, t.DefaultForward); err != nil {
		return nil, err
	}
	return t, nil
}

// UpdateTemplate 更新模板内容。actor 为操作人。
func (s *Store) UpdateTemplate(ctx context.Context, actor, userID, id int64, t *MailTemplate) error {
	res, err := s.pool.Exec(ctx, `
		UPDATE mail_templates SET name = $3, subject = $4, body = $5, html = $6,
		 default_new = $7, default_reply = $8, default_forward = $9,
		 updated_by = $10, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND account_id = $11 AND NOT is_deleted`,
		id, userID, t.Name, t.Subject, t.Body, t.HTML, t.DefaultNew, t.DefaultReply, t.DefaultForward, actor, t.AccountID)
	if err != nil {
		return translateErr(err)
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	_, err = s.applyTemplateDefaults(ctx, actor, userID, t)
	return err
}

// DeleteTemplate 软删除模板。actor 为操作人。
func (s *Store) DeleteTemplate(ctx context.Context, actor, userID, id int64) error {
	res, err := s.pool.Exec(ctx, `
		UPDATE mail_templates SET is_deleted = TRUE, deleted_by = $3, deleted_at = now(),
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
