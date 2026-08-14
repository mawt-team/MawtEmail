package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/mawtemail/mawtemail/internal/domain"
)

// ---------------------------------------------------------------------------
// 系统设置(键值 JSONB)
// ---------------------------------------------------------------------------

// GetSetting 读取系统设置值;不存在返回 nil,false。
func (s *Store) GetSetting(ctx context.Context, key string) (json.RawMessage, bool, error) {
	var val json.RawMessage
	err := s.pool.QueryRow(ctx, `
		SELECT value FROM system_settings
		WHERE key = $1 AND NOT is_deleted`, key).Scan(&val)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, false, nil
		}
		return nil, false, err
	}
	return val, true, nil
}

// PutSetting 写入(覆盖)系统设置,留痕 updated_by/updated_at。
func (s *Store) PutSetting(ctx context.Context, actor int64, key string, value json.RawMessage) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO system_settings (key, value, created_by, updated_by)
		VALUES ($1, $2, $3, $3)
		ON CONFLICT (key) DO UPDATE
			SET value = EXCLUDED.value,
			    updated_by = $3,
			    updated_at = now(),
			    is_deleted = FALSE,
			    deleted_by = 0,
			    deleted_at = NULL`, key, value, actor)
	return err
}

// ---------------------------------------------------------------------------
// 通知邮件模板(事件×语言)
// ---------------------------------------------------------------------------

// GetNotifyTemplate 读取自定义通知模板;未自定义时返回 nil。
func (s *Store) GetNotifyTemplate(ctx context.Context, event, language string) (*domain.NotifyTemplate, error) {
	t := &domain.NotifyTemplate{}
	err := s.pool.QueryRow(ctx, `
		SELECT event, language, subject, html FROM email_templates
		WHERE event = $1 AND language = $2 AND NOT is_deleted`, event, language).
		Scan(&t.Event, &t.Language, &t.Subject, &t.HTML)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return t, nil
}

// UpsertNotifyTemplate 保存自定义通知模板(存在则更新,软删过的复活)。
// 部分索引唯一约束下 ON CONFLICT (event, language) 不可用,改两步写。
func (s *Store) UpsertNotifyTemplate(ctx context.Context, actor int64, t *domain.NotifyTemplate) error {
	existing, err := s.GetNotifyTemplate(ctx, t.Event, t.Language)
	if err != nil {
		return err
	}
	if existing != nil {
		_, err = s.pool.Exec(ctx, `
			UPDATE email_templates
			SET subject = $3, html = $4, updated_by = $5, updated_at = now()
			WHERE event = $1 AND language = $2 AND NOT is_deleted`,
			t.Event, t.Language, t.Subject, t.HTML, actor)
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO email_templates (event, language, subject, html, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $5)
		ON CONFLICT DO NOTHING`, t.Event, t.Language, t.Subject, t.HTML, actor)
	return err
}

// RestoreNotifyTemplate 恢复官方模板:软删自定义记录。
func (s *Store) RestoreNotifyTemplate(ctx context.Context, actor int64, event, language string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE email_templates
		SET is_deleted = TRUE, deleted_by = $3, deleted_at = now(), updated_by = $3, updated_at = now()
		WHERE event = $1 AND language = $2 AND NOT is_deleted`, event, language, actor)
	return err
}

// ---------------------------------------------------------------------------
// 邮箱验证码(注册 / 登录,按 purpose 区分;哈希存储,一次性消费)
// ---------------------------------------------------------------------------

// VerifyCodeHash 计算验证码的 SHA-256 哈希(不存明文)。
func VerifyCodeHash(code string) string {
	h := sha256.Sum256([]byte(code))
	return hex.EncodeToString(h[:])
}

// VerifyCodePurpose 验证码用途(与 email_verify_codes.purpose 对应)。
type VerifyCodePurpose string

const (
	VerifyCodeRegister VerifyCodePurpose = "register" // 注册邮箱验证
	VerifyCodeLogin    VerifyCodePurpose = "login"    // 登录邮箱验证码
)

// CreateVerifyCode 保存验证码哈希(按用途,默认 10 分钟有效)。
func (s *Store) CreateVerifyCode(ctx context.Context, email, code string, purpose VerifyCodePurpose, ttl time.Duration) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO email_verify_codes (email, code_hash, purpose, expires_at)
		VALUES ($1, $2, $3, $4)`, email, VerifyCodeHash(code), string(purpose), time.Now().Add(ttl))
	return err
}

// ConsumeVerifyCode 校验并消费验证码(一次性,未使用且未过期;按用途)。
func (s *Store) ConsumeVerifyCode(ctx context.Context, email, code string, purpose VerifyCodePurpose) (bool, error) {
	hash := VerifyCodeHash(code)
	tag, err := s.pool.Exec(ctx, `
		UPDATE email_verify_codes SET used_at = now(), updated_by = 0, updated_at = now()
		WHERE email = $1 AND code_hash = $2 AND purpose = $3
		  AND used_at IS NULL AND expires_at > now()`, email, hash, string(purpose))
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}
