package store

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

// ClassificationRule 邮件分类规则(订阅/广告/垃圾邮件匹配关键词)。
type ClassificationRule struct {
	ID         int64     `json:"id"`
	Category   string    `json:"category"`
	MatchField string    `json:"match_field"`
	Keyword    string    `json:"keyword"`
	IsEnabled  bool      `json:"is_enabled"`
	SortOrder  int       `json:"sort_order"`
	CreatedBy  int64     `json:"created_by"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedBy  int64     `json:"updated_by"`
	UpdatedAt  time.Time `json:"updated_at"`
}

const classificationRuleColumns = `id, category, match_field, keyword, is_enabled, sort_order, created_by, created_at, updated_by, updated_at`

func scanClassificationRule(row interface{ Scan(...any) error }, r *ClassificationRule) error {
	return row.Scan(&r.ID, &r.Category, &r.MatchField, &r.Keyword, &r.IsEnabled, &r.SortOrder,
		&r.CreatedBy, &r.CreatedAt, &r.UpdatedBy, &r.UpdatedAt)
}

// ListClassificationRules 返回分类规则列表;category 非空时按分类过滤,为空返回全部。
func (s *Store) ListClassificationRules(ctx context.Context, category string) ([]ClassificationRule, error) {
	q := `SELECT ` + classificationRuleColumns + `
		FROM mail_classification_rules
		WHERE NOT is_deleted`
	args := []any{}
	if category != "" {
		args = append(args, category)
		q += ` AND category = $1`
	}
	q += ` ORDER BY category, sort_order, id`
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ClassificationRule
	for rows.Next() {
		var r ClassificationRule
		if err := scanClassificationRule(rows, &r); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

func (s *Store) ListClassificationRulesPaged(ctx context.Context, category string, page, size int) ([]ClassificationRule, int64, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	where := "WHERE NOT is_deleted"
	args := []any{}
	if category != "" {
		args = append(args, category)
		where += " AND category = $1"
	}
	var total int64
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM mail_classification_rules `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, size, (page-1)*size)
	rows, err := s.pool.Query(ctx, `SELECT `+classificationRuleColumns+` FROM mail_classification_rules `+where+
		` ORDER BY category, sort_order, id LIMIT $`+fmt.Sprintf("%d", len(args)-1)+` OFFSET $`+fmt.Sprintf("%d", len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []ClassificationRule{}
	for rows.Next() {
		var r ClassificationRule
		if err := scanClassificationRule(rows, &r); err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

// GetClassificationRule 返回单条分类规则。
func (s *Store) GetClassificationRule(ctx context.Context, id int64) (*ClassificationRule, error) {
	var r ClassificationRule
	err := s.pool.QueryRow(ctx, `SELECT `+classificationRuleColumns+`
		FROM mail_classification_rules WHERE id = $1 AND NOT is_deleted`, id).Scan(
		&r.ID, &r.Category, &r.MatchField, &r.Keyword, &r.IsEnabled, &r.SortOrder,
		&r.CreatedBy, &r.CreatedAt, &r.UpdatedBy, &r.UpdatedAt)
	if err != nil {
		return nil, ErrNotFound
	}
	return &r, nil
}

// CreateClassificationRule 新增分类规则。
func (s *Store) CreateClassificationRule(ctx context.Context, createdBy int64, category, matchField, keyword string, isEnabled bool, sortOrder int) (*ClassificationRule, error) {
	var r ClassificationRule
	err := s.pool.QueryRow(ctx, `
		INSERT INTO mail_classification_rules (category, match_field, keyword, is_enabled, sort_order, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $6)
		RETURNING `+classificationRuleColumns,
		category, matchField, keyword, isEnabled, sortOrder, createdBy).Scan(
		&r.ID, &r.Category, &r.MatchField, &r.Keyword, &r.IsEnabled, &r.SortOrder,
		&r.CreatedBy, &r.CreatedAt, &r.UpdatedBy, &r.UpdatedAt)
	if err != nil {
		if pgErrIsUniqueViolation(err) {
			return nil, ErrConflict
		}
		return nil, err
	}
	classificationCacheMu.Lock()
	classificationCache = nil
	classificationCacheMu.Unlock()
	return &r, nil
}

// UpdateClassificationRule 更新分类规则(关键词/匹配字段/启用状态/排序)。
func (s *Store) UpdateClassificationRule(ctx context.Context, updatedBy int64, id int64, patch map[string]any) error {
	// 允许更新的列白名单
	allowed := map[string]bool{
		"category": true, "match_field": true, "keyword": true,
		"is_enabled": true, "sort_order": true,
	}
	sets := []string{`updated_by = $1`, `updated_at = now()`}
	args := []any{updatedBy}
	for k, v := range patch {
		if !allowed[k] {
			continue
		}
		args = append(args, v)
		sets = append(sets, k+` = $`+fmt.Sprintf("%d", len(args)))
	}
	args = append(args, id)
	q := `UPDATE mail_classification_rules SET ` + strings.Join(sets, ", ") + ` WHERE id = $` + fmt.Sprintf("%d", len(args)) + ` AND NOT is_deleted`
	ct, err := s.pool.Exec(ctx, q, args...)
	if err != nil {
		if pgErrIsUniqueViolation(err) {
			return ErrConflict
		}
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	classificationCacheMu.Lock()
	classificationCache = nil
	classificationCacheMu.Unlock()
	return nil
}

// DeleteClassificationRule 软删除分类规则。
func (s *Store) DeleteClassificationRule(ctx context.Context, deletedBy int64, id int64) error {
	ct, err := s.pool.Exec(ctx, `
		UPDATE mail_classification_rules
		SET is_deleted = TRUE, deleted_by = $1, deleted_at = now(), updated_at = now(), updated_by = $1
		WHERE id = $2 AND NOT is_deleted`, deletedBy, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	classificationCacheMu.Lock()
	classificationCache = nil
	classificationCacheMu.Unlock()
	return nil
}

// ---------------------------------------------------------------------------
// 分类关键词缓存(60s TTL,供订阅/广告邮件虚拟视图查询使用)
// ---------------------------------------------------------------------------

// classificationCacheEntry 缓存条目:category → matchField → keywords。
type classificationCacheEntry struct {
	data     map[string]map[string][]string
	loadedAt time.Time
}

var (
	classificationCache   *classificationCacheEntry
	classificationCacheMu sync.RWMutex
	classificationTTL     = 60 * time.Second
)

// LoadClassificationKeywords 加载指定分类的启用规则,按 match_field 分组;
// 带 60s TTL 内存缓存,缓存未命中或过期时查库,失败时回退到硬编码默认值。
func (s *Store) LoadClassificationKeywords(ctx context.Context, category string) map[string][]string {
	classificationCacheMu.RLock()
	if classificationCache != nil && time.Since(classificationCache.loadedAt) < classificationTTL {
		if fields, ok := classificationCache.data[category]; ok {
			classificationCacheMu.RUnlock()
			return fields
		}
		classificationCacheMu.RUnlock()
		return nil
	}
	classificationCacheMu.RUnlock()

	// 缓存未命中或过期:加载全部分类
	all := s.loadAllClassificationRules(ctx)

	classificationCacheMu.Lock()
	classificationCache = &classificationCacheEntry{data: all, loadedAt: time.Now()}
	classificationCacheMu.Unlock()

	if fields, ok := all[category]; ok {
		return fields
	}
	return nil
}

// loadAllClassificationRules 从数据库加载全部启用规则;失败返回硬编码默认值。
func (s *Store) loadAllClassificationRules(ctx context.Context) map[string]map[string][]string {
	rows, err := s.pool.Query(ctx, `
		SELECT category, match_field, keyword
		FROM mail_classification_rules
		WHERE is_enabled AND NOT is_deleted
		ORDER BY category, sort_order, id`)
	if err != nil {
		return defaultClassificationRules()
	}
	defer rows.Close()

	out := map[string]map[string][]string{}
	for rows.Next() {
		var cat, field, kw string
		if err := rows.Scan(&cat, &field, &kw); err != nil {
			continue
		}
		if out[cat] == nil {
			out[cat] = map[string][]string{}
		}
		out[cat][field] = append(out[cat][field], kw)
	}
	// 数据库无数据时回退到默认值
	if len(out) == 0 {
		return defaultClassificationRules()
	}
	return out
}

// defaultClassificationRules 返回硬编码默认分类关键词(数据库无数据时回退使用)。
func defaultClassificationRules() map[string]map[string][]string {
	return map[string]map[string][]string{
		"subscription": {
			"from_address": {"noreply", "no-reply", "newsletter", "digest", "notification", "update", "info", "support", "mailing"},
			"subject":      {"订阅", "newsletter", "digest", "weekly", "monthly", "update", "更新"},
		},
		"ads": {
			"subject": {"优惠", "促销", "打折", "折扣", "限时", "秒杀", "优惠券", "代金券", "满减", "特价", "立减", "免费", "抽奖", "红包", "coupon", "sale", "promo", "discount", "offer", "deal"},
		},
	}
}

// pgErrIsUniqueViolation 判断 PostgreSQL 唯一约束冲突错误(23505)。
func pgErrIsUniqueViolation(err error) bool {
	// 通过错误消息包含 "duplicate key" 或 "unique constraint" 判断
	s := err.Error()
	return strings.Contains(s, "23505") || strings.Contains(s, "duplicate key") || strings.Contains(s, "unique constraint")
}
