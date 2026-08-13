package mailparse

import (
	"io"
	"strings"
	"testing"
)

// testMessage 构造一封带附件与 HTML 的 multipart 邮件。
func testMessage() []byte {
	data, err := BuildMessage(
		"Hello 世界", "alice@example.com", []string{"bob@example.com"}, nil, nil,
		"plain body", "<p>html body</p>",
		[]AttachmentFile{
			{Filename: "报告.pdf", ContentType: "application/pdf", Content: []byte("%PDF-1.4 fake")},
			{Filename: "pic.png", ContentType: "image/png", Content: []byte{0x89, 'P', 'N', 'G'}},
		},
		"mail.example.com", nil, false,
	)
	if err != nil {
		panic(err)
	}
	return data
}

func TestParseWithAttachments(t *testing.T) {
	data := testMessage()
	meta, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse 失败: %v", err)
	}
	if meta.Subject != "Hello 世界" {
		t.Errorf("主题错误: %q", meta.Subject)
	}
	if !strings.Contains(meta.BodyText, "plain body") {
		t.Errorf("纯文本正文缺失: %q", meta.BodyText)
	}
	if !strings.Contains(meta.HTMLBody, "html body") {
		t.Errorf("HTML 正文缺失: %q", meta.HTMLBody)
	}
	if meta.FromAddress != "alice@example.com" {
		t.Errorf("发件人错误: %q", meta.FromAddress)
	}
}

func TestListAttachments(t *testing.T) {
	atts, err := ListAttachments(testMessage())
	if err != nil {
		t.Fatalf("ListAttachments 失败: %v", err)
	}
	if len(atts) != 2 {
		t.Fatalf("附件数量错误: %d (期望 2)", len(atts))
	}
	if atts[0].Filename != "报告.pdf" {
		t.Errorf("附件名错误: %q", atts[0].Filename)
	}
	if atts[0].ContentType != "application/pdf" {
		t.Errorf("附件类型错误: %q", atts[0].ContentType)
	}
	if atts[0].Size != int64(len("%PDF-1.4 fake")) {
		t.Errorf("附件大小错误: %d", atts[0].Size)
	}
}

func TestOpenAttachment(t *testing.T) {
	att, r, err := OpenAttachment(testMessage(), 1)
	if err != nil {
		t.Fatalf("OpenAttachment 失败: %v", err)
	}
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("读取附件失败: %v", err)
	}
	if att.Filename != "pic.png" {
		t.Errorf("附件名错误: %q", att.Filename)
	}
	if string(b) != string([]byte{0x89, 'P', 'N', 'G'}) {
		t.Errorf("附件内容错误: %v", b)
	}
}

func TestOpenAttachmentOutOfRange(t *testing.T) {
	if _, _, err := OpenAttachment(testMessage(), 5); err == nil {
		t.Error("越界附件索引应报错")
	}
}

func TestPlainMessageNoAttachment(t *testing.T) {
	data, err := BuildMessage("t", "a@b.c", []string{"x@y.z"}, nil, nil, "body", "",
		nil, "mail.example.com", nil, false)
	if err != nil {
		t.Fatalf("BuildMessage 失败: %v", err)
	}
	atts, err := ListAttachments(data)
	if err != nil {
		t.Fatalf("ListAttachments 失败: %v", err)
	}
	if len(atts) != 0 {
		t.Errorf("纯文本邮件不应有附件: %v", atts)
	}
	meta, err := Parse(data)
	if err != nil || meta.BodyText != "body" {
		t.Errorf("纯文本解析错误: %v %q", err, meta.BodyText)
	}
}

// buildWithHeaders 构造一封带自定义头的纯文本邮件(单段,便于解析测试)。
func buildWithHeaders(extra map[string]string) []byte {
	data, err := BuildMessage("t", "a@example.com", []string{"b@example.com"}, nil, nil, "body", "",
		nil, "mail.example.com", extra, false)
	if err != nil {
		panic(err)
	}
	return data
}

func TestParsePriority(t *testing.T) {
	cases := []struct {
		name  string
		heads map[string]string
		want  bool
	}{
		{"X-Priority 1 数字", map[string]string{"X-Priority": "1"}, true},
		{"X-Priority 1 (High)", map[string]string{"X-Priority": "1 (High)"}, true},
		{"X-Priority 2 (High)", map[string]string{"X-Priority": "2 (High)"}, true},
		{"X-Priority 3 普通", map[string]string{"X-Priority": "3 (Normal)"}, false},
		{"X-Priority 5 低", map[string]string{"X-Priority": "5 (Lowest)"}, false},
		{"Importance High", map[string]string{"Importance": "High"}, true},
		{"Importance Urgent", map[string]string{"Importance": "Urgent"}, true},
		{"Importance Normal", map[string]string{"Importance": "Normal"}, false},
		{"X-MSMail-Priority High", map[string]string{"X-MSMail-Priority": "High"}, true},
		{"X-MSMail-Priority Low", map[string]string{"X-MSMail-Priority": "Low"}, false},
		{"无优先级头", nil, false},
	}
	for _, c := range cases {
		meta, err := Parse(buildWithHeaders(c.heads))
		if err != nil {
			t.Fatalf("%s: Parse 失败: %v", c.name, err)
		}
		if meta.Priority != c.want {
			t.Errorf("%s: Priority = %v, 期望 %v", c.name, meta.Priority, c.want)
		}
	}
}

func TestSanitizeFilename(t *testing.T) {
	cases := map[string]string{
		"../../etc/passwd":   "passwd",
		`C:\Users\a\b.txt`:   "b.txt",
		"../ok.pdf":          "ok.pdf",
		"a/b/c.tar.gz":       "c.tar.gz",
		"":                   "attachment",
		"normal name.txt":    "normal name.txt",
	}
	for in, want := range cases {
		if got := SanitizeFilename(in); got != want {
			t.Errorf("SanitizeFilename(%q) = %q, 期望 %q", in, got, want)
		}
	}
}
