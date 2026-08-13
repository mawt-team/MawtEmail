package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Signature 是用户邮件签名。
type Signature struct {
	ID               int64  `json:"id"`
	UserID           int64  `json:"-"`
	AccountID        int64  `json:"account_id"`        // 所属邮箱账号:0=本地账号,>0=外部代收账号
	Name             string `json:"name"`
	HTML             string `json:"html"`
	Metadata         string `json:"metadata"`          // JSON:样式/头像/结构化信息
	IsDefaultNew     bool   `json:"is_default_new"`    // 新邮件默认
	IsDefaultReply   bool   `json:"is_default_reply"`  // 回复默认
	IsDefaultForward bool   `json:"is_default_forward"` // 转发默认
}

const signatureColumns = `id, user_id, account_id, name, html, metadata, is_default_new, is_default_reply, is_default_forward`

// scanSignature 从行扫描出一个签名。
func scanSignature(row interface{ Scan(...any) error }, s *Signature) error {
	return row.Scan(&s.ID, &s.UserID, &s.AccountID, &s.Name, &s.HTML, &s.Metadata, &s.IsDefaultNew, &s.IsDefaultReply, &s.IsDefaultForward)
}

// ListSignatures 返回指定账号下的全部签名(默认在前)。accountID=0 表示本地账号。
func (s *Store) ListSignatures(ctx context.Context, userID, accountID int64) ([]Signature, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+signatureColumns+`
		FROM signatures WHERE user_id = $1 AND account_id = $2 AND NOT is_deleted
		ORDER BY is_default_new DESC, is_default_reply DESC, id`, userID, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Signature{} // 空结果返回空数组而非 null
	for rows.Next() {
		var sig Signature
		if err := scanSignature(rows, &sig); err != nil {
			return nil, err
		}
		out = append(out, sig)
	}
	return out, rows.Err()
}

// CreateSignature 创建签名;首个签名自动设为新邮件默认,默认标记互斥。actor 为操作人。
func (s *Store) CreateSignature(ctx context.Context, actor, userID int64, sig *Signature) (*Signature, error) {
	// 首个签名自动设为新邮件默认
	var cnt int64
	if err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM signatures WHERE user_id = $1 AND account_id = $2 AND NOT is_deleted`, userID, sig.AccountID).Scan(&cnt); err != nil {
		return nil, err
	}
	if cnt == 0 {
		sig.IsDefaultNew = true
	}
	err := s.pool.QueryRow(ctx, `
		INSERT INTO signatures (user_id, account_id, name, html, metadata, is_default_new, is_default_reply, is_default_forward, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING `+signatureColumns,
		userID, sig.AccountID, sig.Name, sig.HTML, sig.Metadata, sig.IsDefaultNew, sig.IsDefaultReply, sig.IsDefaultForward, actor, actor).
		Scan(&sig.ID, &sig.UserID, &sig.AccountID, &sig.Name, &sig.HTML, &sig.Metadata, &sig.IsDefaultNew, &sig.IsDefaultReply, &sig.IsDefaultForward)
	if err != nil {
		return nil, translateErr(err)
	}
	return s.applyExclusiveDefaults(ctx, actor, userID, sig)
}

// applyExclusiveDefaults 互斥默认标记:同用户同账号同场景只保留一个默认。
func (s *Store) applyExclusiveDefaults(ctx context.Context, actor, userID int64, sig *Signature) (*Signature, error) {
	if _, err := s.pool.Exec(ctx, `
		UPDATE signatures SET is_default_new = (id = $3 AND $4), is_default_reply = (id = $3 AND $5),
		       is_default_forward = (id = $3 AND $6),
		       updated_by = $1, updated_at = now()
		WHERE user_id = $1 AND account_id = $2 AND NOT is_deleted`,
		userID, sig.AccountID, sig.ID, sig.IsDefaultNew, sig.IsDefaultReply, sig.IsDefaultForward); err != nil {
		return nil, err
	}
	return sig, nil
}

// UpdateSignature 更新签名内容与默认标记;设为默认时取消同用户同账号同场景的其他默认。actor 为操作人。
func (s *Store) UpdateSignature(ctx context.Context, actor, userID, id int64, sig *Signature) (*Signature, error) {
	if err := s.pool.QueryRow(ctx, `
		UPDATE signatures SET name = $3, html = $4, metadata = $5, is_default_new = $6, is_default_reply = $7, is_default_forward = $8,
		       updated_by = $9, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND account_id = $10 AND NOT is_deleted
		RETURNING `+signatureColumns,
		id, userID, sig.Name, sig.HTML, sig.Metadata, sig.IsDefaultNew, sig.IsDefaultReply, sig.IsDefaultForward, actor, sig.AccountID).
		Scan(&sig.ID, &sig.UserID, &sig.AccountID, &sig.Name, &sig.HTML, &sig.Metadata, &sig.IsDefaultNew, &sig.IsDefaultReply, &sig.IsDefaultForward); err != nil {
		return nil, translateErr(err)
	}
	return s.applyExclusiveDefaults(ctx, actor, userID, sig)
}

// DeleteSignature 删除签名。actor 为操作人。
func (s *Store) DeleteSignature(ctx context.Context, actor, userID, id int64) error {
	res, err := s.pool.Exec(ctx, `
		UPDATE signatures SET is_deleted = TRUE, deleted_by = $3, deleted_at = now(),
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

// GetDefaultSignature 返回指定账号、指定场景的默认签名:scene=new/reply/forward。无则返回 nil。
func (s *Store) GetDefaultSignature(ctx context.Context, userID, accountID int64, scene string) (*Signature, error) {
	col := "is_default_reply"
	switch scene {
	case "new":
		col = "is_default_new"
	case "forward":
		col = "is_default_forward"
	}
	sig := &Signature{}
	err := s.pool.QueryRow(ctx, `
		SELECT `+signatureColumns+`
		FROM signatures WHERE user_id = $1 AND account_id = $2 AND `+col+` AND NOT is_deleted
		ORDER BY id LIMIT 1`, userID, accountID).
		Scan(&sig.ID, &sig.UserID, &sig.AccountID, &sig.Name, &sig.HTML, &sig.Metadata, &sig.IsDefaultNew, &sig.IsDefaultReply, &sig.IsDefaultForward)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return sig, nil
}
