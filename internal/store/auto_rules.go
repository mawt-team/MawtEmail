package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// AutoRule 是一条自动回复/转发规则(多规则引擎,对标网易邮箱大师)。
type AutoRule struct {
	ID      int64      `json:"id"`
	UserID  int64      `json:"-"`
	Kind    string     `json:"kind"` // reply / forward
	Enabled bool       `json:"enabled"`
	Target  string     `json:"target"`  // forward 目标地址
	Subject string     `json:"subject"` // reply 主题(空=Re: 原主题)
	Body    string     `json:"body"`
	StartAt *time.Time `json:"start_at,omitempty"`
	EndAt   *time.Time `json:"end_at,omitempty"`
}

// RuleActive 纯函数:规则在 now 时刻是否处于生效时间窗内(启用开关另判)。
// start/end 为 nil 表示不限。供收信挂钩与单测共用。
func RuleActive(start, end *time.Time, now time.Time) bool {
	if start != nil && now.Before(*start) {
		return false
	}
	if end != nil && now.After(*end) {
		return false
	}
	return true
}

// MatchAddrList 纯函数:from 是否命中地址列表条目(精确地址或 @域名 后缀匹配)。
// 黑白名单共用同一匹配规则。
func MatchAddrList(list []string, from string) bool {
	from = strings.ToLower(strings.TrimSpace(from))
	if from == "" {
		return false
	}
	for _, e := range list {
		e = strings.ToLower(strings.TrimSpace(e))
		if e == "" {
			continue
		}
		if strings.HasPrefix(e, "@") {
			// @域名:匹配发件地址域名(含子域,点边界)
			dom := e[1:]
			fromDom := ""
			if i := strings.LastIndex(from, "@"); i >= 0 {
				fromDom = from[i+1:]
			}
			if fromDom == dom || strings.HasSuffix(fromDom, "."+dom) {
				return true
			}
			continue
		}
		if e == from {
			return true
		}
	}
	return false
}

// MatchBlacklist 黑名单命中判定(精确地址或 @域名 后缀匹配)。
func MatchBlacklist(list []string, from string) bool {
	return MatchAddrList(list, from)
}

// MatchWhitelist 白名单命中判定(精确地址或 @域名 后缀匹配)。
func MatchWhitelist(list []string, from string) bool {
	return MatchAddrList(list, from)
}

const autoRuleColumns = `id, user_id, kind, enabled, target, subject, body, start_at, end_at`

func scanAutoRule(row interface{ Scan(...any) error }, r *AutoRule) error {
	return row.Scan(&r.ID, &r.UserID, &r.Kind, &r.Enabled, &r.Target, &r.Subject, &r.Body, &r.StartAt, &r.EndAt)
}

// ListAutoRules 返回用户的全部自动规则(启用在前)。
func (s *Store) ListAutoRules(ctx context.Context, userID int64) ([]AutoRule, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+autoRuleColumns+`
		FROM mail_auto_rules WHERE user_id = $1 AND NOT is_deleted
		ORDER BY enabled DESC, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AutoRule{}
	for rows.Next() {
		var r AutoRule
		if err := scanAutoRule(rows, &r); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListActiveAutoRules 返回启用中的规则(收信挂钩用)。
func (s *Store) ListActiveAutoRules(ctx context.Context, userID int64) ([]AutoRule, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+autoRuleColumns+`
		FROM mail_auto_rules WHERE user_id = $1 AND enabled AND NOT is_deleted
		ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AutoRule{}
	for rows.Next() {
		var r AutoRule
		if err := scanAutoRule(rows, &r); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetAutoRule 按 ID 查询自动规则,校验归属。
func (s *Store) GetAutoRule(ctx context.Context, userID, id int64) (*AutoRule, error) {
	var r AutoRule
	err := s.pool.QueryRow(ctx, `
		SELECT `+autoRuleColumns+`
		FROM mail_auto_rules WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, id, userID).
		Scan(&r.ID, &r.UserID, &r.Kind, &r.Enabled, &r.Target, &r.Subject, &r.Body, &r.StartAt, &r.EndAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// CreateAutoRule 创建自动规则。actor 为操作人。
func (s *Store) CreateAutoRule(ctx context.Context, actor, userID int64, r *AutoRule) (*AutoRule, error) {
	err := s.pool.QueryRow(ctx, `
		INSERT INTO mail_auto_rules (user_id, kind, enabled, target, subject, body, start_at, end_at, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)
		RETURNING `+autoRuleColumns,
		userID, r.Kind, r.Enabled, r.Target, r.Subject, r.Body, r.StartAt, r.EndAt, actor).
		Scan(&r.ID, &r.UserID, &r.Kind, &r.Enabled, &r.Target, &r.Subject, &r.Body, &r.StartAt, &r.EndAt)
	if err != nil {
		return nil, translateErr(err)
	}
	return r, nil
}

// UpdateAutoRule 更新自动规则。actor 为操作人。
func (s *Store) UpdateAutoRule(ctx context.Context, actor, userID, id int64, r *AutoRule) (*AutoRule, error) {
	err := s.pool.QueryRow(ctx, `
		UPDATE mail_auto_rules SET kind = $4, enabled = $5, target = $6, subject = $7, body = $8,
		 start_at = $9, end_at = $10, updated_by = $11, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted
		RETURNING `+autoRuleColumns,
		id, userID, actor, r.Kind, r.Enabled, r.Target, r.Subject, r.Body, r.StartAt, r.EndAt, actor).
		Scan(&r.ID, &r.UserID, &r.Kind, &r.Enabled, &r.Target, &r.Subject, &r.Body, &r.StartAt, &r.EndAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, translateErr(err)
	}
	return r, nil
}

// DeleteAutoRule 软删除自动规则。actor 为操作人。
func (s *Store) DeleteAutoRule(ctx context.Context, actor, userID, id int64) error {
	res, err := s.pool.Exec(ctx, `
		UPDATE mail_auto_rules SET is_deleted = TRUE, deleted_by = $3, deleted_at = now(),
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

// ClaimAutoRuleSend 去重:每规则每发件人每日仅一次。成功抢占返回 true。
func (s *Store) ClaimAutoRuleSend(ctx context.Context, ruleID int64, sender string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO mail_auto_rule_log (rule_id, sender, day)
		VALUES ($1, $2, CURRENT_DATE)
		ON CONFLICT (rule_id, lower(sender), day) DO NOTHING`, ruleID, sender)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}
