// Package dkim 实现 RFC 6376 DKIM 签名(rsa-sha256, relaxed/relaxed 规范化)。
// 仅用于对出站邮件添加 DKIM-Signature 头;校验由接收方服务器完成。
package dkim

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// defaultHeaders 签名覆盖的头部集合(按 h= 标签顺序,缺失的跳过;from 必签)。
var defaultHeaders = []string{"from", "to", "subject", "date", "message-id"}

// Signer 使用 RSA 私钥对邮件做 DKIM 签名。
type Signer struct {
	domain   string
	selector string
	key      *rsa.PrivateKey
}

// New 创建签名器。selector 与私钥由 mawtctl dkim-gen 生成。
func New(domain, selector string, key *rsa.PrivateKey) *Signer {
	return &Signer{domain: strings.ToLower(domain), selector: selector, key: key}
}

// ParsePrivateKey 解析 PEM 编码的 PKCS#8/PKCS#1 RSA 私钥。
func ParsePrivateKey(pemData []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(pemData)
	if block == nil {
		return nil, errors.New("无法解析 PEM 数据")
	}
	if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		if rk, ok := key.(*rsa.PrivateKey); ok {
			return rk, nil
		}
		return nil, errors.New("私钥不是 RSA 类型")
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	return nil, errors.New("私钥既不是 PKCS#8 也不是 PKCS#1 格式")
}

// Sign 在 data 的头部区插入 DKIM-Signature 头,返回新邮件字节。
// 邮件已带 DKIM-Signature 时返回原样,避免重复签名。
func (s *Signer) Sign(data []byte) ([]byte, error) {
	if bytes.Contains(data, []byte("\nDKIM-Signature:")) || bytes.HasPrefix(data, []byte("DKIM-Signature:")) {
		return data, nil
	}
	header, body := splitMessage(data)
	fields := parseHeaderFields(header)
	if len(fields) == 0 {
		return nil, errors.New("邮件没有头部")
	}

	// 按 h 顺序收集存在的头部实例(含重复实例)
	var hList []string
	var canon [][]byte
	for _, name := range defaultHeaders {
		instances := fields[name]
		if len(instances) == 0 {
			continue
		}
		hList = append(hList, name)
		for _, raw := range instances {
			canon = append(canon, canonicalHeaderField(raw))
		}
	}
	if len(hList) == 0 {
		return nil, errors.New("邮件缺少 from 头,无法签名")
	}

	bodyHash := sha256.Sum256(canonicalizeBodyRelaxed(body))
	bh := base64.StdEncoding.EncodeToString(bodyHash[:])

	sigHeader := fmt.Sprintf("DKIM-Signature: v=1; a=rsa-sha256; c=relaxed/relaxed; d=%s; s=%s; t=%d; h=%s; bh=%s; b=",
		s.domain, s.selector, time.Now().Unix(), strings.Join(hList, ":"), bh)

	// 签名输入 = 规范化头部(CRLF 结尾)+ 规范化签名头(CRLF 结尾)+ bh= 行
	var input bytes.Buffer
	for _, c := range canon {
		input.Write(c)
		input.WriteString("\r\n")
	}
	input.Write(canonicalHeaderField([]byte(sigHeader)))
	input.WriteString("\r\nbh=")
	input.WriteString(bh)
	input.WriteString("\r\n")

	digest := sha256.Sum256(input.Bytes())
	sig, err := rsa.SignPKCS1v15(rand.Reader, s.key, crypto.SHA256, digest[:])
	if err != nil {
		return nil, fmt.Errorf("RSA 签名失败: %w", err)
	}

	finalHeader := sigHeader + base64.StdEncoding.EncodeToString(sig)
	out := make([]byte, 0, len(finalHeader)+2+len(data))
	out = append(out, finalHeader...)
	out = append(out, '\r', '\n')
	out = append(out, data...)
	return out, nil
}

// Verify 校验邮件中第一条 DKIM-Signature 头(pub 为对应公钥)。供测试与自检使用。
func Verify(data []byte, pub *rsa.PublicKey) error {
	header, body := splitMessage(data)
	fields := parseHeaderFields(header)
	raw, ok := fields["dkim-signature"]
	if !ok || len(raw) == 0 {
		return errors.New("邮件缺少 DKIM-Signature 头")
	}
	// 只使用第一个签名头(原始行可能被折叠,拼接回完整行)
	sigHeader := canonicalHeaderField(raw[0])

	tags, err := parseTags(sigHeader)
	if err != nil {
		return err
	}
	hList := strings.FieldsFunc(tags["h"], func(r rune) bool { return r == ':' })
	b64Sig := tags["b"]
	if b64Sig == "" {
		return errors.New("签名头缺少 b 标签")
	}

	// 重建签名输入:按 h 顺序规范化各头 + 规范化签名头(b 置空)+ 重新计算的 bh= 行
	// (必须重新计算 body hash:正文被篡改时输入随之变化,签名校验才会失败)
	bodyHash := sha256.Sum256(canonicalizeBodyRelaxed(body))
	var input bytes.Buffer
	for _, name := range hList {
		instances, ok := fields[strings.ToLower(strings.TrimSpace(name))]
		if !ok || len(instances) == 0 {
			return fmt.Errorf("签名头部 %s 缺失", name)
		}
		for _, rawLine := range instances {
			input.Write(canonicalHeaderField(rawLine))
			input.WriteString("\r\n")
		}
	}
	canonSig := bytes.Replace(sigHeader, []byte("; b="+b64Sig), []byte("; b="), 1)
	canonSig = bytes.Replace(canonSig, []byte(";b="+b64Sig), []byte(";b="), 1)
	input.Write(canonSig)
	input.WriteString("\r\nbh=")
	input.WriteString(base64.StdEncoding.EncodeToString(bodyHash[:]))
	input.WriteString("\r\n")

	digest := sha256.Sum256(input.Bytes())
	sig, err := base64.StdEncoding.DecodeString(b64Sig)
	if err != nil {
		return fmt.Errorf("b 值不是合法 base64: %w", err)
	}
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sig); err != nil {
		return fmt.Errorf("签名校验失败: %w", err)
	}
	return nil
}

// splitMessage 分割头部与正文,返回头部字节与正文字节。
func splitMessage(data []byte) ([]byte, []byte) {
	// 标准 \r\n\r\n;也兼容裸 \n\n
	for _, sep := range [][]byte{[]byte("\r\n\r\n"), []byte("\n\n")} {
		if idx := bytes.Index(data, sep); idx >= 0 {
			return data[:idx], data[idx+len(sep):]
		}
	}
	return data, nil
}

// headerField 是一个头部字段,raw 为原始行(已去除行尾 CRLF),含续行。
type headerField struct {
	name string
	raw  []byte
}

// parseHeaderFields 解析头部为字段名 → 原始行列表(续行合并到所属字段)。
func parseHeaderFields(header []byte) map[string][][]byte {
	result := make(map[string][][]byte)
	lines := bytes.Split(header, []byte("\r\n"))
	if len(lines) == 1 {
		lines = bytes.Split(header, []byte("\n"))
	}
	var cur []byte
	var curName string
	flush := func() {
		if cur != nil {
			result[curName] = append(result[curName], cur)
			cur = nil
		}
	}
	for _, line := range lines {
		if len(line) == 0 {
			flush()
			continue
		}
		if line[0] == ' ' || line[0] == '\t' {
			// 续行:附加到当前字段
			if cur != nil {
				cur = append(cur, '\n')
				cur = append(cur, line...)
			}
			continue
		}
		flush()
		idx := bytes.IndexByte(line, ':')
		if idx <= 0 {
			continue // 畸形行,忽略
		}
		curName = strings.ToLower(string(line[:idx]))
		cur = append([]byte(nil), line...)
	}
	flush()
	return result
}

// canonicalHeaderField 对单个头部字段做 relaxed 规范化:
// 折叠续行与所有空白序列为单个空格,名字转小写,值去首尾空白。
func canonicalHeaderField(raw []byte) []byte {
	idx := bytes.IndexByte(raw, ':')
	if idx <= 0 {
		return nil
	}
	name := strings.ToLower(string(raw[:idx]))
	value := foldWhitespace(raw[idx+1:])
	value = bytes.TrimSpace(value)
	out := make([]byte, 0, len(name)+len(value)+2)
	out = append(out, name...)
	out = append(out, ':')
	out = append(out, value...)
	return out
}

// foldWhitespace 把所有空白序列(空格/Tab/换行)压缩为单个空格。
func foldWhitespace(b []byte) []byte {
	out := make([]byte, 0, len(b))
	space := false
	for _, c := range b {
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			space = true
			continue
		}
		if space {
			out = append(out, ' ')
			space = false
		}
		out = append(out, c)
	}
	if space {
		out = append(out, ' ')
	}
	return out
}

// canonicalizeBodyRelaxed 对正文做 relaxed 规范化:
// 每行去行尾空白;删除末尾空行;非空正文以 CRLF 结尾。
func canonicalizeBodyRelaxed(body []byte) []byte {
	lines := bytes.Split(body, []byte("\n"))
	// 定位最后一个非空行(去除行尾空白后仍有内容)
	lastNonEmpty := -1
	for i, line := range lines {
		if len(bytes.TrimRight(line, " \t\r")) > 0 {
			lastNonEmpty = i
		}
	}
	if lastNonEmpty < 0 {
		return nil
	}
	var out []byte
	for i := 0; i <= lastNonEmpty; i++ {
		out = append(out, bytes.TrimRight(lines[i], " \t\r")...)
		out = append(out, '\r', '\n')
	}
	return out
}

// parseTags 解析 DKIM-Signature 头的标签字典(v=1; a=...; b=...)。
func parseTags(line []byte) (map[string]string, error) {
	tags := make(map[string]string)
	body := line
	if idx := bytes.IndexByte(body, ':'); idx >= 0 {
		body = body[idx+1:]
	}
	for _, part := range bytes.Split(body, []byte(";")) {
		part = bytes.TrimSpace(part)
		if len(part) == 0 {
			continue
		}
		eq := bytes.IndexByte(part, '=')
		if eq <= 0 {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(string(part[:eq])))
		value := strings.TrimSpace(string(part[eq+1:]))
		value = strings.Trim(value, `"`)
		tags[name] = value
	}
	if _, ok := tags["v"]; !ok {
		return nil, errors.New("DKIM 头缺少 v 标签")
	}
	return tags, nil
}

// generateKey 生成 RSA 2048 私钥并编码为 PKCS#8 PEM(供 mawtctl 使用)。
func generateKey(bits int) (*rsa.PrivateKey, []byte, error) {
	key, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		return nil, nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	pemData := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	return key, pemData, nil
}

// PublicKeyTXT 生成 DNS TXT 记录值(p 标签为 PKIX 公钥 base64)。
func PublicKeyTXT(pub *rsa.PublicKey) (string, error) {
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return "", err
	}
	return "v=DKIM1; k=rsa; p=" + base64.StdEncoding.EncodeToString(der), nil
}

// dkimDNSName 返回 DKIM DNS 记录名: <selector>._domainkey.<domain>
func dkimDNSName(selector, domain string) string {
	return selector + "._domainkey." + domain
}

// usage 辅助:供 mawtctl 生成密钥时输出 DNS 记录。
func (s *Signer) DNSRecord() (string, string, error) {
	txt, err := PublicKeyTXT(&s.key.PublicKey)
	if err != nil {
		return "", "", err
	}
	return dkimDNSName(s.selector, s.domain), txt, nil
}

// GenerateKey 供 mawtctl dkim-gen 使用:生成私钥 PEM 与 DNS TXT 记录。
func GenerateKey(domain, selector string, bits int, outPath string) (dnsName, dnsTXT string, err error) {
	key, pemData, err := generateKey(bits)
	if err != nil {
		return "", "", err
	}
	if err := writeFile(outPath, pemData); err != nil {
		return "", "", err
	}
	s := New(domain, selector, key)
	dnsName, dnsTXT, err = s.DNSRecord()
	return dnsName, dnsTXT, err
}

// BestEffortKeyID 仅用于日志;返回密钥指纹前 8 位。
func BestEffortKeyID(pub *rsa.PublicKey) string {
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return "?"
	}
	sum := sha256.Sum256(der)
	return fmt.Sprintf("%x", sum[:4])
}

// 内部小工具:写文件(供 GenerateKey 复用)。
func writeFile(path string, data []byte) error {
	return os.WriteFile(path, data, 0o600)
}
