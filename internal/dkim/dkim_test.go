package dkim

import (
	"crypto/rsa"
	"strings"
	"testing"
)

func testSigner(t *testing.T) (*Signer, *rsa.PublicKey) {
	t.Helper()
	key, pemData, err := generateKey(2048)
	if err != nil {
		t.Fatalf("生成密钥失败: %v", err)
	}
	if !strings.Contains(string(pemData), "PRIVATE KEY") {
		t.Fatal("私钥 PEM 格式不正确")
	}
	parsed, err := ParsePrivateKey(pemData)
	if err != nil {
		t.Fatalf("解析私钥失败: %v", err)
	}
	if parsed.N.Cmp(key.N) != 0 {
		t.Fatal("解析出的私钥与原始密钥不一致")
	}
	return New("example.com", "mawtemail", key), &key.PublicKey
}

const sampleMail = "Received: from localhost (localhost [127.0.0.1])\r\n" +
	"From: Alice <alice@example.com>\r\n" +
	"To: Bob <bob@example.com>\r\n" +
	"Subject: Hello DKIM\r\n" +
	"Date: Sat, 08 Aug 2026 03:59:36 +0000\r\n" +
	"Message-ID: <test-1@example.com>\r\n" +
	"\r\n" +
	"Hello world\r\n" +
	"This is a test.\r\n"

func TestSignAndVerify(t *testing.T) {
	s, pub := testSigner(t)

	out, err := s.Sign([]byte(sampleMail))
	if err != nil {
		t.Fatalf("签名失败: %v", err)
	}
	if !strings.HasPrefix(string(out), "DKIM-Signature:") {
		t.Fatal("签名头未插入到邮件头部")
	}
	if err := Verify(out, pub); err != nil {
		t.Fatalf("自验证失败: %v", err)
	}

	// 篡改正文后验证必须失败
	tampered := strings.Replace(string(out), "Hello world", "Hello world!", 1)
	if err := Verify([]byte(tampered), pub); err == nil {
		t.Fatal("篡改正文后验证仍通过,不应发生")
	}

	// 篡改主题后验证必须失败
	tampered2 := strings.Replace(string(out), "Subject: Hello DKIM", "Subject: Hello DKIM x", 1)
	if err := Verify([]byte(tampered2), pub); err == nil {
		t.Fatal("篡改主题后验证仍通过,不应发生")
	}
}

func TestSignIdempotent(t *testing.T) {
	s, _ := testSigner(t)
	out, err := s.Sign([]byte(sampleMail))
	if err != nil {
		t.Fatalf("签名失败: %v", err)
	}
	out2, err := s.Sign(out)
	if err != nil {
		t.Fatalf("重复签名失败: %v", err)
	}
	if string(out2) != string(out) {
		t.Fatal("重复签名应原样返回")
	}
}

func TestCanonicalizeBodyRelaxed(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"Hello\r\n", "Hello\r\n"},
		{"Hello", "Hello\r\n"},
		{"Hello  \r\nWorld\t\r\n\r\n\r\n", "Hello\r\nWorld\r\n"},
		{"", ""},
		{"\r\n\r\n", ""},
	}
	for _, c := range cases {
		got := string(canonicalizeBodyRelaxed([]byte(c.in)))
		if got != c.want {
			t.Errorf("canonicalizeBodyRelaxed(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestFoldWhitespace(t *testing.T) {
	got := string(foldWhitespace([]byte("  a\t\tb \r\n  c  ")))
	if got != " a b c " {
		t.Fatalf("foldWhitespace 结果 = %q", got)
	}
}

func TestParseTags(t *testing.T) {
	tags, err := parseTags([]byte("DKIM-Signature: v=1; a=rsa-sha256; d=example.com; s=mawtemail; h=from:to; bh=abc; b=xyz"))
	if err != nil {
		t.Fatalf("解析标签失败: %v", err)
	}
	if tags["d"] != "example.com" || tags["h"] != "from:to" || tags["bh"] != "abc" {
		t.Fatalf("标签解析结果不正确: %+v", tags)
	}
}

func TestGenerateKeyAndTXT(t *testing.T) {
	name, txt, err := GenerateKey("example.com", "mail", 2048, t.TempDir()+"/dkim.pem")
	if err != nil {
		t.Fatalf("生成密钥失败: %v", err)
	}
	if name != "mail._domainkey.example.com" {
		t.Fatalf("DNS 名 = %q", name)
	}
	if !strings.HasPrefix(txt, "v=DKIM1; k=rsa; p=") {
		t.Fatalf("TXT 记录格式不正确: %q", txt)
	}
}
