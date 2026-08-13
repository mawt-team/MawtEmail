package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// AggregateRule 是邮件聚合规则(用户按字段+子串归组邮件为虚拟会话)。
type AggregateRule struct {
	ID         int64     `json:"id"`
	UserID     int64     `json:"user_id"`
	AccountID  int64     `json:"account_id"`  // 0=本地账号,>0=外部代收账号ID
	Name       string    `json:"name"`        // 规则展示名(账号邮箱或自定义)
	Field      string    `json:"field"`       // from / subject / to
	Pattern    string    `json:"pattern"`     // 匹配子串
	Active     bool      `json:"active"`
	IsSystem   bool      `json:"is_system"`   // 是否系统根据历史邮件自动生成
	SortOrder  int       `json:"sort_order"`  // 同账号内执行顺序
	CreatedAt  time.Time `json:"created_at"`
}

// ListAggregateRules 返回用户的全部聚合规则，按账号、顺序号排序。
func (s *Store) ListAggregateRules(ctx context.Context, userID int64) ([]AggregateRule, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, account_id, name, field, pattern, active, is_system, sort_order, created_at
		FROM mail_aggregate_rules
		WHERE user_id = $1 AND NOT is_deleted
		ORDER BY account_id, sort_order, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []AggregateRule
	for rows.Next() {
		var r AggregateRule
		if err := rows.Scan(&r.ID, &r.UserID, &r.AccountID, &r.Name, &r.Field, &r.Pattern, &r.Active, &r.IsSystem, &r.SortOrder, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListAggregateRulesByAccount 返回用户某个账号下的聚合规则。
func (s *Store) ListAggregateRulesByAccount(ctx context.Context, userID, accountID int64) ([]AggregateRule, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, account_id, name, field, pattern, active, is_system, sort_order, created_at
		FROM mail_aggregate_rules
		WHERE user_id = $1 AND account_id = $2 AND NOT is_deleted
		ORDER BY sort_order, id`, userID, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []AggregateRule
	for rows.Next() {
		var r AggregateRule
		if err := rows.Scan(&r.ID, &r.UserID, &r.AccountID, &r.Name, &r.Field, &r.Pattern, &r.Active, &r.IsSystem, &r.SortOrder, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CreateAggregateRule 创建聚合规则。actor 为操作人。
func (s *Store) CreateAggregateRule(ctx context.Context, actor int64, r *AggregateRule) (*AggregateRule, error) {
	err := s.pool.QueryRow(ctx, `
		INSERT INTO mail_aggregate_rules (user_id, account_id, name, field, pattern, active, is_system, sort_order, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)
		RETURNING id, created_at`,
		r.UserID, r.AccountID, r.Name, r.Field, r.Pattern, r.Active, r.IsSystem, r.SortOrder, actor,
	).Scan(&r.ID, &r.CreatedAt)
	if err != nil {
		return nil, translateErr(err)
	}
	return r, nil
}

// UpdateAggregateRuleOrder 更新单条规则的排序号。actor 为操作人。
func (s *Store) UpdateAggregateRuleOrder(ctx context.Context, actor, userID, id int64, sortOrder int) error {
	res, err := s.pool.Exec(ctx,
		`UPDATE mail_aggregate_rules
		 SET sort_order = $4, updated_by = $2, updated_at = now()
		 WHERE id = $1 AND user_id = $3 AND NOT is_deleted`, id, actor, userID, sortOrder)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteAggregateRule 软删除聚合规则。actor 为操作人。
func (s *Store) DeleteAggregateRule(ctx context.Context, actor, id, userID int64) error {
	res, err := s.pool.Exec(ctx,
		`UPDATE mail_aggregate_rules SET is_deleted = TRUE, deleted_by = $2, deleted_at = now(),
		 updated_by = $2, updated_at = now()
		 WHERE id = $1 AND user_id = $3 AND NOT is_deleted`, id, actor, userID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// GetAggregateRule 按 ID 查询聚合规则(含用户归属校验)。
func (s *Store) GetAggregateRule(ctx context.Context, id, userID int64) (*AggregateRule, error) {
	r := &AggregateRule{}
	err := s.pool.QueryRow(ctx, `
		SELECT id, user_id, account_id, name, field, pattern, active, is_system, sort_order, created_at
		FROM mail_aggregate_rules
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, id, userID).
		Scan(&r.ID, &r.UserID, &r.AccountID, &r.Name, &r.Field, &r.Pattern, &r.Active, &r.IsSystem, &r.SortOrder, &r.CreatedAt)
	if err == pgx.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return r, nil
}

// CountAggregateRulesByAccount 返回用户某账号下的聚合规则数(不含软删)。
func (s *Store) CountAggregateRulesByAccount(ctx context.Context, userID, accountID int64) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM mail_aggregate_rules WHERE user_id = $1 AND account_id = $2 AND NOT is_deleted`, userID, accountID).
		Scan(&n)
	return n, err
}

// GenerateAggregateRulesFromHistory 根据用户历史邮件的发件人地址自动生成聚合规则。
// 按账号(account_id)分别统计出现频次最高的发件人，去重后创建/更新系统规则。
// maxPerAccount 控制每个账号生成的最大规则数(0 则使用全局默认 60)。
func (s *Store) GenerateAggregateRulesFromHistory(ctx context.Context, userID int64, maxPerAccount int) error {
	if maxPerAccount <= 0 {
		maxPerAccount = 60
	}

	// 本地账号(0) + 每个外部代收账号分别处理。
	accounts := []int64{0}
	rows, err := s.pool.Query(ctx,
		`SELECT id FROM external_accounts WHERE user_id = $1 AND enabled AND NOT is_deleted`, userID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		accounts = append(accounts, id)
	}
	rows.Close()

	for _, accountID := range accounts {
		if err := s.generateRulesForAccount(ctx, userID, accountID, maxPerAccount); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) generateRulesForAccount(ctx context.Context, userID, accountID int64, maxPerAccount int) error {
	// 拉取该账号下出现次数最多的发件人地址(去重取前 N)。
	// local account: external_account_id IS NULL OR 0; external account: external_account_id = accountID
	var accountFilter string
	if accountID == 0 {
		accountFilter = "(external_account_id IS NULL OR external_account_id = 0)"
	} else {
		accountFilter = fmt.Sprintf("external_account_id = %d", accountID)
	}

	query := fmt.Sprintf(`
		SELECT from_address, COUNT(*) AS cnt
		FROM (
			SELECT DISTINCT user_id, from_address, thread_id
			FROM mail_messages
			WHERE user_id = $1 AND folder = 'inbox' AND %s AND NOT is_deleted
			  AND from_address IS NOT NULL AND from_address <> ''
		) t
		GROUP BY from_address
		ORDER BY cnt DESC, from_address ASC
		LIMIT $2`, accountFilter)

	rows, err := s.pool.Query(ctx, query, userID, maxPerAccount)
	if err != nil {
		return err
	}
	defer rows.Close()

	type senderStat struct {
		addr string
		cnt  int
	}
	var stats []senderStat
	for rows.Next() {
		var st senderStat
		if err := rows.Scan(&st.addr, &st.cnt); err != nil {
			return err
		}
		stats = append(stats, st)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(stats) == 0 {
		return nil
	}

	// 查询该账号下已有系统规则，保留未命中新 TopN 的规则(软删掉)，避免重复。
	existingRows, err := s.pool.Query(ctx, `
		SELECT id, pattern FROM mail_aggregate_rules
		WHERE user_id = $1 AND account_id = $2 AND is_system AND NOT is_deleted`, userID, accountID)
	if err != nil {
		return err
	}
	existing := map[string]int64{}
	for existingRows.Next() {
		var id int64
		var pattern string
		if err := existingRows.Scan(&id, &pattern); err != nil {
			existingRows.Close()
			return err
		}
		existing[strings.ToLower(pattern)] = id
	}
	existingRows.Close()

	// 软删不再位于 TopN 的旧系统规则。
	newPatterns := make(map[string]bool, len(stats))
	for _, st := range stats {
		newPatterns[strings.ToLower(st.addr)] = true
	}
	now := time.Now()
	for pattern, id := range existing {
		if !newPatterns[pattern] {
			if _, err := s.pool.Exec(ctx,
				`UPDATE mail_aggregate_rules
				 SET is_deleted = TRUE, deleted_by = $2, deleted_at = $3,
				     updated_by = $2, updated_at = $3
				 WHERE id = $1`, id, userID, now); err != nil {
				return err
			}
		}
	}

	// 插入新规则或更新排序：已存在则保留并重新排序，不存在则插入。
	for order, st := range stats {
		pattern := st.addr
		name := st.addr
		if existingID, ok := existing[strings.ToLower(pattern)]; ok {
			_, err := s.pool.Exec(ctx,
				`UPDATE mail_aggregate_rules
				 SET sort_order = $4, name = $5, updated_by = $2, updated_at = now(), is_deleted = FALSE
				 WHERE id = $1 AND user_id = $3`, existingID, userID, userID, order, name)
			if err != nil {
				return err
			}
			continue
		}
		_, err := s.pool.Exec(ctx, `
			INSERT INTO mail_aggregate_rules
			(user_id, account_id, name, field, pattern, active, is_system, sort_order, created_by, updated_by)
			VALUES ($1, $2, $3, 'from', $4, TRUE, TRUE, $5, $1, $1)`,
			userID, accountID, name, pattern, order)
		if err != nil {
			return err
		}
	}
	return nil
}
