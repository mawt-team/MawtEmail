package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// RecoveryCodeHash 计算恢复码的 SHA-256 哈希(不存明文)。
func RecoveryCodeHash(code string) string {
	h := sha256.Sum256([]byte(code))
	return hex.EncodeToString(h[:])
}

// GenerateRecoveryCodes 生成 n 个 2FA 恢复码并存储哈希,返回明文(仅展示一次)。
// actor 为操作人。
func (s *Store) GenerateRecoveryCodes(ctx context.Context, actor, userID int64, n int) ([]string, error) {
	if n < 1 || n > 20 {
		n = 10
	}
	codes := make([]string, 0, n)
	hashes := make([]string, 0, n)
	for i := 0; i < n; i++ {
		b := make([]byte, 10)
		if _, err := rand.Read(b); err != nil {
			return nil, err
		}
		// 格式:XXXX-XXXX-XXXX(便于抄写)
		code := fmt.Sprintf("%s-%s-%s",
			hex.EncodeToString(b[0:2]), hex.EncodeToString(b[2:5]), hex.EncodeToString(b[5:8]))
		codes = append(codes, code)
		hashes = append(hashes, RecoveryCodeHash(code))
	}
	if _, err := s.pool.Exec(ctx, `
		UPDATE users SET recovery_codes = $3, updated_by = $2, updated_at = now()
		WHERE id = $1 AND is_active AND NOT is_deleted`, userID, actor, hashes); err != nil {
		return nil, err
	}
	return codes, nil
}

// ConsumeRecoveryCode 校验并消费一个恢复码(匹配哈希后从列表移除,一次性)。
func (s *Store) ConsumeRecoveryCode(ctx context.Context, userID int64, code string) (bool, error) {
	hash := RecoveryCodeHash(code)
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	var codes []string
	// FOR UPDATE 行锁:防止两个并发请求用同一恢复码各读一份列表、后写覆盖先写导致一次性码被重复使用
	if err := tx.QueryRow(ctx, `
		SELECT recovery_codes FROM users WHERE id = $1 AND is_active AND NOT is_deleted FOR UPDATE`, userID).
		Scan(&codes); err != nil {
		if err == pgx.ErrNoRows {
			return false, nil
		}
		return false, err
	}
	found := -1
	for i, c := range codes {
		if c == hash {
			found = i
			break
		}
	}
	if found < 0 {
		return false, nil
	}
	codes = append(codes[:found], codes[found+1:]...)
	if _, err := tx.Exec(ctx, `
		UPDATE users SET recovery_codes = $2, updated_by = $1, updated_at = now()
		WHERE id = $1`, userID, codes); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// RecoveryCodesCount 返回用户剩余恢复码数量(前端展示)。
func (s *Store) RecoveryCodesCount(ctx context.Context, userID int64) (int, error) {
	var codes []string
	if err := s.pool.QueryRow(ctx,
		`SELECT recovery_codes FROM users WHERE id = $1 AND NOT is_deleted`, userID).Scan(&codes); err != nil {
		if err == pgx.ErrNoRows {
			return 0, nil
		}
		return 0, err
	}
	return len(codes), nil
}

// LoginAudit 是一条登录审计记录。
type LoginAudit struct {
	ID            int64     `json:"id"`
	UserID        int64     `json:"user_id"`
	IP            string    `json:"ip"`
	UserAgent     string    `json:"user_agent"`
	Success       bool      `json:"success"`
	FailureReason string    `json:"failure_reason"`
	CreatedAt     time.Time `json:"created_at"`
	Location      string    `json:"location"`
}

// RecordLoginAudit 记录一次登录尝试(userID 在失败且未知用户时可为 nil)。
func (s *Store) RecordLoginAudit(ctx context.Context, userID *int64, ip, ua string, success bool, reason string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO login_audit (user_id, ip, user_agent, success, failure_reason)
		VALUES ($1, $2, $3, $4, $5)`, userID, ip, ua, success, reason)
	return err
}

// ListLoginAudit 分页返回用户的登录记录(按时间倒序)。
// 注:login_audit 为追加型审计表,只入不删,不做 is_deleted 过滤(AGENTS.md §3.1 豁免)。
func (s *Store) ListLoginAudit(ctx context.Context, userID int64, page, size int) ([]LoginAudit, int64, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 50
	}
	var total int64
	if err := s.pool.QueryRow(ctx, `
		SELECT count(*) FROM login_audit WHERE user_id = $1`, userID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, ip, user_agent, success, failure_reason, created_at
		FROM login_audit WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3`, userID, size, (page-1)*size)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := []LoginAudit{} // 空结果返回空数组而非 null
	for rows.Next() {
		var a LoginAudit
		if err := rows.Scan(&a.ID, &a.UserID, &a.IP, &a.UserAgent, &a.Success, &a.FailureReason, &a.CreatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, a)
	}
	return out, total, rows.Err()
}

// GlobalLoginAudit 是带用户邮箱的全局审计记录(管理端安全审计页用)。
type GlobalLoginAudit struct {
	LoginAudit
	Email string `json:"email"`
}

// ListLoginAuditGlobal 分页返回全部登录审计(按时间倒序,join users 取邮箱)。
// 注:login_audit 为追加型审计表,豁免 is_deleted 过滤,同 ListLoginAudit。
func (s *Store) ListLoginAuditGlobal(ctx context.Context, page, size int) ([]GlobalLoginAudit, int64, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 50
	}
	var total int64
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM login_audit`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT a.id, a.user_id, a.ip, a.user_agent, a.success, a.failure_reason, a.created_at,
		       COALESCE(u.local_part || '@' || d.name, '')
		FROM login_audit a
		LEFT JOIN users u ON u.id = a.user_id AND NOT u.is_deleted
		LEFT JOIN domains d ON d.id = u.domain_id AND NOT d.is_deleted
		ORDER BY a.created_at DESC
		LIMIT $1 OFFSET $2`, size, (page-1)*size)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := []GlobalLoginAudit{} // 空结果返回空数组而非 null
	for rows.Next() {
		var a GlobalLoginAudit
		// user_id 对未知用户失败登录为 NULL,用可空类型扫描后转 0
		var userID sql.NullInt64
		if err := rows.Scan(&a.ID, &userID, &a.IP, &a.UserAgent, &a.Success, &a.FailureReason, &a.CreatedAt, &a.Email); err != nil {
			return nil, 0, err
		}
		a.UserID = userID.Int64
		out = append(out, a)
	}
	return out, total, rows.Err()
}

// IPFailStat 是单个 IP 的失败登录聚合(管理端安全审计页用)。
type IPFailStat struct {
	IP       string    `json:"ip"`
	Failures int64     `json:"failures"`
	Accounts int64     `json:"accounts"` // 命中的不同账号数(未知用户按 0 计)
	LastAt   time.Time `json:"last_at"`
}

// CountLoginFailuresByIP 按 IP 聚合 since 以来的失败登录,按次数倒序取前 N。
// 注:login_audit 为追加型审计表,豁免 is_deleted 过滤,同 ListLoginAudit。
func (s *Store) CountLoginFailuresByIP(ctx context.Context, since time.Time, limit int) ([]IPFailStat, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, `
		SELECT ip, count(*)::bigint, count(DISTINCT user_id)::bigint, max(created_at)
		FROM login_audit
		WHERE NOT success AND ip <> '' AND created_at > $1
		GROUP BY ip ORDER BY count(*) DESC, max(created_at) DESC
		LIMIT $2`, since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []IPFailStat{} // 空结果返回空数组而非 null
	for rows.Next() {
		var st IPFailStat
		if err := rows.Scan(&st.IP, &st.Failures, &st.Accounts, &st.LastAt); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// CountRecentLoginFailures 统计 since 以来某账号的登录失败次数(异常登录检测用)。
// 注:login_audit 为追加型审计表,豁免 is_deleted 过滤,同 ListLoginAudit。
func (s *Store) CountRecentLoginFailures(ctx context.Context, userID int64, since time.Time) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT count(*) FROM login_audit
		WHERE user_id = $1 AND NOT success AND created_at > $2`,
		userID, since).Scan(&n)
	return n, err
}

// CreatePasswordResetToken 保存密码重置令牌哈希(不存明文)。
func (s *Store) CreatePasswordResetToken(ctx context.Context, tokenHash string, userID int64, expiresAt time.Time) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO password_reset_tokens (token_hash, user_id, expires_at)
		VALUES ($1, $2, $3)`, tokenHash, userID, expiresAt)
	return err
}

// ConsumePasswordResetToken 校验并消费重置令牌:未使用且未过期时返回 userID 并标记已用。
// 注:令牌为追加型记录,生命周期由 used_at/expires_at 驱动,不做 is_deleted 过滤(AGENTS.md §3.1 豁免)。
func (s *Store) ConsumePasswordResetToken(ctx context.Context, tokenHash string) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	var userID int64
	err = tx.QueryRow(ctx, `
		SELECT user_id FROM password_reset_tokens
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
		FOR UPDATE`, tokenHash).Scan(&userID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return 0, ErrNotFound
		}
		return 0, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE password_reset_tokens SET used_at = now(), updated_by = 0, updated_at = now() WHERE token_hash = $1`, tokenHash); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return userID, nil
}
