package pop3

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"
)

// testCert 生成测试用自签名证书。
func testCert(t *testing.T) *tls.Certificate {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("生成密钥失败: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "localhost"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:              []string{"localhost"},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("生成证书失败: %v", err)
	}
	return &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

// startTestServer 启动一个监听在随机端口的 POP3 服务,返回监听器。
func startTestServer(t *testing.T, srv *Server) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听失败: %v", err)
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go srv.serve(context.Background(), conn)
		}
	}()
	return ln
}

// readUntilDot 读取多行响应,直到结束行 "."。
func readUntilDot(r *bufio.Reader) []string {
	var lines []string
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			break
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "." {
			break
		}
		lines = append(lines, line)
	}
	return lines
}

// TestSTLS 验证 STLS:明文 CAPA 通告、握手后会话重置且不再通告。
func TestSTLS(t *testing.T) {
	srv := &Server{
		TLSCert: testCert(t),
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	ln := startTestServer(t, srv)
	defer ln.Close()

	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("连接失败: %v", err)
	}
	defer conn.Close()
	r := bufio.NewReader(conn)

	// 明文阶段:CAPA 应通告 STLS
	if line, _ := r.ReadString('\n'); !strings.HasPrefix(line, "+OK") {
		t.Fatalf("greeting 异常: %q", line)
	}
	fmt.Fprintf(conn, "CAPA\r\n")
	found := false
	for _, line := range readUntilDot(r) {
		if strings.Contains(line, "STLS") {
			found = true
		}
		if strings.Contains(line, "USER") {
			t.Fatalf("明文 CAPA 不应通告 USER: %q", line)
		}
	}
	if !found {
		t.Fatal("CAPA 应通告 STLS")
	}
	fmt.Fprintf(conn, "USER user@example.com\r\n")
	if line, _ := r.ReadString('\n'); !strings.Contains(line, "TLS required") {
		t.Fatalf("明文 USER 应被拒绝: %q", line)
	}

	// STLS:先回 +OK,随后立即进入 TLS 握手
	fmt.Fprintf(conn, "STLS\r\n")
	if line, _ := r.ReadString('\n'); !strings.HasPrefix(line, "+OK") {
		t.Fatalf("STLS 应答异常: %q", line)
	}
	tconn := tls.Client(conn, &tls.Config{InsecureSkipVerify: true})
	if err := tconn.Handshake(); err != nil {
		t.Fatalf("TLS 握手失败: %v", err)
	}
	tr := bufio.NewReader(tconn)

	// TLS 阶段:会话已重置,且不再通告 STLS
	fmt.Fprintf(tconn, "CAPA\r\n")
	for _, line := range readUntilDot(tr) {
		if strings.Contains(line, "STLS") {
			t.Fatalf("TLS 后不应再通告 STLS: %q", line)
		}
	}
}

// TestCAPANoCert 验证未配置证书时不通告 STLS,且 STLS 被拒绝。
func TestCAPANoCert(t *testing.T) {
	srv := &Server{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	ln := startTestServer(t, srv)
	defer ln.Close()

	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("连接失败: %v", err)
	}
	defer conn.Close()
	r := bufio.NewReader(conn)

	if line, _ := r.ReadString('\n'); !strings.HasPrefix(line, "+OK") {
		t.Fatalf("greeting 异常: %q", line)
	}
	fmt.Fprintf(conn, "CAPA\r\n")
	for _, line := range readUntilDot(r) {
		if strings.Contains(line, "STLS") {
			t.Fatalf("无证书时 CAPA 不应通告 STLS: %q", line)
		}
	}
	fmt.Fprintf(conn, "STLS\r\n")
	if line, _ := r.ReadString('\n'); !strings.HasPrefix(line, "-ERR") {
		t.Fatalf("无证书时 STLS 应被拒绝: %q", line)
	}
}
