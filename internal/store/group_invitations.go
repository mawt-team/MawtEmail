package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type MailListInvitation struct {
	ID               int64     `json:"id"`
	ListID           int64     `json:"list_id"`
	ListAddress      string    `json:"list_address"`
	ListName         string    `json:"list_name"`
	InviterID        int64     `json:"inviter_id"`
	InviteeEmail     string    `json:"invitee_email"`
	BypassApproval   bool      `json:"bypass_approval"`
	ApprovalRequired bool      `json:"approval_required"`
	Status           string    `json:"status"`
	ExpiresAt        time.Time `json:"expires_at"`
}

func (s *Store) CreateMailListInvitation(ctx context.Context, actor, listID int64, inviteeEmail, tokenHash string, bypass bool, expiresAt time.Time) (*MailListInvitation, error) {
	var inv MailListInvitation
	err := s.pool.QueryRow(ctx, `
		INSERT INTO mail_list_invitations
			(list_id, inviter_id, invitee_email, token_hash, bypass_approval, expires_at, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $2, $2)
		RETURNING id, list_id, inviter_id, invitee_email, bypass_approval, status, expires_at`,
		listID, actor, strings.ToLower(strings.TrimSpace(inviteeEmail)), tokenHash, bypass, expiresAt).
		Scan(&inv.ID, &inv.ListID, &inv.InviterID, &inv.InviteeEmail, &inv.BypassApproval, &inv.Status, &inv.ExpiresAt)
	return &inv, err
}

func (s *Store) GetMailListInvitation(ctx context.Context, tokenHash string) (*MailListInvitation, error) {
	var inv MailListInvitation
	err := s.pool.QueryRow(ctx, `
		SELECT i.id, i.list_id, l.address, l.name, i.inviter_id, i.invitee_email,
		       i.bypass_approval, l.join_approval_required, i.status, i.expires_at
		FROM mail_list_invitations i
		JOIN mail_lists l ON l.id = i.list_id AND NOT l.is_deleted
		WHERE i.token_hash = $1 AND NOT i.is_deleted`, tokenHash).
		Scan(&inv.ID, &inv.ListID, &inv.ListAddress, &inv.ListName, &inv.InviterID, &inv.InviteeEmail,
			&inv.BypassApproval, &inv.ApprovalRequired, &inv.Status, &inv.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &inv, err
}

// AcceptMailListInvitation 原子消费邀请。返回 reviewing=true 表示已进入群审核队列。
func (s *Store) AcceptMailListInvitation(ctx context.Context, actor, userID int64, userEmail, displayName, tokenHash string) (reviewing bool, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var id, listID int64
	var invitee, status string
	var bypass, approvalRequired bool
	var expires time.Time
	err = tx.QueryRow(ctx, `
		SELECT i.id, i.list_id, i.invitee_email, i.bypass_approval, i.status, i.expires_at,
		       l.join_approval_required
		FROM mail_list_invitations i
		JOIN mail_lists l ON l.id = i.list_id AND NOT l.is_deleted
		WHERE i.token_hash = $1 AND NOT i.is_deleted FOR UPDATE`, tokenHash).
		Scan(&id, &listID, &invitee, &bypass, &status, &expires, &approvalRequired)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, err
	}
	if status != "pending" || time.Now().After(expires) {
		return false, ErrConflict
	}
	userEmail = strings.ToLower(strings.TrimSpace(userEmail))
	if invitee != "" && !strings.EqualFold(invitee, userEmail) {
		return false, ErrConflict
	}
	if bypass || !approvalRequired {
		if err := addListMemberTx(ctx, tx, actor, listID, userEmail); err != nil {
			return false, err
		}
		_, err = tx.Exec(ctx, `
			UPDATE mail_list_invitations SET status = 'accepted', accepted_by = $1, accepted_at = now(),
				updated_by = $2, updated_at = now() WHERE id = $3`, userID, actor, id)
	} else {
		_, err = tx.Exec(ctx, `
			INSERT INTO mail_list_join_requests
				(list_id, user_id, email, name, reason, created_by, updated_by)
			VALUES ($1, $2, $3, $4, '通过邀请链接申请加入', $2, $2)
			ON CONFLICT (list_id, lower(email)) WHERE status = 'pending' AND NOT is_deleted DO NOTHING`,
			listID, userID, userEmail, strings.TrimSpace(displayName))
		if err == nil {
			_, err = tx.Exec(ctx, `
				UPDATE mail_list_invitations SET status = 'reviewing', accepted_by = $1, accepted_at = now(),
					updated_by = $2, updated_at = now() WHERE id = $3`, userID, actor, id)
		}
		reviewing = true
	}
	if err != nil {
		return false, err
	}
	return reviewing, tx.Commit(ctx)
}
