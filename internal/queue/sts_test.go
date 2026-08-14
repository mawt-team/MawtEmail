package queue

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestMTASTSRecord(t *testing.T) {
	if id, err := mtaSTSRecord("v=STSv1; id=20260101T000000"); err != nil || id != "20260101T000000" {
		t.Fatalf("discovery record parse failed: id=%q err=%v", id, err)
	}
	if _, err := mtaSTSRecord("v=STSv1; mode=enforce"); err == nil {
		t.Error("record without id must fail")
	}
	if _, err := mtaSTSRecord("v=spf1 +all"); err == nil {
		t.Error("非 MTA-STS 记录应报错")
	}
	if _, err := mtaSTSRecord("v=STSv2; id=x"); err == nil {
		t.Error("unknown version must fail")
	}
}

func TestParseMTASTSPolicy(t *testing.T) {
	p, err := parseMTASTSPolicy([]byte("version: STSv1\r\nmode: enforce\r\nmx: mx1.example.com\r\nmax_age: 86400\r\n"))
	if err != nil || p.Mode != "enforce" || p.MaxAge != 86400 || len(p.MX) != 1 {
		t.Fatalf("policy parse failed: p=%+v err=%v", p, err)
	}
	if _, err := parseMTASTSPolicy([]byte("version: STSv1\nmode: enforce\nmax_age: 1\n")); err == nil {
		t.Error("enforce policy without mx must fail")
	}
}

func TestMTASTSPolicyAllows(t *testing.T) {
	p := &mtaSTSPolicy{Mode: "enforce", MX: []string{"mx1.example.com", "*.backup.example.com"}}
	if !p.allows("mx1.example.com") {
		t.Error("精确匹配应通过")
	}
	if !p.allows("a.backup.example.com") {
		t.Error("通配匹配应通过")
	}
	if p.allows("evil.example.com") {
		t.Error("未允许的主机不应通过")
	}
	if p.allows("mx1.example.com.evil.com") {
		t.Error("后缀伪装不应通过")
	}
	empty := &mtaSTSPolicy{Mode: "enforce"}
	if empty.allows("mx1.example.com") {
		t.Error("空 MX 列表应拒绝")
	}
}

// 生成自签证书并返回 PEM 与 SPKI 摘要(构造 TLSA 指纹)。
func testCert(t *testing.T) (pemBytes []byte, spkiDigest string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "mx.example.com"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"mx.example.com"},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	sum := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), hex.EncodeToString(sum[:])
}

func TestVerifyTLSA(t *testing.T) {
	pemBytes, spkiDigest := testCert(t)
	block, _ := pem.Decode(pemBytes)
	cert, _ := x509.ParseCertificate(block.Bytes)
	raw := [][]byte{cert.Raw}

	// SPKI 摘要匹配
	digest, _ := hex.DecodeString(spkiDigest)
	if err := verifyTLSA(raw, &tlsaRecord{Selector: 1, Digest: digest}); err != nil {
		t.Fatalf("SPKI 匹配应通过: %v", err)
	}
	// 证书原始摘要匹配
	sum := sha256.Sum256(cert.Raw)
	if err := verifyTLSA(raw, &tlsaRecord{Selector: 0, Digest: sum[:]}); err != nil {
		t.Fatalf("证书匹配应通过: %v", err)
	}
	// 指纹不匹配
	wrong := make([]byte, sha256.Size)
	if err := verifyTLSA(raw, &tlsaRecord{Selector: 1, Digest: wrong}); err == nil {
		t.Error("指纹不匹配应失败")
	}
	// 空证书链
	if err := verifyTLSA(nil, &tlsaRecord{Selector: 1, Digest: sum[:]}); err == nil {
		t.Error("空证书链应失败")
	}
}

func TestFetchMTASTSPolicy(t *testing.T) {
	// mock 策略文件服务器
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("version: STSv1\r\nmode: enforce\r\nmx: mx1.example.com\r\nmx: *.backup.example.com\r\nmax_age: 86400\r\n"))
	}))
	defer srv.Close()

	// 通过自签证书握手(测试环境)
	tr := &http.Transport{TLSClientConfig: srv.Client().Transport.(*http.Transport).TLSClientConfig}
	oldClient := httpClient
	httpClient = &http.Client{Transport: tr, Timeout: 5 * time.Second}
	defer func() { httpClient = oldClient }()

	// 无 TXT 记录 → nil
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if p := fetchMTASTSPolicy(ctx, "no-such-domain.invalid"); p != nil {
		t.Fatalf("无记录应返回 nil, got %+v", p)
	}
	_ = srv.URL
}
