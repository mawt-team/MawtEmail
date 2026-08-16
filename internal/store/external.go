package store

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"time"

	"github.com/jackc/pgx/v5"
)

// ExternalAccount 是外部邮箱代收账号(密码以 AES-GCM 密文存储)。
// LocalUserID>0 表示同域本地关联(provider 固定为 local),拉取直接读取该用户 Maildir。
type ExternalAccount struct {
	ID          int64      `json:"id"`
	UserID      int64      `json:"-"`
	Provider    string     `json:"provider"` // pop3 / imap / local
	Host        string     `json:"host"`
	Port        int        `json:"port"`
	UseTLS      bool       `json:"use_tls"`
	Username    string     `json:"username"`
	PasswordEnc string     `json:"-"`
	Enabled     bool       `json:"enabled"`
	Folder      string     `json:"folder"`
	LocalUserID int64      `json:"local_user_id,omitempty"` // 同域本地关联目标用户 ID(0=外部代收)
	LastFetchAt *time.Time `json:"last_fetch_at,omitempty"`
	LastError   string     `json:"last_error,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

// encryptionKey 从服务端 JWT secret 派生 AES 密钥(不落库)。
func encryptionKey(secret string) []byte {
	h := sha256.Sum256([]byte(secret))
	return h[:]
}

// EncryptPassword 用 AES-GCM 加密密码(密钥派生自 JWT secret),返回 base64 密文。
func EncryptPassword(secret, plain string) (string, error) {
	block, err := aes.NewCipher(encryptionKey(secret))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(plain), nil)), nil
}

// DecryptPassword 解密外部账号密码。
func DecryptPassword(secret, enc string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(encryptionKey(secret))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(data) < gcm.NonceSize() {
		return "", errors.New("密文过短")
	}
	nonce, ciphertext := data[:gcm.NonceSize()], data[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// ListExternalAccounts 返回用户的外部邮箱账号(不含密码密文敏感信息由 api 层过滤)。
func (s *Store) ListExternalAccounts(ctx context.Context, userID int64) ([]ExternalAccount, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, provider, host, port, use_tls, username, password_enc,
		       enabled, folder, COALESCE(local_user_id, 0), last_fetch_at, last_error, created_at
		FROM external_accounts WHERE user_id = $1 AND NOT is_deleted ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []ExternalAccount{}
	for rows.Next() {
		var a ExternalAccount
		if err := rows.Scan(&a.ID, &a.UserID, &a.Provider, &a.Host, &a.Port, &a.UseTLS,
			&a.Username, &a.PasswordEnc, &a.Enabled, &a.Folder, &a.LocalUserID, &a.LastFetchAt, &a.LastError, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// CreateExternalAccount 添加外部邮箱账号。actor 为操作人。
func (s *Store) CreateExternalAccount(ctx context.Context, actor int64, a *ExternalAccount) (*ExternalAccount, error) {
	err := s.pool.QueryRow(ctx, `
		INSERT INTO external_accounts (user_id, provider, host, port, use_tls, username, password_enc,
		                               enabled, folder, local_user_id, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10, 0), $11, $11)
		RETURNING id, user_id, provider, host, port, use_tls, username, password_enc,
		          enabled, folder, COALESCE(local_user_id, 0), last_fetch_at, last_error, created_at`,
		a.UserID, a.Provider, a.Host, a.Port, a.UseTLS, a.Username, a.PasswordEnc,
		a.Enabled, a.Folder, a.LocalUserID, actor).
		Scan(&a.ID, &a.UserID, &a.Provider, &a.Host, &a.Port, &a.UseTLS,
			&a.Username, &a.PasswordEnc, &a.Enabled, &a.Folder, &a.LocalUserID, &a.LastFetchAt, &a.LastError, &a.CreatedAt)
	if err != nil {
		return nil, translateErr(err)
	}
	return a, nil
}

// UpdateExternalAccount 更新外部账号(密码为空串时保持原密码)。actor 为操作人。
func (s *Store) UpdateExternalAccount(ctx context.Context, actor, userID, id int64, a *ExternalAccount) error {
	args := []any{id, userID, a.Provider, a.Host, a.Port, a.UseTLS, a.Username, a.Enabled, a.Folder, actor}
	sets := `provider = $3, host = $4, port = $5, use_tls = $6, username = $7,
	         enabled = $8, folder = $9, updated_by = $10, updated_at = now()`
	if a.PasswordEnc != "" {
		args = append(args, a.PasswordEnc)
		sets += `, password_enc = $` + itoa(len(args))
	}
	if a.LocalUserID > 0 {
		args = append(args, a.LocalUserID)
		sets += `, local_user_id = $` + itoa(len(args))
	}
	res, err := s.pool.Exec(ctx, `
		UPDATE external_accounts SET `+sets+`
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, args...)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteExternalAccount 软删除外部账号。actor 为操作人。
func (s *Store) DeleteExternalAccount(ctx context.Context, actor, userID, id int64) error {
	res, err := s.pool.Exec(ctx, `
		UPDATE external_accounts SET is_deleted = TRUE, deleted_by = $3, deleted_at = now(),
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

// ListExternalAccountsForFetch 返回全部启用代收的外部账号(轮询任务用,含域信息)。
func (s *Store) ListExternalAccountsForFetch(ctx context.Context) ([]ExternalAccount, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, provider, host, port, use_tls, username, password_enc,
		       enabled, folder, COALESCE(local_user_id, 0), last_fetch_at, last_error, created_at
		FROM external_accounts
		WHERE enabled AND NOT is_deleted ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []ExternalAccount{}
	for rows.Next() {
		var a ExternalAccount
		if err := rows.Scan(&a.ID, &a.UserID, &a.Provider, &a.Host, &a.Port, &a.UseTLS,
			&a.Username, &a.PasswordEnc, &a.Enabled, &a.Folder, &a.LocalUserID, &a.LastFetchAt, &a.LastError, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// MarkExternalFetched 更新拉取时间与错误(轮询任务用)。actor 为操作人(0=系统)。
func (s *Store) MarkExternalFetched(ctx context.Context, actor, id int64, errMsg string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE external_accounts SET last_fetch_at = now(), last_error = $2,
		 updated_by = $3, updated_at = now()
		WHERE id = $1 AND NOT is_deleted`, id, errMsg, actor)
	return err
}

// ExternalMailStat 是单个外部账号的邮件统计。
type ExternalMailStat struct {
	ID      int64 `json:"id"`
	Unread  int64 `json:"unread"`
	Total   int64 `json:"total"`
	Starred int64 `json:"starred"`
	Sent    int64 `json:"sent"`
	Drafts  int64 `json:"drafts"`
	Recent  int64 `json:"recent"` // 近 7 天非 trash/drafts(最近查看视图计数)
}

// ExternalMailStats 返回每外部账号的未读/总数/星标/已发送/草稿/最近查看(多账户侧栏角标与快捷视图子行)。
func (s *Store) ExternalMailStats(ctx context.Context, userID int64) ([]ExternalMailStat, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT external_account_id,
		       count(*) FILTER (WHERE NOT is_read),
		       count(*),
		       count(*) FILTER (WHERE starred),
		       count(*) FILTER (WHERE folder = 'sent'),
		       count(*) FILTER (WHERE folder = 'drafts'),
		       count(*) FILTER (WHERE date >= now() - interval '7 days' AND folder NOT IN ('trash', 'drafts'))
		FROM mail_messages
		WHERE user_id = $1 AND external_account_id IS NOT NULL AND NOT is_deleted
		GROUP BY external_account_id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ExternalMailStat{}
	for rows.Next() {
		var st ExternalMailStat
		if err := rows.Scan(&st.ID, &st.Unread, &st.Total, &st.Starred, &st.Sent, &st.Drafts, &st.Recent); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// GetExternalAccount 按 ID 查询外部账号,校验归属。
func (s *Store) GetExternalAccount(ctx context.Context, userID, id int64) (*ExternalAccount, error) {
	var a ExternalAccount
	err := s.pool.QueryRow(ctx, `
		SELECT id, user_id, provider, host, port, use_tls, username, password_enc,
		       enabled, folder, COALESCE(local_user_id, 0), last_fetch_at, last_error, created_at
		FROM external_accounts WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, id, userID).
		Scan(&a.ID, &a.UserID, &a.Provider, &a.Host, &a.Port, &a.UseTLS,
			&a.Username, &a.PasswordEnc, &a.Enabled, &a.Folder, &a.LocalUserID, &a.LastFetchAt, &a.LastError, &a.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
