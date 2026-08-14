// Package mailparse 解析 RFC 5322/MIME 邮件,提取列表与搜索所需的元数据。
package mailparse

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-message/mail"
)

// Meta 是从原始邮件中提取的元数据。
type Meta struct {
	MessageID        string
	Subject          string
	FromAddress      string // 仅地址部分,如 alice@example.com
	FromName         string // 显示名,可为空
	ToAddresses      string // 逗号分隔的地址列表
	CcAddresses      string // 抄送地址列表(逗号分隔,IMAP SEARCH CC 检索用)
	Date             time.Time
	InReplyTo        string // In-Reply-To 头(会话线程链)
	References       string // References 头(会话线程链)
	ReceiptRequested bool   // 携带 Disposition-Notification-To 头(请求已读回执)
	IsReceipt        bool   // 携带 X-Mawt-Receipt 头(本系统生成的已读回执)
	Priority         bool   // 紧急邮件(携带 X-Priority ≤2 / Importance / X-MSMail-Priority 头)
	Mentions         []string // X-Mawt-Mentions 头(@成员提醒:逗号分隔的被 @ 邮箱列表)
	BodyText         string // 纯文本正文(去 HTML 后的文本)
	HTMLBody         string // HTML 正文
	Snippet          string // 列表摘要(纯文本截断)
}

// maxTextBody 限制入库正文大小,防止超大邮件撑爆索引表。
const maxTextBody = 512 * 1024

// Parse 解析原始邮件内容。解析失败时返回带零值 Meta 的错误。
func Parse(data []byte) (*Meta, error) {
	m := &Meta{}
	msg, err := mail.CreateReader(bytes.NewReader(data))
	if err != nil {
		return m, err
	}

	h := msg.Header
	if v, err := h.MessageID(); err == nil {
		m.MessageID = v
	}
	if v, err := h.Subject(); err == nil {
		m.Subject = v
	}
	if addr, err := h.AddressList("From"); err == nil && len(addr) > 0 {
		m.FromAddress = addr[0].Address
		m.FromName = addr[0].Name
	}
	if addr, err := h.AddressList("To"); err == nil {
		parts := make([]string, 0, len(addr))
		for _, a := range addr {
			parts = append(parts, a.Address)
		}
		m.ToAddresses = strings.Join(parts, ",")
	}
	if addr, err := h.AddressList("Cc"); err == nil {
		parts := make([]string, 0, len(addr))
		for _, a := range addr {
			parts = append(parts, a.Address)
		}
		m.CcAddresses = strings.Join(parts, ",")
	}
	if d, err := h.Date(); err == nil {
		m.Date = d
	} else {
		m.Date = time.Now()
	}
	if v := h.Get("In-Reply-To"); v != "" {
		m.InReplyTo = strings.TrimSpace(v)
	}
	if v := h.Get("References"); v != "" {
		m.References = strings.TrimSpace(v)
	}
	// 已读回执:请求方携带 Disposition-Notification-To;本系统回执携带 X-Mawt-Receipt
	if h.Get("Disposition-Notification-To") != "" {
		m.ReceiptRequested = true
	}
	if h.Get("X-Mawt-Receipt") != "" {
		m.IsReceipt = true
	}
	// 紧急邮件:任一优先级头命中高优先级即标记
	if priorityFromHeader(h) {
		m.Priority = true
	}
	// @成员提醒:邮件群发信时携带 X-Mawt-Mentions 头(逗号分隔的被 @ 邮箱)
	if v := h.Get("X-Mawt-Mentions"); v != "" {
		for _, a := range strings.FieldsFunc(v, func(c rune) bool { return c == ',' || c == ';' }) {
			if a = strings.ToLower(strings.TrimSpace(a)); a != "" {
				m.Mentions = append(m.Mentions, a)
			}
		}
	}

	// 遍历 MIME 结构,收集纯文本与 HTML 正文
	var text, html strings.Builder
	for {
		part, err := msg.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return m, err
		}
		mediaType, _, _ := mime.ParseMediaType(part.Header.Get("Content-Type"))
		switch {
		case mediaType == "text/plain":
			if b, err := io.ReadAll(io.LimitReader(part.Body, maxTextBody)); err == nil {
				text.Write(b)
			}
		case mediaType == "text/html":
			if b, err := io.ReadAll(io.LimitReader(part.Body, maxTextBody)); err == nil {
				html.Write(b)
			}
		}
	}
	m.BodyText = strings.TrimSpace(text.String())
	m.HTMLBody = strings.TrimSpace(html.String())
	m.Snippet = Snippet(m.BodyText)
	return m, nil
}

// Attachment 是邮件中的一个附件(或内联资源)的元数据。
type Attachment struct {
	Index       int    `json:"index"`        // part 序号,下载接口用
	Filename    string `json:"filename"`     // 原始文件名(可能为空)
	ContentType string `json:"content_type"` // MIME 类型
	Size        int64  `json:"size"`         // 字节数
}

// maxAttachmentSize 限制单附件读取大小,防止超大附件耗尽内存。
const maxAttachmentSize = 50 * 1024 * 1024

// ListAttachments 列出邮件中的附件元数据。正文部分(text/plain、text/html)
// 不算附件;带文件名的其他媒体类型视为附件,无文件名时用序号生成默认名。
func ListAttachments(data []byte) ([]Attachment, error) {
	atts, _, err := collectAttachments(data)
	return atts, err
}

// HasAttachment 判断邮件是否含附件(解析失败视为无,供搜索过滤/入库标记)。
func HasAttachment(data []byte) bool {
	atts, err := ListAttachments(data)
	return err == nil && len(atts) > 0
}

// AttachmentNames 返回附件文件名列表(| 分隔,过滤空名),入库索引供附件关键词搜索。
func AttachmentNames(data []byte) string {
	atts, err := ListAttachments(data)
	if err != nil {
		return ""
	}
	names := make([]string, 0, len(atts))
	for _, a := range atts {
		if a.Filename != "" {
			names = append(names, a.Filename)
		}
	}
	return strings.Join(names, "|")
}

// OpenAttachment 返回第 idx 个附件的内容读取器(调用方需读尽并关闭)。
func OpenAttachment(data []byte, idx int) (Attachment, io.Reader, error) {
	atts, bodies, err := collectAttachments(data)
	if err != nil {
		return Attachment{}, nil, err
	}
	if idx < 0 || idx >= len(atts) {
		return Attachment{}, nil, fmt.Errorf("附件索引越界: %d", idx)
	}
	return atts[idx], bytes.NewReader(bodies[idx]), nil
}

// collectAttachments 一次性解析全部附件:返回元数据与内容字节。
func collectAttachments(data []byte) ([]Attachment, [][]byte, error) {
	var atts []Attachment
	var bodies [][]byte
	msg, err := mail.CreateReader(bytes.NewReader(data))
	if err != nil {
		return nil, nil, err
	}
	idx := 0
	for {
		part, err := msg.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		idx++

		mediaType, params, _ := mime.ParseMediaType(part.Header.Get("Content-Type"))
		disp, _, _ := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
		filename := params["name"]
		if filename == "" {
			filename = dispParams(part.Header.Get("Content-Disposition"))
		}

		// 正文部分跳过
		if filename == "" && (mediaType == "text/plain" || mediaType == "text/html") {
			continue
		}

		b, err := io.ReadAll(io.LimitReader(part.Body, maxAttachmentSize))
		if err != nil {
			return nil, nil, err
		}
		if filename == "" {
			if mediaType == "" {
				mediaType = "application/octet-stream"
			}
			ext := extForType(mediaType)
			filename = fmt.Sprintf("attachment-%d%s", len(atts)+1, ext)
		}
		atts = append(atts, Attachment{
			Index:       len(atts),
			Filename:    filename,
			ContentType: mediaType,
			Size:        int64(len(b)),
		})
		_ = disp
		bodies = append(bodies, b)
	}
	return atts, bodies, nil
}

// priorityFromHeader 判断邮件是否标记为高优先级(紧急):
// X-Priority 数字部分 ≤2(1=最高,2=高)或含 High 字样;Importance/X-MSMail-Priority 为 High/Urgent(Outlook 系)。
// 低优先级(4/5/Low)不解析——本系统仅展示「紧急」标识。
func priorityFromHeader(h mail.Header) bool {
	if v := h.Get("X-Priority"); v != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(strings.SplitN(v, " ", 2)[0])); err == nil && n <= 2 {
			return true
		}
		if strings.Contains(strings.ToLower(v), "high") {
			return true
		}
	}
	for _, k := range []string{"Importance", "X-MSMail-Priority"} {
		switch strings.ToLower(strings.TrimSpace(h.Get(k))) {
		case "high", "urgent":
			return true
		}
	}
	return false
}

// dispParams 解析 Content-Disposition 头中的 filename 参数(RFC 2231/2047)。
func dispParams(v string) string {
	disp, params, err := mime.ParseMediaType(v)
	if err != nil || disp == "" {
		return ""
	}
	return params["filename"]
}

// extForType 根据 MIME 类型推断默认附件扩展名。
func extForType(mediaType string) string {
	if strings.HasPrefix(mediaType, "image/") {
		return "." + strings.TrimPrefix(mediaType, "image/")
	}
	if strings.HasPrefix(mediaType, "audio/") {
		return "." + strings.TrimPrefix(mediaType, "audio/")
	}
	if strings.HasPrefix(mediaType, "video/") {
		return "." + strings.TrimPrefix(mediaType, "video/")
	}
	if mediaType == "application/pdf" {
		return ".pdf"
	}
	if mediaType == "application/zip" {
		return ".zip"
	}
	return ""
}

// BuildMessage 构造一封 MIME 邮件:纯文本+可选 HTML 正文与附件列表。
// extra 为额外头部(如 Disposition-Notification-To),可为 nil。
// keepBcc 为 true 时把密送地址写入 Bcc 头(仅用于发件人 Sent 副本;投递用副本必须传 false)。
// 无附件时返回单段正文;否则 multipart/mixed(正文 alternative + 附件)。
func BuildMessage(subject, from string, to, cc, bcc []string, textBody, htmlBody string,
	files []AttachmentFile, hostname string, extra map[string]string, keepBcc bool) ([]byte, error) {
	var buf bytes.Buffer
	now := time.Now()
	fmt.Fprintf(&buf, "From: %s\r\n", from)
	fmt.Fprintf(&buf, "To: %s\r\n", strings.Join(to, ", "))
	if len(cc) > 0 {
		fmt.Fprintf(&buf, "Cc: %s\r\n", strings.Join(cc, ", "))
	}
	if keepBcc && len(bcc) > 0 {
		fmt.Fprintf(&buf, "Bcc: %s\r\n", strings.Join(bcc, ", "))
	}
	fmt.Fprintf(&buf, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", subject))
	fmt.Fprintf(&buf, "Date: %s\r\n", now.Format(time.RFC1123Z))
	// 允许调用方经 extra 注入 Message-ID(群发单显/邮件追踪需外部关联),注入后不再重复写入
	mid := fmt.Sprintf("<%d.%d@%s>", now.UnixNano(), now.Unix(), hostname)
	if v, ok := extra["Message-ID"]; ok && v != "" {
		mid = v
	}
	fmt.Fprintf(&buf, "Message-ID: %s\r\n", mid)
	fmt.Fprintf(&buf, "MIME-Version: 1.0\r\n")
	for k, v := range extra {
		if k != "" && v != "" && !strings.EqualFold(k, "Message-ID") {
			fmt.Fprintf(&buf, "%s: %s\r\n", k, v)
		}
	}

	if len(files) == 0 {
		if htmlBody != "" {
			fmt.Fprintf(&buf, "Content-Type: text/html; charset=utf-8\r\n")
		} else {
			fmt.Fprintf(&buf, "Content-Type: text/plain; charset=utf-8\r\n")
		}
		fmt.Fprintf(&buf, "Content-Transfer-Encoding: 8bit\r\n\r\n")
		if htmlBody != "" {
			buf.WriteString(htmlBody)
		} else {
			buf.WriteString(textBody)
		}
		buf.WriteString("\r\n")
		return buf.Bytes(), nil
	}

	// multipart/mixed:正文 alternative + 附件
	fmt.Fprintf(&buf, "Content-Type: multipart/mixed; boundary=%q\r\n\r\n", mimeBoundary)
	boundary := mimeBoundary
	buf.WriteString("--" + boundary + "\r\n")
	if htmlBody != "" {
		fmt.Fprintf(&buf, "Content-Type: multipart/alternative; boundary=%q\r\n\r\n", altBoundary)
		buf.WriteString("--" + altBoundary + "\r\n")
	}
	if htmlBody != "" {
		buf.WriteString("Content-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n")
		buf.WriteString(textBody)
		buf.WriteString("\r\n--" + altBoundary + "\r\n")
		buf.WriteString("Content-Type: text/html; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n")
		buf.WriteString(htmlBody)
		buf.WriteString("\r\n--" + altBoundary + "--\r\n")
	} else {
		buf.WriteString("Content-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n")
		buf.WriteString(textBody)
		buf.WriteString("\r\n")
	}

	for _, f := range files {
		buf.WriteString("\r\n--" + boundary + "\r\n")
		ct := f.ContentType
		if ct == "" {
			ct = "application/octet-stream"
		}
		// mime.FormatMediaType 对非 ASCII 文件名自动做 RFC 2231 编码
		buf.WriteString("Content-Type: " + mime.FormatMediaType(ct, map[string]string{"name": f.Filename}) + "\r\n")
		buf.WriteString("Content-Disposition: " + mime.FormatMediaType("attachment", map[string]string{"filename": f.Filename}) + "\r\n")
		fmt.Fprintf(&buf, "Content-Transfer-Encoding: base64\r\n\r\n")
		enc := base64.NewEncoder(base64.StdEncoding, &buf)
		if _, err := enc.Write(f.Content); err != nil {
			return nil, err
		}
		enc.Close()
		buf.WriteString("\r\n")
	}
	buf.WriteString("--" + boundary + "--\r\n")
	return buf.Bytes(), nil
}

// AttachmentFile 是构造邮件时的一个附件。
type AttachmentFile struct {
	Filename    string
	ContentType string
	Content     []byte
}

// BuildForwardMessage 构造转发邮件:新正文 + 原邮件内嵌为 message/rfc822 附件。
// 按 RFC 标准做法内嵌原始邮件,转发时完整保留原附件。
// extra 为额外头部(如回执/紧急/追踪),可为 nil;keepBcc 为 true 时把密送地址写入 Bcc 头(仅用于发件人 Sent 副本;投递用副本必须传 false)。
func BuildForwardMessage(subject, from string, to, cc, bcc []string, textBody, htmlBody string,
	original []byte, hostname string, extra map[string]string, keepBcc bool) ([]byte, error) {
	var buf bytes.Buffer
	now := time.Now()
	fmt.Fprintf(&buf, "From: %s\r\n", from)
	fmt.Fprintf(&buf, "To: %s\r\n", strings.Join(to, ", "))
	if len(cc) > 0 {
		fmt.Fprintf(&buf, "Cc: %s\r\n", strings.Join(cc, ", "))
	}
	if keepBcc && len(bcc) > 0 {
		fmt.Fprintf(&buf, "Bcc: %s\r\n", strings.Join(bcc, ", "))
	}
	fmt.Fprintf(&buf, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", subject))
	fmt.Fprintf(&buf, "Date: %s\r\n", now.Format(time.RFC1123Z))
	// 允许调用方经 extra 注入 Message-ID(群发单显/邮件追踪需外部关联),注入后不再重复写入
	mid := fmt.Sprintf("<%d.%d@%s>", now.UnixNano(), now.Unix(), hostname)
	if v, ok := extra["Message-ID"]; ok && v != "" {
		mid = v
	}
	fmt.Fprintf(&buf, "Message-ID: %s\r\n", mid)
	fmt.Fprintf(&buf, "MIME-Version: 1.0\r\n")
	for k, v := range extra {
		if k != "" && v != "" && !strings.EqualFold(k, "Message-ID") {
			fmt.Fprintf(&buf, "%s: %s\r\n", k, v)
		}
	}
	fmt.Fprintf(&buf, "Content-Type: multipart/mixed; boundary=%q\r\n\r\n", fwdBoundary)
	boundary := fwdBoundary

	// 正文 alternative 段
	buf.WriteString("--" + boundary + "\r\n")
	if htmlBody != "" {
		fmt.Fprintf(&buf, "Content-Type: multipart/alternative; boundary=%q\r\n\r\n", altBoundary)
		buf.WriteString("--" + altBoundary + "\r\n")
	}
	if htmlBody != "" {
		buf.WriteString("Content-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n")
		buf.WriteString(textBody)
		buf.WriteString("\r\n--" + altBoundary + "\r\n")
		buf.WriteString("Content-Type: text/html; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n")
		buf.WriteString(htmlBody)
		buf.WriteString("\r\n--" + altBoundary + "--\r\n")
	} else {
		buf.WriteString("Content-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n")
		buf.WriteString(textBody)
		buf.WriteString("\r\n")
	}

	// 原邮件内嵌(message/rfc822,base64 编码避免边界冲突)
	buf.WriteString("\r\n--" + boundary + "\r\n")
	buf.WriteString("Content-Type: message/rfc822\r\n")
	buf.WriteString("Content-Disposition: attachment; filename=\"Forwarded.eml\"\r\n")
	buf.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
	enc := base64.NewEncoder(base64.StdEncoding, &buf)
	if _, err := enc.Write(original); err != nil {
		return nil, err
	}
	enc.Close()
	buf.WriteString("\r\n--" + boundary + "--\r\n")
	return buf.Bytes(), nil
}

// AddThreadHeaders 向构造好的邮件头部区末尾追加 In-Reply-To 与 References,
// 使回复邮件进入同一会话链(供会话视图使用)。无 In-Reply-To 时原样返回。
func AddThreadHeaders(data []byte, inReplyTo, references string) []byte {
	if inReplyTo == "" {
		return data
	}
	// 防御邮件头注入:剥离 CR/LF,限制长度(RFC 5322 msg-id 不超过约 998 字符)
	inReplyTo = sanitizeHeaderValue(inReplyTo)
	references = sanitizeHeaderValue(references)
	extra := "In-Reply-To: " + inReplyTo + "\r\n"
	if references != "" {
		extra += "References: " + references + "\r\n"
	}
	for _, sep := range [][]byte{[]byte("\r\n\r\n"), []byte("\n\n")} {
		if idx := bytes.Index(data, sep); idx >= 0 {
			out := make([]byte, 0, len(data)+len(extra))
			out = append(out, data[:idx]...)
			out = append(out, extra...)
			out = append(out, data[idx:]...)
			return out
		}
	}
	return data
}

// sanitizeHeaderValue 清洗拼入邮件头的用户输入:剥离 CR/LF(防头注入)
// 并截断到合理长度(防超长头)。
func sanitizeHeaderValue(v string) string {
	v = strings.ReplaceAll(strings.ReplaceAll(v, "\r", ""), "\n", "")
	if len(v) > 512 {
		v = v[:512]
	}
	return v
}

const mimeBoundary = "mawt-msg-boundary-7f3a"
const altBoundary = "mawt-alt-boundary-9c2e"
const fwdBoundary = "mawt-fwd-boundary-5b1e"

// SanitizeFilename 清理文件名:去掉路径与危险字符,保留显示名。
func SanitizeFilename(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if name == "." || name == "/" || name == "" {
		return "attachment"
	}
	return name
}
// Snippet 生成列表摘要:纯文本去空白后截断到 200 字符。
func Snippet(body string) string {
	body = strings.TrimSpace(body)
	if len(body) > 200 {
		return body[:200] + "…"
	}
	return body
}

// MessageIDOrDefault 返回 MessageID,空时用时间戳生成一个。
func MessageIDOrDefault(mid string, hostname string) string {
	if mid != "" {
		return mid
	}
	return time.Now().Format("20060102.150405.000") + "@" + hostname
}
