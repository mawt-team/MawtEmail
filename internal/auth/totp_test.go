package auth

import (
	"crypto/sha1"
	"crypto/sha256"
	"hash"
	"strings"
	"testing"
	"time"
)

func TestTOTPUriUsesCompatibleSHA1(t *testing.T) {
	uri := TOTPUri("SECRET", "user@example.com", "MawtEmail")
	if !strings.Contains(uri, "algorithm=SHA1") {
		t.Fatalf("TOTP URI must request SHA1 for authenticator compatibility: %s", uri)
	}
}

func TestTOTPMatchesRFC6238SHA1Vector(t *testing.T) {
	const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	code, err := totpCode(secret, time.Unix(59, 0))
	if err != nil {
		t.Fatal(err)
	}
	if code != "287082" {
		t.Fatalf("code = %s, want RFC 6238 suffix 287082", code)
	}
}

func TestVerifyTOTPAcceptsCurrentAndLegacyAlgorithms(t *testing.T) {
	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for name, algorithm := range map[string]func() hash.Hash{
		"sha1": sha1.New, "sha256": sha256.New,
	} {
		code, err := totpCodeWithHash(secret, now, algorithm)
		if err != nil {
			t.Fatalf("%s code: %v", name, err)
		}
		if !VerifyTOTP(secret, code) {
			t.Fatalf("VerifyTOTP rejected %s code", name)
		}
	}
}
