// Package auth 的 TOTP 部分:基于 RFC 6238 的一次性密码(标准库实现),
// 用于登录双因素认证。密钥以 base32 存储,兼容 Google Authenticator 等 App。
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" // #nosec G505 -- RFC 6238 interoperability requires HMAC-SHA1.
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"hash"
	"net/url"
	"time"
)

// totpPeriod 是 TOTP 时间步长(秒)。
const totpPeriod = 30

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// GenerateTOTPSecret 生成 20 字节随机密钥的 base32 表示。
func GenerateTOTPSecret() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("生成 TOTP 密钥: %w", err)
	}
	return b32.EncodeToString(b), nil
}

// totpCode 计算密钥在 t 时刻的 6 位动态码。
func totpCodeWithHash(secret string, t time.Time, newHash func() hash.Hash) (string, error) {
	key, err := b32.DecodeString(secret)
	if err != nil {
		return "", fmt.Errorf("TOTP 密钥非法: %w", err)
	}
	counter := uint64(t.Unix()) / totpPeriod
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, counter)

	mac := hmac.New(newHash, key)
	mac.Write(buf)
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	code := (uint32(sum[offset])&0x7f)<<24 |
		uint32(sum[offset+1])<<16 |
		uint32(sum[offset+2])<<8 |
		uint32(sum[offset+3])
	return fmt.Sprintf("%06d", code%1000000), nil
}

func totpCode(secret string, t time.Time) (string, error) {
	return totpCodeWithHash(secret, t, sha1.New)
}

// VerifyTOTP 校验动态码,允许 ±1 个时间步的时钟偏差。
func VerifyTOTP(secret, code string) bool {
	now := time.Now()
	// 新绑定使用兼容性最好的 SHA-1;同时接受旧版本生成的 SHA-256 配置。
	for _, algorithm := range []func() hash.Hash{sha1.New, sha256.New} {
		for _, delta := range []int64{0, -1, 1} {
			want, err := totpCodeWithHash(secret, now.Add(time.Duration(delta)*totpPeriod*time.Second), algorithm)
			if err != nil {
				continue
			}
			if subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
				return true
			}
		}
	}
	return false
}

// TOTPUri 生成 otpauth:// 配置链接,供认证器 App 扫码/手动添加。
func TOTPUri(secret, account, issuer string) string {
	if issuer == "" {
		issuer = "MawtEmail"
	}
	return fmt.Sprintf("otpauth://totp/%s:%s?secret=%s&issuer=%s&algorithm=SHA1&digits=6&period=%d",
		url.PathEscape(issuer), url.PathEscape(account), secret, url.QueryEscape(issuer), totpPeriod)
}
