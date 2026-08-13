package smtp

import (
	"bufio"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"net"
	"net/smtp"
	"os"
	"strings"
	"testing"
	"time"
)

// TestParsePathCases 复现 net/smtp 客户端 MAIL 命令解析。
func TestParsePathCases(t *testing.T) {
	cases := []string{
		"FROM:<alice@example.com>",
		"FROM:alice@example.com",
		"<alice@example.com>",
		"alice@example.com",
		"FROM: alice@example.com",
		"FROM:<alice@example.com> BODY=8BITMIME",
		"FROM:<alice@example.com> SIZE=12345",
		"TO:<bob@example.com> NOTIFY=SUCCESS",
	}
	for _, c := range cases {
		addr, err := parsePath(c)
		t.Logf("parsePath(%q) = %q, err=%v", c, addr, err)
	}
}

// TestLiveMailCommand 直连运行中的服务,打印 MAIL 原始响应。
func TestLiveMailCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("需要运行中的服务")
	}
	conn, err := net.DialTimeout("tcp", "127.0.0.1:1587", 5*time.Second)
	if err != nil {
		t.Skip("需要运行中的服务:", err)
	}
	defer conn.Close()
	r := bufio.NewReader(conn)
	line, _ := r.ReadString('\n')
	t.Logf("banner: %s", strings.TrimSpace(line))

	// 原样发送 net/smtp 生成的命令
	cmds := []string{
		"EHLO tls-check.local",
		"MAIL FROM:<alice@example.com>",
		"RSET",
		"MAIL FROM:alice@example.com",
		"QUIT",
	}
	for _, cmd := range cmds {
		fmt.Fprintf(conn, "%s\r\n", cmd)
		resp, _ := r.ReadString('\n')
		t.Logf(">> %s\n<< %s", cmd, strings.TrimSpace(resp))
	}

	// TLS 后再试
	conn2, err := net.DialTimeout("tcp", "127.0.0.1:1587", 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn2.Close()
	r2 := bufio.NewReader(conn2)
	_, _ = r2.ReadString('\n')
	fmt.Fprintln(conn2, "EHLO x.local")
	readAll(r2)
	fmt.Fprintln(conn2, "STARTTLS")
	_, _ = r2.ReadString('\n')
	tc := tls.Client(conn2, &tls.Config{InsecureSkipVerify: true})
	if err := tc.Handshake(); err != nil {
		t.Fatal(err)
	}
	r3 := bufio.NewReader(tc)
	fmt.Fprintln(tc, "EHLO x.local")
	readAll(r3)
	fmt.Fprintln(tc, "MAIL FROM:<alice@example.com>")
	resp, _ := r3.ReadString('\n')
	t.Logf("TLS MAIL: %s", strings.TrimSpace(resp))
	fmt.Fprintln(tc, "QUIT")
}

func readAll(r *bufio.Reader) {
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		if len(line) >= 4 && line[3] == ' ' {
			return
		}
	}
}

// TestLiveNetSMTP 用标准库 net/smtp 复现客户端完整流程(需运行中的服务与真实凭据,
// 默认跳过;设置 MAWT_LIVE=1 并用 MAWT_LIVE_USER/MAWT_LIVE_PASS 指定本地账号后才会执行)。
func TestLiveNetSMTP(t *testing.T) {
	if os.Getenv("MAWT_LIVE") != "1" {
		t.Skip("live 测试:需 MAWT_LIVE=1 与本地真实凭据")
	}
	user := os.Getenv("MAWT_LIVE_USER")
	pass := os.Getenv("MAWT_LIVE_PASS")
	if user == "" || pass == "" {
		t.Skip("live 测试:需设置 MAWT_LIVE_USER/MAWT_LIVE_PASS")
	}
	conn, err := net.DialTimeout("tcp", "127.0.0.1:1587", 5*time.Second)
	if err != nil {
		t.Skip("需要运行中的服务:", err)
	}
	defer conn.Close()
	c, err := smtp.NewClient(conn, "localhost")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.StartTLS(&tls.Config{InsecureSkipVerify: true, ServerName: "localhost"}); err != nil {
		t.Fatalf("STARTTLS: %v", err)
	}
	t.Log("STARTTLS OK")
	if err := c.Auth(smtp.PlainAuth("", user, pass, "localhost")); err != nil {
		t.Fatalf("AUTH: %v", err)
	}
	t.Log("AUTH OK")
	if err := c.Mail(user); err != nil {
		t.Fatalf("MAIL: %v", err)
	}
	t.Log("MAIL OK")
	if err := c.Rcpt("dkimtest@invalid.example"); err != nil {
		t.Fatalf("RCPT: %v", err)
	}
	t.Log("RCPT OK")
	w, err := c.Data()
	if err != nil {
		t.Fatalf("DATA: %v", err)
	}
	_, _ = w.Write([]byte("Subject: t\r\n\r\nbody\r\n"))
	if err := w.Close(); err != nil {
		t.Fatalf("data close: %v", err)
	}
	t.Log("DATA OK")
	_ = c.Quit()
}

// TestLiveManualFlow 手写完整会话,逐命令打印响应(需运行中的服务,
// 默认跳过;设置 MAWT_LIVE=1 与 MAWT_LIVE_USER/MAWT_LIVE_PASS 后执行)。
func TestLiveManualFlow(t *testing.T) {
	if os.Getenv("MAWT_LIVE") != "1" {
		t.Skip("live 测试:需 MAWT_LIVE=1 与本地真实凭据")
	}
	user := os.Getenv("MAWT_LIVE_USER")
	pass := os.Getenv("MAWT_LIVE_PASS")
	if user == "" || pass == "" {
		t.Skip("live 测试:需设置 MAWT_LIVE_USER/MAWT_LIVE_PASS")
	}
	conn, err := net.DialTimeout("tcp", "127.0.0.1:1587", 5*time.Second)
	if err != nil {
		t.Skip("需要运行中的服务:", err)
	}
	defer conn.Close()
	r := bufio.NewReader(conn)
	cmd := func(format string, a ...any) string {
		line := fmt.Sprintf(format, a...)
		t.Logf(">> %s", line)
		fmt.Fprintf(conn, "%s\r\n", line)
		resp, _ := r.ReadString('\n')
		t.Logf("<< %s", strings.TrimSpace(resp))
		return strings.TrimSpace(resp)
	}
	readAll := func() {
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			if len(line) >= 4 && line[3] == ' ' {
				return
			}
		}
	}

	_, _ = r.ReadString('\n') // banner
	cmd("EHLO manual.local")
	readAll()
	cmd("STARTTLS")
	tc := tls.Client(conn, &tls.Config{InsecureSkipVerify: true, ServerName: "localhost"})
	if err := tc.Handshake(); err != nil {
		t.Fatal(err)
	}
	r = bufio.NewReader(tc)
	write := func(line string) string {
		t.Logf(">> %s", line)
		fmt.Fprintf(tc, "%s\r\n", line)
		resp, _ := r.ReadString('\n')
		t.Logf("<< %s", strings.TrimSpace(resp))
		return strings.TrimSpace(resp)
	}
	write("EHLO manual.local")
	readAll()
	plain := base64.StdEncoding.EncodeToString([]byte("\x00" + user + "\x00" + pass))
	write("AUTH PLAIN " + plain)
	write("MAIL FROM:<" + user + ">")
	write("RCPT TO:<dkimtest@invalid.example>")
	write("DATA")
	fmt.Fprintf(tc, "Subject: t\r\n\r\nbody\r\n.\r\n")
	resp, _ := r.ReadString('\n')
	t.Logf("<< %s", strings.TrimSpace(resp))
	write("QUIT")
}
