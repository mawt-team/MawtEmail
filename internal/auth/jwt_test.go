package auth

import "testing"

const (
	testAccessKey  = "access-secret-0123456789abcdef0123456789abcdef"
	testRefreshKey = "refresh-secret-0123456789abcdef0123456789abcdef"
)

// TestIssuePairSeparateKeys 验证访问/刷新令牌用各自密钥签名,
// 持有正确密钥的签发器可互相校验,密钥错配则拒绝。
func TestIssuePairSeparateKeys(t *testing.T) {
	i := NewIssuer(testAccessKey, testRefreshKey)
	access, refresh, err := i.IssuePair(7, "user@example.com", false)
	if err != nil {
		t.Fatal(err)
	}
	a, err := i.Verify(access)
	if err != nil || a.TokenType != TokenAccess {
		t.Fatalf("access token must verify with access key: %v", err)
	}
	r, err := i.Verify(refresh)
	if err != nil || r.TokenType != TokenRefresh {
		t.Fatalf("refresh token must verify with refresh key: %v", err)
	}
	// 密钥互换后两类令牌均须校验失败(密钥分离生效)
	swapped := NewIssuer(testRefreshKey, testAccessKey)
	if _, err := swapped.Verify(access); err == nil {
		t.Fatal("access token must not verify against a swapped issuer")
	}
	if _, err := swapped.Verify(refresh); err == nil {
		t.Fatal("refresh token must not verify against a swapped issuer")
	}
}

// TestAccessKeyCannotForgeRefresh 访问密钥泄露时不能伪造刷新令牌。
func TestAccessKeyCannotForgeRefresh(t *testing.T) {
	i := NewIssuer(testAccessKey, testRefreshKey)
	// 用访问密钥签一个 TokenType=refresh 的令牌
	forger := &Issuer{secret: []byte(testAccessKey), refreshSecret: []byte(testAccessKey)}
	forged, err := forger.Sign(Claims{UserID: 7, Email: "user@example.com", TokenType: TokenRefresh})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := i.Verify(forged); err == nil {
		t.Fatal("refresh token signed with the access key must be rejected")
	}
	if _, _, err := i.RefreshPair(forged); err == nil {
		t.Fatal("forged refresh token must not rotate into a new pair")
	}
}

// TestRefreshKeyCannotForgeAccess 刷新密钥泄露时不能伪造访问令牌。
func TestRefreshKeyCannotForgeAccess(t *testing.T) {
	i := NewIssuer(testAccessKey, testRefreshKey)
	forger := &Issuer{secret: []byte(testRefreshKey), refreshSecret: []byte(testRefreshKey)}
	forged, err := forger.Sign(Claims{UserID: 7, Email: "user@example.com", TokenType: TokenAccess})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := i.Verify(forged); err == nil {
		t.Fatal("access token signed with the refresh key must be rejected")
	}
}

// TestRefreshPairRejectsAccessToken 访问令牌不能作为刷新令牌使用(类型混淆防护)。
func TestRefreshPairRejectsAccessToken(t *testing.T) {
	i := NewIssuer(testAccessKey, testRefreshKey)
	access, _, err := i.IssuePair(7, "user@example.com", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := i.RefreshPair(access); err == nil {
		t.Fatal("access token must not be accepted for refresh rotation")
	}
}

// TestIssuerFallbackCompat 未配置独立刷新密钥时回退使用访问密钥,
// 旧配置下签发的令牌仍可正常校验与轮换。
func TestIssuerFallbackCompat(t *testing.T) {
	i := NewIssuer(testAccessKey, "")
	if string(i.refreshSecret) != string(i.secret) {
		t.Fatal("refresh secret must fall back to the access secret when unset")
	}
	access, refresh, err := i.IssuePair(7, "user@example.com", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := i.Verify(access); err != nil {
		t.Fatalf("access token verify: %v", err)
	}
	if _, err := i.Verify(refresh); err != nil {
		t.Fatalf("refresh token verify: %v", err)
	}
	if _, _, err := i.RefreshPair(refresh); err != nil {
		t.Fatalf("refresh rotation under fallback: %v", err)
	}
}
