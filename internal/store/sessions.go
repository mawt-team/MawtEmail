package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// sessionColumns 是 user_sessions 查询的公共列列表。
const sessionColumns = `id, user_id, ip, user_agent, device_id, device_name, client_type, client_name, os_name, location, created_at, last_seen_at, revoked_at`

// UserSession 是已登录会话记录(刷新令牌哈希落库,支持设备列表/远程登出)。
type UserSession struct {
	ID         int64      `json:"id"`
	UserID     int64      `json:"-"`
	IP         string     `json:"ip"`
	UserAgent  string     `json:"user_agent"`
	DeviceID   string     `json:"-"` // 前端设备指纹(不返回前端)
	DeviceName string     `json:"device_name"`
	ClientType string     `json:"client_type"`
	ClientName string     `json:"client_name"`
	OSName     string     `json:"os_name"`
	Location   string     `json:"location"`
	CreatedAt  time.Time  `json:"created_at"`
	LastSeenAt time.Time  `json:"last_seen_at"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	IsCurrent  bool       `json:"is_current,omitempty"` // 是否为当前请求会话(前端高亮)
}

// HashToken 计算刷新令牌的 SHA-256 哈希(不存明文)。
func HashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// DeviceInfo 携带设备解析信息,由 API 层(ua.Parse + geoip.Lookup)填充后传入。
type DeviceInfo struct {
	DeviceID   string // 前端生成的设备 UUID(Web 端);非 Web 端为空
	DeviceName string // 自动生成的设备名,如 "Chrome on Windows"
	ClientType string // "web" / "desktop" / "mobile" / "tablet"
	ClientName string // 浏览器名,如 "Chrome 131"
	OSName     string // 操作系统,如 "Windows 11"
	Location   string // 地理位置,如 "中国, 江苏, 无锡"
}

// CreateSession 登记一条登录会话(刷新令牌签发时调用)。
// deviceID 非空时按 (user_id, device_id) 去重;为空时回退到 (user_id, ip, user_agent)。
// 同设备复用已有行,只更新令牌哈希与解析字段;新设备才 INSERT,maxDevices > 0 时若超限则批量撤销最旧会话。
// 返回值: 会话 + 被驱逐的旧设备数(0=未驱逐)。
func (s *Store) CreateSession(ctx context.Context, userID int64, tokenHash, accessJTIHash string, dev DeviceInfo, ip, ua string, maxDevices int) (*UserSession, int, error) {
	// 1) 查找同设备的已有活跃会话
	var existing UserSession
	var err error
	if dev.DeviceID != "" {
		// Web 端:按 device_id 精确匹配(换网络/IP 仍是同一台设备)
		err = s.pool.QueryRow(ctx,
			fmt.Sprintf(`SELECT %s FROM user_sessions
				WHERE user_id = $1 AND device_id = $2 AND revoked_at IS NULL AND NOT is_deleted
				ORDER BY last_seen_at DESC LIMIT 1`, sessionColumns),
			userID, dev.DeviceID).Scan(scanDest(&existing)...)
	} else {
		// 非 Web 端(IMAP/POP3):按 IP+UA 回退
		err = s.pool.QueryRow(ctx,
			fmt.Sprintf(`SELECT %s FROM user_sessions
				WHERE user_id = $1 AND ip = $2 AND user_agent = $3 AND device_id = '' AND revoked_at IS NULL AND NOT is_deleted
				ORDER BY last_seen_at DESC LIMIT 1`, sessionColumns),
			userID, ip, ua).Scan(scanDest(&existing)...)
	}

	// 非 NoRows 错误(连接/DB 故障)必须返回,不能静默跳过设备数限制
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, err
	}
	if err == nil {
		// 同设备复用:更新令牌哈希、活动时间和解析字段
		_, uErr := s.pool.Exec(ctx, `
			UPDATE user_sessions SET token_hash = $2, access_jti_hash = $10, last_seen_at = now(), updated_at = now(), updated_by = $1,
				ip = $4, device_name = $5, client_type = $6, client_name = $7, os_name = $8, location = $9
			WHERE id = $3`,
			userID, tokenHash, existing.ID, ip, dev.DeviceName, dev.ClientType, dev.ClientName, dev.OSName, dev.Location, accessJTIHash)
		if uErr != nil {
			return nil, 0, uErr
		}
		existing.IP = ip
		existing.LastSeenAt = time.Now()
		existing.DeviceName = dev.DeviceName
		existing.ClientType = dev.ClientType
		existing.ClientName = dev.ClientName
		existing.OSName = dev.OSName
		existing.Location = dev.Location
		return &existing, 0, nil
	}
	// pgx.ErrNoRows 表示真正的新设备,继续往下走

	// 2) 新设备:检查设备上限,超限时批量驱逐最旧会话
	evicted := 0
	if maxDevices > 0 {
		var count int
		if err := s.pool.QueryRow(ctx,
			`SELECT count(*) FROM user_sessions WHERE user_id = $1 AND revoked_at IS NULL AND NOT is_deleted`, userID).Scan(&count); err != nil {
			return nil, 0, err
		}
		if count >= maxDevices {
			evicted = count - maxDevices + 1
			if _, err := s.pool.Exec(ctx,
				`UPDATE user_sessions SET revoked_at = now(), updated_by = 0, updated_at = now()
				 WHERE id IN (
					SELECT id FROM user_sessions
					WHERE user_id = $1 AND revoked_at IS NULL AND NOT is_deleted
					ORDER BY last_seen_at ASC LIMIT $2
				 )`,
				userID, evicted); err != nil {
				return nil, 0, err
			}
		}
	}

	// 3) INSERT 新设备会话
	var sess UserSession
	err = s.pool.QueryRow(ctx,
		fmt.Sprintf(`INSERT INTO user_sessions
			(user_id, token_hash, access_jti_hash, ip, user_agent, device_id, device_name, client_type, client_name, os_name, location, created_by, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $1, $1)
			RETURNING %s`, sessionColumns),
		userID, tokenHash, accessJTIHash, ip, ua, dev.DeviceID, dev.DeviceName, dev.ClientType, dev.ClientName, dev.OSName, dev.Location).
		Scan(scanDest(&sess)...)
	if err != nil {
		return nil, 0, err
	}
	return &sess, evicted, nil
}

// scanDest 返回 scanSession 所需的 dest 切片,避免每个调用点重复写 13 个 &。
func scanDest(s *UserSession) []any {
	return []any{&s.ID, &s.UserID, &s.IP, &s.UserAgent,
		&s.DeviceID, &s.DeviceName, &s.ClientType, &s.ClientName,
		&s.OSName, &s.Location, &s.CreatedAt, &s.LastSeenAt, &s.RevokedAt}
}

// SessionValid 校验刷新令牌是否有效(存在且未撤销未软删)。
func (s *Store) SessionValid(ctx context.Context, tokenHash string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM user_sessions
		 WHERE token_hash = $1 AND revoked_at IS NULL AND NOT is_deleted)`, tokenHash).Scan(&ok)
	return ok, err
}

// TouchSession 更新会话最近活动时间(刷新成功时调用,幂等;系统操作,操作人 0)。
func (s *Store) TouchSession(ctx context.Context, tokenHash string) {
	_, _ = s.pool.Exec(ctx, `
		UPDATE user_sessions SET last_seen_at = now(), updated_by = 0, updated_at = now()
		WHERE token_hash = $1 AND NOT is_deleted`, tokenHash)
}

// RotateSessionToken 刷新令牌轮换:用新令牌哈希替换旧哈希(旧令牌立即失效)。
// 返回是否命中一个活跃会话(未命中表示会话已撤销,调用方应拒绝刷新)。
func (s *Store) RotateSessionToken(ctx context.Context, oldHash, newHash, accessJTIHash string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE user_sessions SET token_hash = $2, access_jti_hash = $3, last_seen_at = now(), updated_at = now()
		WHERE token_hash = $1 AND revoked_at IS NULL AND NOT is_deleted`, oldHash, newHash, accessJTIHash)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// AccessSessionValid validates an access token against an active session and active user.
func (s *Store) AccessSessionValid(ctx context.Context, userID int64, accessJTIHash string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM user_sessions sess
			JOIN users u ON u.id = sess.user_id
			WHERE sess.user_id = $1 AND sess.access_jti_hash = $2
			  AND sess.revoked_at IS NULL AND NOT sess.is_deleted
			  AND u.is_active AND NOT u.is_deleted
		)`, userID, accessJTIHash).Scan(&ok)
	return ok, err
}

// ListSessions 列出用户的活跃会话(不含已撤销)。
func (s *Store) ListSessions(ctx context.Context, userID int64) ([]UserSession, error) {
	rows, err := s.pool.Query(ctx,
		fmt.Sprintf(`SELECT %s FROM user_sessions
			WHERE user_id = $1 AND revoked_at IS NULL AND NOT is_deleted
			ORDER BY last_seen_at DESC`, sessionColumns), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []UserSession{}
	for rows.Next() {
		var sess UserSession
		if err := rows.Scan(scanDest(&sess)...); err != nil {
			return nil, err
		}
		out = append(out, sess)
	}
	return out, rows.Err()
}

// FindSessionByHash 按令牌哈希查询会话(返回完整信息供 is_current 标记)。
func (s *Store) FindSessionByHash(ctx context.Context, tokenHash string) (*UserSession, error) {
	var sess UserSession
	err := s.pool.QueryRow(ctx,
		fmt.Sprintf(`SELECT %s FROM user_sessions
			WHERE token_hash = $1 AND NOT is_deleted`, sessionColumns), tokenHash).
		Scan(scanDest(&sess)...)
	if err == pgx.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &sess, nil
}

// HasTrustedIP 检查用户在指定天数内是否有来自同 IP 的活跃会话(new_device MFA 策略用)。
// 返回 true 表示该 IP 是已信任设备,不需要 2FA 挑战。
func (s *Store) HasTrustedIP(ctx context.Context, userID int64, ip string, trustDays int) (bool, error) {
	if trustDays <= 0 {
		return false, nil
	}
	var exists bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM user_sessions
		 WHERE user_id = $1 AND ip = $2 AND revoked_at IS NULL AND NOT is_deleted
		   AND last_seen_at >= now() - ($3 || ' days')::interval)`,
		userID, ip, trustDays).Scan(&exists)
	return exists, err
}

// RevokeAllSessions 撤销用户全部活跃会话(改密/重置密码后调用,保证旧令牌立即失效)。
// 返回被撤销的会话数。
func (s *Store) RevokeAllSessions(ctx context.Context, actor, userID int64) (int64, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE user_sessions SET revoked_at = now(), updated_by = $2, updated_at = now()
		WHERE user_id = $1 AND revoked_at IS NULL AND NOT is_deleted`, userID, actor)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// RevokeSession 撤销一条会话(远程登出)。actor 为操作人;仅本人会话可撤。
func (s *Store) RevokeSession(ctx context.Context, actor, userID, id int64) error {
	res, err := s.pool.Exec(ctx, `
		UPDATE user_sessions SET revoked_at = now(), updated_by = $3, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL AND NOT is_deleted`,
		id, userID, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RevokeSessionByAccessJTI 按访问令牌 JTI 哈希撤销当前会话(登出用,幂等)。
func (s *Store) RevokeSessionByAccessJTI(ctx context.Context, userID int64, accessJTIHash string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE user_sessions SET revoked_at = now(), updated_by = $1, updated_at = now()
		WHERE user_id = $1 AND access_jti_hash = $2 AND revoked_at IS NULL AND NOT is_deleted`,
		userID, accessJTIHash)
	return err
}

// CleanupExcessSessions 清理所有超限用户的多余会话(启动时调用一次)。
// 对每个活跃会话数超过 maxDevices 的用户,批量撤销最旧的会话直至恰好等于上限。
func (s *Store) CleanupExcessSessions(ctx context.Context, defaultMaxDevices int) (int64, error) {
	if defaultMaxDevices <= 0 {
		// 全局不限:只清理账户级超限的(通过 JOIN users.max_devices)
		tag, err := s.pool.Exec(ctx, `
			WITH over AS (
				SELECT u.id AS user_id, u.max_devices,
				       COUNT(s.id) AS cnt
				FROM users u
				JOIN user_sessions s ON s.user_id = u.id AND s.revoked_at IS NULL AND NOT s.is_deleted
				WHERE u.max_devices > 0 AND NOT u.is_deleted
				GROUP BY u.id, u.max_devices
				HAVING COUNT(s.id) > u.max_devices
			)
			UPDATE user_sessions SET revoked_at = now(), updated_by = 0, updated_at = now()
			WHERE id IN (
				SELECT s.id
				FROM user_sessions s
				JOIN over o ON s.user_id = o.user_id
				WHERE s.revoked_at IS NULL AND NOT s.is_deleted
				  AND s.id IN (
					SELECT inner_s.id
					FROM user_sessions inner_s
					WHERE inner_s.user_id = o.user_id AND inner_s.revoked_at IS NULL AND NOT inner_s.is_deleted
					ORDER BY inner_s.last_seen_at ASC
					LIMIT (o.cnt - o.max_devices)
				  )
			)`,
		)
		if err != nil {
			return 0, err
		}
		return tag.RowsAffected(), nil
	}
	// 全局有限:同时考虑全局默认和账户级(取较小值)
	tag, err := s.pool.Exec(ctx, `
		WITH effective AS (
			SELECT u.id AS user_id,
			       CASE WHEN u.max_devices > 0 AND u.max_devices < $1
			            THEN u.max_devices ELSE $1 END AS max_dev
			FROM users u WHERE NOT u.is_deleted
		),
		over AS (
			SELECT e.user_id, e.max_dev,
			       COUNT(s.id) AS cnt
			FROM effective e
			JOIN user_sessions s ON s.user_id = e.user_id AND s.revoked_at IS NULL AND NOT s.is_deleted
			GROUP BY e.user_id, e.max_dev
			HAVING COUNT(s.id) > e.max_dev
		)
		UPDATE user_sessions SET revoked_at = now(), updated_by = 0, updated_at = now()
		WHERE id IN (
			SELECT s.id
			FROM user_sessions s
			JOIN over o ON s.user_id = o.user_id
			WHERE s.revoked_at IS NULL AND NOT s.is_deleted
			  AND s.id IN (
				SELECT inner_s.id
				FROM user_sessions inner_s
				WHERE inner_s.user_id = o.user_id AND inner_s.revoked_at IS NULL AND NOT inner_s.is_deleted
				ORDER BY inner_s.last_seen_at ASC
				LIMIT (o.cnt - o.max_dev)
			  )
		)`,
		defaultMaxDevices,
	)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
