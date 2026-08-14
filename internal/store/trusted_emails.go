package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

type TrustedEmails struct {
	Primary string `json:"primary"`
	Backup  string `json:"backup"`
}

func (s *Store) GetTrustedEmails(ctx context.Context, userID int64) (TrustedEmails, error) {
	var out TrustedEmails
	err := s.pool.QueryRow(ctx, `
		SELECT trusted_email, backup_trusted_email
		FROM users WHERE id = $1 AND NOT is_deleted`, userID).Scan(&out.Primary, &out.Backup)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, ErrNotFound
	}
	return out, err
}

func (s *Store) UpdateTrustedEmail(ctx context.Context, actor, userID int64, slot, email string) error {
	column := "trusted_email"
	if slot == "backup" {
		column = "backup_trusted_email"
	}
	tag, err := s.pool.Exec(ctx, `UPDATE users SET `+column+` = $3, updated_by = $2, updated_at = now()
		WHERE id = $1 AND NOT is_deleted`, userID, actor, email)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
