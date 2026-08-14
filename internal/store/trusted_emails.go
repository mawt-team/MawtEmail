package store

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/mawtemail/mawtemail/internal/domain"
)

type TrustedEmails struct {
	Primary string `json:"primary"`
	Backup  string `json:"backup"`
}

// GetUserByLoginEmail resolves a mailbox account from its registered address,
// primary trusted email, or backup trusted email. The registered address wins
// if it is also used as another account's trusted address.
func (s *Store) GetUserByLoginEmail(ctx context.Context, email string) (*domain.User, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if u, domainName, err := s.GetUserByEmail(ctx, email); err == nil {
		return u, domainName, nil
	} else if !errors.Is(err, ErrNotFound) {
		return nil, "", err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT u.local_part || '@' || d.name
		FROM users u
		JOIN domains d ON d.id = u.domain_id AND NOT d.is_deleted
		WHERE NOT u.is_deleted
		  AND (lower(u.trusted_email) = $1 OR lower(u.backup_trusted_email) = $1)
		ORDER BY u.id
		LIMIT 2`, email)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	addresses := make([]string, 0, 2)
	for rows.Next() {
		var address string
		if err := rows.Scan(&address); err != nil {
			return nil, "", err
		}
		addresses = append(addresses, address)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	if len(addresses) == 0 {
		return nil, "", ErrNotFound
	}
	if len(addresses) > 1 {
		return nil, "", ErrConflict
	}
	return s.GetUserByEmail(ctx, addresses[0])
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
