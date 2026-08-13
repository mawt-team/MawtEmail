package dkim

import (
	"bytes"
	"context"
	"testing"
)

type fakeResolver struct{ txt map[string][]string }

func (f fakeResolver) LookupTXT(_ context.Context, name string) ([]string, error) {
	return f.txt[name], nil
}

// signedMail 用测试密钥生成一封带 DKIM 签名的邮件,返回 (签名邮件, 公钥 TXT)。
func signedMail(t *testing.T) ([]byte, string) {
	t.Helper()
	key, _, err := generateKey(2048)
	if err != nil {
		t.Fatalf("generateKey: %v", err)
	}
	mail := []byte("From: alice@example.com\r\nTo: bob@example.com\r\nSubject: dkim test\r\nDate: Sat, 08 Aug 2026 10:00:00 +0800\r\nMessage-ID: <1@example.com>\r\n\r\nhello world")
	s := New("example.com", "sel", key)
	signed, err := s.Sign(mail)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	txt, err := PublicKeyTXT(&key.PublicKey)
	if err != nil {
		t.Fatalf("PublicKeyTXT: %v", err)
	}
	return signed, txt
}

func TestVerifyWithDNS(t *testing.T) {
	signed, pubTXT := signedMail(t)

	// 正常:公钥匹配 → pass
	r := fakeResolver{txt: map[string][]string{
		"sel._domainkey.example.com": {"v=DKIM1; k=rsa; " + pubTXT},
	}}
	res, err := VerifyWithDNS(context.Background(), r, signed)
	if err != nil {
		t.Fatalf("VerifyWithDNS: %v", err)
	}
	if !res.Pass || res.Domain != "example.com" || res.Err != nil {
		t.Fatalf("应 pass, got %+v", res)
	}

	// 正文被篡改 → fail(带 Err)
	tampered := bytes.Replace(signed, []byte("hello world"), []byte("HELLO WORLD"), 1)
	res, _ = VerifyWithDNS(context.Background(), r, tampered)
	if res.Pass || res.Err == nil {
		t.Fatalf("篡改应 fail, got %+v", res)
	}

	// 无 DKIM 签名头 → 零值(不算失败)
	res, _ = VerifyWithDNS(context.Background(), r,
		[]byte("From: a@example.com\r\nTo: b@example.com\r\nSubject: x\r\n\r\nbody"))
	if res.Pass || res.Domain != "" || res.Err != nil {
		t.Fatalf("无签名应返回零值, got %+v", res)
	}

	// DNS 查询失败 → Err 非空
	res, _ = VerifyWithDNS(context.Background(), fakeResolver{txt: map[string][]string{}}, signed)
	if res.Err == nil {
		t.Fatal("DNS 无记录应返回 Err")
	}

	// DNS 返回错误的公钥 → fail
	other, _, err := generateKey(2048)
	if err != nil {
		t.Fatalf("generateKey: %v", err)
	}
	otherTXT, _ := PublicKeyTXT(&other.PublicKey)
	res, _ = VerifyWithDNS(context.Background(), fakeResolver{txt: map[string][]string{
		"sel._domainkey.example.com": {"v=DKIM1; " + otherTXT},
	}}, signed)
	if res.Pass {
		t.Fatal("错误公钥不应通过")
	}
}

func TestPublicKeyFromTXT(t *testing.T) {
	// 缺少 p= 标签
	if _, err := publicKeyFromTXT("v=DKIM1; k=rsa"); err == nil {
		t.Error("缺 p 标签应报错")
	}
	// p= 为空(撤销)
	if _, err := publicKeyFromTXT("v=DKIM1; k=rsa; p="); err == nil {
		t.Error("空 p 应报错")
	}
}
