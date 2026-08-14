// JWT(HS256)自研实现:签发、校验、刷新。
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"
)

// 令牌有效期:访问令牌 2 小时,刷新令牌 30 天,2FA 预令牌 5 分钟。
const (
	AccessTTL  = 2 * time.Hour
	RefreshTTL = 30 * 24 * time.Hour
	TwoFA_TTL  = 5 * time.Minute
)

// ErrInvalidToken 表示令牌无效或已过期。
var ErrInvalidToken = errors.New("令牌无效或已过期")

// Claims 是 JWT 载荷。
type Claims struct {
	UserID    int64  `json:"uid"`
	Email     string `json:"email"`
	IsAdmin   bool   `json:"admin,omitempty"`
	TokenType string `json:"typ"`           // access / refresh
	ExpiresAt int64  `json:"exp"`           // Unix 秒
	JTI       string `json:"jti,omitempty"` // 随机令牌 ID(区分会话/防重放)
}

// Issuer 负责令牌签发与校验。
// 访问令牌与刷新令牌使用独立签名密钥:任一密钥泄露不影响另一类令牌,
// 且 access 令牌无法被当作 refresh 令牌验签通过。
type Issuer struct {
	secret        []byte // 访问令牌 / 2FA 预令牌签名密钥
	refreshSecret []byte // 刷新令牌签名密钥
}

// NewIssuer 创建令牌签发器。refreshSecret 为空时回退使用访问密钥(兼容旧配置),
// 并发出启动告警:生产环境应配置独立刷新密钥,否则访问令牌密钥泄露即等价于刷新令牌密钥泄露。
func NewIssuer(accessSecret, refreshSecret string) *Issuer {
	if refreshSecret == "" {
		slog.Warn("refresh_secret 未配置,刷新令牌回退使用访问令牌密钥;生产环境应配置独立密钥")
		refreshSecret = accessSecret
	}
	return &Issuer{secret: []byte(accessSecret), refreshSecret: []byte(refreshSecret)}
}

// Sign 签发指定类型令牌。
func (i *Issuer) Sign(c Claims) (string, error) {
	c.ExpiresAt = time.Now().Add(ttlFor(c.TokenType)).Unix()
	// 每次签发携带随机 jti:同一用户同时段多次登录生成不同刷新令牌,
	// 避免会话登记唯一键冲突,并支持按会话撤销。
	if c.JTI == "" {
		jti, err := randomJTI()
		if err != nil {
			return "", err
		}
		c.JTI = jti
	}
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payload, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	seg := header + "." + base64.RawURLEncoding.EncodeToString(payload)
	sig := i.signWith(i.keyFor(c.TokenType), seg)
	return seg + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// randomJTI 生成 16 字节随机令牌 ID(hex);失败时返回错误,由调用方终止签发
// (不降级为可预测的时间戳,防 JTI 被猜测)。
func randomJTI() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// IssuePair 签发访问令牌 + 刷新令牌。
func (i *Issuer) IssuePair(userID int64, email string, isAdmin bool) (access, refresh string, err error) {
	jti, err := randomJTI()
	if err != nil {
		return "", "", err
	}
	access, err = i.Sign(Claims{UserID: userID, Email: email, IsAdmin: isAdmin, TokenType: "access", JTI: jti})
	if err != nil {
		return "", "", err
	}
	refresh, err = i.Sign(Claims{UserID: userID, Email: email, IsAdmin: isAdmin, TokenType: "refresh", JTI: jti})
	return access, refresh, err
}

// Issue2FA 签发短期 2FA 预令牌(密码已通过、待校验动态码)。
func (i *Issuer) Issue2FA(userID int64, email string) (string, error) {
	return i.Sign(Claims{UserID: userID, Email: email, TokenType: Token2FA})
}

// Verify 校验令牌并返回载荷。
// 按载荷中的 TokenType 选择对应密钥验签:refresh 用独立密钥,
// access/2FA 用访问密钥;未知类型依次尝试全部密钥(兼容历史令牌)。
// 载荷在验签通过前不返回,TokenType 篡改只会导致验签失败。
func (i *Issuer) Verify(token string) (*Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, ErrInvalidToken
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, ErrInvalidToken
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, ErrInvalidToken
	}
	var c Claims
	if err := json.Unmarshal(payload, &c); err != nil {
		return nil, ErrInvalidToken
	}
	seg := parts[0] + "." + parts[1]
	keys := [][]byte{i.secret}
	if c.TokenType == TokenRefresh {
		keys = [][]byte{i.refreshSecret}
	} else if c.TokenType != TokenAccess && c.TokenType != Token2FA {
		keys = [][]byte{i.secret, i.refreshSecret}
	}
	valid := false
	for _, k := range keys {
		if hmac.Equal(i.signWith(k, seg), sig) {
			valid = true
			break
		}
	}
	if !valid || c.ExpiresAt < time.Now().Unix() {
		return nil, ErrInvalidToken
	}
	return &c, nil
}

// RefreshPair 用刷新令牌换取新的访问令牌 + 新的刷新令牌(轮换):
// 每次刷新都签发新 refresh,旧令牌立即失效(配合会话表哈希替换),
// 泄露的旧令牌无法长期重放。
func (i *Issuer) RefreshPair(refresh string) (access, newRefresh string, err error) {
	c, err := i.Verify(refresh)
	if err != nil {
		return "", "", ErrInvalidToken
	}
	if c.TokenType != "refresh" {
		return "", "", ErrInvalidToken
	}
	jti, err := randomJTI()
	if err != nil {
		return "", "", err
	}
	access, err = i.Sign(Claims{UserID: c.UserID, Email: c.Email, IsAdmin: c.IsAdmin, TokenType: "access", JTI: jti})
	if err != nil {
		return "", "", err
	}
	newRefresh, err = i.Sign(Claims{UserID: c.UserID, Email: c.Email, IsAdmin: c.IsAdmin, TokenType: "refresh", JTI: jti})
	return access, newRefresh, err
}

// keyFor 返回指定令牌类型对应的签名密钥。
func (i *Issuer) keyFor(tokenType string) []byte {
	if tokenType == TokenRefresh {
		return i.refreshSecret
	}
	return i.secret
}

func (i *Issuer) signWith(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	_, _ = h.Write([]byte(data))
	return h.Sum(nil)
}

func ttlFor(tokenType string) time.Duration {
	switch tokenType {
	case "refresh":
		return RefreshTTL
	case Token2FA:
		return TwoFA_TTL
	}
	return AccessTTL
}

// TokenType 常量,便于调用方判断。
const (
	TokenAccess  = "access"
	TokenRefresh = "refresh"
	Token2FA     = "2fa"
)

// 校验令牌类型辅助。
func IsAccessToken(c *Claims) bool { return c != nil && c.TokenType == TokenAccess }
func Is2FAToken(c *Claims) bool    { return c != nil && c.TokenType == Token2FA }
