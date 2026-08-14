package store

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// migrationRenamedFrom 记录历史重复编号迁移的重命名(新文件名 → 旧文件名):
// 迁移按完整文件名记录,历史部署的 schema_migrations 存的是旧名;
// 启动时若新名未应用而旧名已应用,把记录迁移为新名并跳过,避免已部署环境重复执行;
// 新部署则直接按新名执行(所有被重命名迁移的 SQL 均幂等,顺序无硬依赖)。
var migrationRenamedFrom = map[string]string{
	"081_search_filters.sql":       "021_search_filters.sql",
	"082_notify_prefs.sql":         "022_notify_prefs.sql",
	"083_mail_auto_rules.sql":      "043_mail_auto_rules.sql",
	"084_service_agreements.sql":   "055_service_agreements.sql",
	"085_cloud_folders.sql":        "057_cloud_folders.sql",
	"086_user_protocol_prefs.sql":  "061_user_protocol_prefs.sql",
	"087_session_device_info.sql":  "067_session_device_info.sql",
}

// migrate 按文件名顺序执行 dir 下的 *.sql 迁移脚本,
// 已执行的迁移记录在 schema_migrations 表,保证幂等。
func (s *Store) migrate(ctx context.Context, dir string) error {
	if _, err := s.pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)`); err != nil {
		return fmt.Errorf("创建 schema_migrations 表: %w", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("读取迁移目录 %s: %w", dir, err)
	}

	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)

	for _, name := range files {
		applied, err := s.isApplied(ctx, name)
		if err != nil {
			return err
		}
		if !applied {
			// 历史重复编号重命名兼容:老部署按旧文件名执行过,
			// 把 schema_migrations 记录迁移为新名并跳过执行。
			if old, ok := migrationRenamedFrom[name]; ok {
				oldApplied, err := s.isApplied(ctx, old)
				if err != nil {
					return err
				}
				if oldApplied {
					if _, err := s.pool.Exec(ctx,
						`UPDATE schema_migrations SET version = $1 WHERE version = $2`, name, old); err != nil {
						return fmt.Errorf("迁移重命名记录 %s → %s: %w", old, name, err)
					}
					continue
				}
			}
		} else {
			continue
		}

		sqlBytes, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return fmt.Errorf("读取迁移 %s: %w", name, err)
		}

		tx, err := s.pool.Begin(ctx)
		if err != nil {
			return fmt.Errorf("开启事务(迁移 %s): %w", name, err)
		}
		if _, err := tx.Exec(ctx, string(sqlBytes)); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("执行迁移 %s: %w", name, err)
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO schema_migrations (version) VALUES ($1)`, name); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("记录迁移 %s: %w", name, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("提交迁移 %s: %w", name, err)
		}
	}
	return nil
}

func (s *Store) isApplied(ctx context.Context, version string) (bool, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM schema_migrations WHERE version = $1`, version).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("查询迁移状态 %s: %w", version, err)
	}
	return n > 0, nil
}
