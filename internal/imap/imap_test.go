package imap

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
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mawtemail/mawtemail/internal/store"
)

func TestParseSeqSet(t *testing.T) {
	cases := []struct {
		in     string
		max    int
		want   []int
		hasErr bool
	}{
		{"1:3", 5, []int{1, 2, 3}, false},
		{"2,4,6", 6, []int{2, 4, 6}, false},
		{"3:1", 5, []int{1, 2, 3}, false},
		{"1:*", 4, []int{1, 2, 3, 4}, false},
		{"*", 2, []int{2}, false},
		{"1:2,4", 5, []int{1, 2, 4}, false},
		{"0", 5, nil, true},
		{"6", 5, nil, true},
		{"", 5, nil, true},
	}
	for _, c := range cases {
		got, err := parseSeqSet(c.in, c.max)
		if c.hasErr {
			if err == nil {
				t.Errorf("parseSeqSet(%q) 期望错误,得到 %v", c.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseSeqSet(%q) 意外错误: %v", c.in, err)
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("parseSeqSet(%q) = %v,期望 %v", c.in, got, c.want)
		}
	}
}

func TestParseFetchItems(t *testing.T) {
	cases := []struct {
		in     string
		want   []string // item name + section 摘要
		hasErr bool
	}{
		{"(FLAGS UID)", []string{"FLAGS", "UID"}, false},
		{"BODY[]", []string{"BODY[]"}, false},
		{"BODY.PEEK[HEADER]", []string{"BODY[HEADER]"}, false},
		{"BODY[HEADER.FIELDS (DATE FROM TO)]", []string{"BODY[HEADER.FIELDS (DATE FROM TO)]"}, false},
		{"(BODY.PEEK[1] RFC822.SIZE)", []string{"BODY[1]", "RFC822.SIZE"}, false},
		{"ENVELOPE BODYSTRUCTURE", []string{"ENVELOPE", "BODYSTRUCTURE"}, false},
		{"BODY[1.2.MIME]", []string{"BODY[1.2.MIME]"}, false},
		{"BODY[TEXT]<0.100>", []string{"BODY[TEXT]<0.100>"}, false},
		{"BOGUS", nil, true},
	}
	for _, c := range cases {
		items, err := parseFetchItems(c.in)
		if c.hasErr {
			if err == nil {
				t.Errorf("parseFetchItems(%q) 期望错误", c.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseFetchItems(%q) 意外错误: %v", c.in, err)
			continue
		}
		var got []string
		for _, it := range items {
			if !it.isBody {
				got = append(got, it.name)
				continue
			}
			s := "BODY[" + it.section + "]"
			if it.partial != "" {
				s += "<" + it.partial + ">"
			}
			got = append(got, s)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("parseFetchItems(%q) = %v,期望 %v", c.in, got, c.want)
		}
	}
}

func TestParsePartial(t *testing.T) {
	off, cnt, err := parsePartial("10.5", 100)
	if err != nil || off != 10 || cnt != 5 {
		t.Errorf("parsePartial(10.5, 100) = %d,%d,%v", off, cnt, err)
	}
	off, cnt, err = parsePartial("90", 100)
	if err != nil || off != 90 || cnt != 10 {
		t.Errorf("parsePartial(90, 100) = %d,%d,%v", off, cnt, err)
	}
	off, cnt, err = parsePartial("0.", 100)
	if err != nil || off != 0 || cnt != 100 {
		t.Errorf("parsePartial(0., 100) = %d,%d,%v", off, cnt, err)
	}
}

func TestTokenizeSearch(t *testing.T) {
	toks, err := tokenizeSearch(`(UNSEEN OR FROM "Alice Smith" FROM bob@x.com)`)
	if err != nil {
		t.Fatalf("tokenizeSearch 意外错误: %v", err)
	}
	want := []string{"(", "UNSEEN", "OR", "FROM", "Alice Smith", "FROM", "bob@x.com", ")"}
	if !reflect.DeepEqual(toks, want) {
		t.Errorf("tokenizeSearch = %v,期望 %v", toks, want)
	}
	if _, err := tokenizeSearch(`FROM "未闭合`); err == nil {
		t.Error("tokenizeSearch 期望未闭合引号错误")
	}
}

// 构造一个最小 session 用于搜索测试。
func testSession() *session {
	return &session{authed: true}
}

func TestSearchParser(t *testing.T) {
	mk := func(folder, subject, from string, read, starred bool) *msgState {
		return &msgState{m: mailMessageStub(subject, from, read, starred)}
	}
	msgs := []*msgState{
		mk("inbox", "hello world", "alice@x.com", false, true),
		mk("inbox", "meeting", "bob@y.com", true, false),
	}

	cases := []struct {
		query string
		want  []int
	}{
		{"ALL", []int{1, 2}},
		{"UNSEEN", []int{1}},
		{"FLAGGED", []int{1}},
		{`SUBJECT "hello"`, []int{1}},
		{`FROM bob@y.com`, []int{2}},
		{"NOT SEEN", []int{1}},
		{`OR SUBJECT hello FROM bob@y.com`, []int{1, 2}},
		{`(SEEN SUBJECT meeting)`, []int{2}},
		{"SEEN UNSEEN", nil},
	}
	for _, c := range cases {
		toks, err := tokenizeSearch(c.query)
		if err != nil {
			t.Fatalf("tokenizeSearch(%q): %v", c.query, err)
		}
		p := &searchParser{toks: toks, ses: testSession()}
		pred, err := p.parse()
		if err != nil {
			t.Errorf("parse(%q) 意外错误: %v", c.query, err)
			continue
		}
		var got []int
		for i, ms := range msgs {
			if pred(i+1, ms) {
				got = append(got, i+1)
			}
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("search %q = %v,期望 %v", c.query, got, c.want)
		}
	}
}

// mailMessageStub 构造测试用 store.MailMessage(仅填搜索涉及的字段)。
func mailMessageStub(subject, from string, read, starred bool) store.MailMessage {
	return store.MailMessage{
		Subject:     subject,
		FromAddress: from,
		IsRead:      read,
		Starred:     starred,
	}
}

const sampleMIME = "From: Alice <alice@example.com>\r\n" +
	"To: bob@example.com\r\n" +
	"Subject: =?utf-8?Q?=E6=B5=8B=E8=AF=95?=\r\n" +
	"Date: Mon, 7 Jan 2019 10:00:00 +0800\r\n" +
	"Message-ID: <abc@example.com>\r\n" +
	"MIME-Version: 1.0\r\n" +
	"Content-Type: multipart/mixed; boundary=\"bnd\"\r\n" +
	"\r\n" +
	"preamble\r\n" +
	"--bnd\r\n" +
	"Content-Type: text/plain; charset=utf-8\r\n" +
	"Content-Transfer-Encoding: 8bit\r\n" +
	"\r\n" +
	"hello body\r\n" +
	"--bnd\r\n" +
	"Content-Type: text/html; charset=utf-8\r\n" +
	"\r\n" +
	"<p>hello</p>\r\n" +
	"--bnd\r\n" +
	"Content-Type: application/octet-stream; name=\"file.bin\"\r\n" +
	"Content-Disposition: attachment; filename=\"file.bin\"\r\n" +
	"Content-Transfer-Encoding: base64\r\n" +
	"\r\n" +
	"AAECAw==\r\n" +
	"--bnd--\r\n" +
	"epilogue\r\n"

func TestMIMETree(t *testing.T) {
	tree := parseMIMETree([]byte(sampleMIME))
	if len(tree.children) != 3 {
		t.Fatalf("multipart 子实体数 = %d,期望 3", len(tree.children))
	}
	if tree.children[0].num != "1" || tree.children[2].num != "3" {
		t.Errorf("part 编号错误: %q %q", tree.children[0].num, tree.children[2].num)
	}
	if tree.children[0].mediaType != "text/plain" {
		t.Errorf("part1 mediaType = %q", tree.children[0].mediaType)
	}
	if !strings.Contains(string(tree.children[2].headerBytes()), "attachment") {
		t.Error("part3 应带 attachment 头")
	}
	if got := string(tree.children[0].textBytes()); got != "hello body" {
		t.Errorf("part1 body = %q", got)
	}
}

func TestBodyStructure(t *testing.T) {
	tree := parseMIMETree([]byte(sampleMIME))
	bs := tree.bodystructure()
	if !strings.HasPrefix(bs, `(("text" "plain" ("charset" "utf-8") NIL NIL "8bit" 10 1)`) {
		t.Errorf("bodystructure 开头异常: %s", bs)
	}
	if !strings.Contains(bs, `"mixed"`) {
		t.Errorf("bodystructure 应含 multipart 类型: %s", bs)
	}
	if !strings.Contains(bs, `("attachment" ("filename" "file.bin"))`) {
		t.Errorf("bodystructure 应含附件 disposition: %s", bs)
	}
}

func TestExtractSection(t *testing.T) {
	full := []byte(sampleMIME)
	tree := parseMIMETree(full)

	if got := string(extractSection(tree, "", full)); got != sampleMIME {
		t.Error("BODY[] 应返回全文")
	}
	hd := string(extractSection(tree, "HEADER", full))
	if !strings.Contains(hd, "Subject:") || strings.Contains(hd, "hello body") {
		t.Error("BODY[HEADER] 应只含头部")
	}
	txt := string(extractSection(tree, "TEXT", full))
	if strings.Contains(txt, "Subject:") || !strings.Contains(txt, "hello body") {
		t.Error("BODY[TEXT] 应只含正文")
	}
	fields := string(extractSection(tree, "HEADER.FIELDS (DATE SUBJECT)", full))
	if !strings.Contains(fields, "Date:") || !strings.Contains(fields, "Subject:") || strings.Contains(fields, "From:") {
		t.Errorf("HEADER.FIELDS 过滤异常: %q", fields)
	}
	notFields := string(extractSection(tree, "HEADER.FIELDS.NOT (DATE)", full))
	if strings.Contains(notFields, "Date:") || !strings.Contains(notFields, "From:") {
		t.Errorf("HEADER.FIELDS.NOT 过滤异常: %q", notFields)
	}
	part1 := string(extractSection(tree, "1", full))
	if !strings.Contains(part1, "Content-Type: text/plain") || !strings.Contains(part1, "hello body") {
		t.Errorf("BODY[1] 异常: %q", part1)
	}
	part3Header := string(extractSection(tree, "3.MIME", full))
	if !strings.Contains(part3Header, "Content-Disposition") {
		t.Errorf("BODY[3.MIME] 异常: %q", part3Header)
	}
	if extractSection(tree, "9", full) != nil {
		t.Error("BODY[9] 不存在应返回 nil")
	}
}

func TestSplitByBoundary(t *testing.T) {
	body := "--b\r\n" +
		"Content-Type: text/plain\r\n\r\nA\r\n" +
		"--b\r\n" +
		"Content-Type: text/html\r\n\r\nB\r\n" +
		"--b--\r\n"
	parts := splitByBoundary([]byte(body), "b")
	if len(parts) != 2 {
		t.Fatalf("parts = %d,期望 2", len(parts))
	}
	if !strings.Contains(string(parts[0]), "A") || strings.Contains(string(parts[0]), "B") {
		t.Errorf("part1 异常: %q", parts[0])
	}
	if !strings.Contains(string(parts[1]), "B") {
		t.Errorf("part2 异常: %q", parts[1])
	}
}

func TestEncodeNString(t *testing.T) {
	if got := encodeNString(""); got != "NIL" {
		t.Errorf("空串应输出 NIL,得到 %s", got)
	}
	if got := encodeNString(`a"b\c`); got != `"a\"b\\c"` {
		t.Errorf("转义异常: %s", got)
	}
	if got := encodeNString("中文"); !strings.HasPrefix(got, `"=?utf-8?q?`) && !strings.HasPrefix(got, `"=?utf-8?Q?`) {
		t.Errorf("非 ASCII 应 Q 编码: %s", got)
	}
}

func TestParseDateTime(t *testing.T) {
	d, err := parseDateTime(`"6-Aug-2026 14:30:00 +0800"`)
	if err != nil {
		t.Fatalf("parseDateTime 意外错误: %v", err)
	}
	if d.Year() != 2026 || d.Month() != 8 || d.Day() != 6 {
		t.Errorf("日期解析异常: %v", d)
	}
}

func TestGlobMatch(t *testing.T) {
	cases := []struct {
		pattern, name string
		want          bool
	}{
		{"*", "inbox", true},
		{"%", "Sent", true},
		{"S*", "Sent", true},
		{"S%", "Sent", true},
		{"*x", "inbox", true},
		{"X*", "inbox", false},
		{"", "", true},
	}
	for _, c := range cases {
		if got := globMatch(c.pattern, c.name); got != c.want {
			t.Errorf("globMatch(%q, %q) = %v,期望 %v", c.pattern, c.name, got, c.want)
		}
	}
}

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

// acceptAndServe 接受连接并交给 srv.serve 处理(测试用)。
func acceptAndServe(ln net.Listener, srv *Server) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go srv.serve(context.Background(), conn)
	}
}

// TestSTARTTLS 验证明文阶段通告 STARTTLS、握手后会话重置且不再通告。
func TestSTARTTLS(t *testing.T) {
	srv := &Server{
		TLSCert: testCert(t),
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听失败: %v", err)
	}
	defer ln.Close()
	go acceptAndServe(ln, srv)

	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("连接失败: %v", err)
	}
	defer conn.Close()
	r := bufio.NewReader(conn)

	// 明文阶段:CAPABILITY 应通告 STARTTLS
	if line, _ := r.ReadString('\n'); !strings.Contains(line, "IMAP4rev1") {
		t.Fatalf("greeting 异常: %q", line)
	}
	fmt.Fprintf(conn, "a1 CAPABILITY\r\n")
	line, _ := r.ReadString('\n')
	if !strings.Contains(line, "STARTTLS") {
		t.Fatalf("CAPABILITY 应含 STARTTLS: %q", line)
	}
	if !strings.Contains(line, "LOGINDISABLED") {
		t.Fatalf("明文 CAPABILITY 应含 LOGINDISABLED: %q", line)
	}
	if line, _ = r.ReadString('\n'); !strings.Contains(line, "a1 OK") {
		t.Fatalf("CAPABILITY 未完成: %q", line)
	}

	// STARTTLS:先回 tag OK,随后立即进入 TLS 握手
	fmt.Fprintf(conn, "a2 STARTTLS\r\n")
	if line, _ = r.ReadString('\n'); !strings.Contains(line, "a2 OK") {
		t.Fatalf("STARTTLS 应答异常: %q", line)
	}
	tconn := tls.Client(conn, &tls.Config{InsecureSkipVerify: true})
	if err := tconn.Handshake(); err != nil {
		t.Fatalf("TLS 握手失败: %v", err)
	}
	tr := bufio.NewReader(tconn)

	// TLS 阶段:会话已重置,且不再通告 STARTTLS
	fmt.Fprintf(tconn, "a3 CAPABILITY\r\n")
	if line, _ = tr.ReadString('\n'); strings.Contains(line, "STARTTLS") {
		t.Fatalf("TLS 后不应再通告 STARTTLS: %q", line)
	}
	if strings.Contains(line, "LOGINDISABLED") {
		t.Fatalf("TLS 后不应通告 LOGINDISABLED: %q", line)
	}
	if line, _ = tr.ReadString('\n'); !strings.Contains(line, "a3 OK") {
		t.Fatalf("TLS 内 CAPABILITY 未完成: %q", line)
	}
}

// TestImplicitTLS 验证 IMAPS 隐式 TLS:连接后直接握手,greeting 在 TLS 内。
func TestImplicitTLS(t *testing.T) {
	srv := &Server{
		TLSCert:     testCert(t),
		ImplicitTLS: true,
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听失败: %v", err)
	}
	defer ln.Close()
	go acceptAndServe(ln, srv)

	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("连接失败: %v", err)
	}
	defer conn.Close()

	tconn := tls.Client(conn, &tls.Config{InsecureSkipVerify: true})
	if err := tconn.Handshake(); err != nil {
		t.Fatalf("TLS 握手失败: %v", err)
	}
	line, err := bufio.NewReader(tconn).ReadString('\n')
	if err != nil || !strings.Contains(line, "IMAP4rev1") {
		t.Fatalf("TLS 内 greeting 异常: %q, err=%v", line, err)
	}
}
