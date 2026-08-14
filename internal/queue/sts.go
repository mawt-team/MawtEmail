package queue

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// mtaSTSPolicy 是解析后的 MTA-STS 策略(RFC 8461)。
type mtaSTSPolicy struct {
	Mode   string
	MX     []string
	MaxAge int64
}

// mtaSTSRecord parses the RFC 8461 discovery TXT record and returns its id.
func mtaSTSRecord(txt string) (string, error) {
	version, id := "", ""
	for _, part := range strings.Split(txt, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(kv[0])) {
		case "v":
			version = strings.TrimSpace(kv[1])
		case "id":
			id = strings.TrimSpace(kv[1])
		}
	}
	if !strings.EqualFold(version, "STSv1") {
		return "", errors.New("非 MTA-STS 记录")
	}
	if id == "" || len(id) > 32 {
		return "", errors.New("MTA-STS 策略 id 无效")
	}
	return id, nil
}

func parseMTASTSPolicy(body []byte) (*mtaSTSPolicy, error) {
	p := &mtaSTSPolicy{}
	version := ""
	maxAgeSet := false
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			return nil, errors.New("MTA-STS 策略行格式无效")
		}
		key, value = strings.ToLower(strings.TrimSpace(key)), strings.TrimSpace(value)
		switch key {
		case "version":
			version = value
		case "mode":
			p.Mode = strings.ToLower(value)
		case "mx":
			if value != "" {
				p.MX = append(p.MX, value)
			}
		case "max_age":
			if _, err := fmt.Sscanf(value, "%d", &p.MaxAge); err != nil {
				return nil, errors.New("MTA-STS max_age 无效")
			}
			maxAgeSet = true
		}
	}
	if !strings.EqualFold(version, "STSv1") {
		return nil, errors.New("MTA-STS 策略版本无效")
	}
	if p.Mode != "enforce" && p.Mode != "testing" && p.Mode != "none" {
		return nil, errors.New("MTA-STS 策略模式无效")
	}
	if !maxAgeSet || p.MaxAge < 0 || (p.Mode != "none" && len(p.MX) == 0) {
		return nil, errors.New("MTA-STS 策略内容不完整")
	}
	return p, nil
}

// httpClient 用于获取 MTA-STS 策略文件(测试可替换)。
// 禁止跟随重定向,防止被引导到非预期地址(SSRF 缓解)。
var httpClient = &http.Client{
	Timeout:       5 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// fetchMTASTSPolicy 获取并解析 MTA-STS 策略文件(尽力而为,失败返回 nil)。
func fetchMTASTSPolicy(ctx context.Context, domain string) *mtaSTSPolicy {
	// 1. 查询 TXT 记录确定模式
	txts, err := net.DefaultResolver.LookupTXT(ctx, "_mta-sts."+domain)
	if err != nil {
		return nil
	}
	id := ""
	for _, t := range txts {
		if parsedID, err := mtaSTSRecord(t); err == nil {
			id = parsedID
			break
		}
	}
	if id == "" {
		return nil // 无策略或显式 none:不强制
	}

	// 2. 获取策略文件 https://mta-sts.<domain>/.well-known/mta-sts.txt
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://mta-sts."+domain+"/.well-known/mta-sts.txt", nil)
	if err != nil {
		return nil
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil // 策略不可达:尽力而为,不阻断投递
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return nil
	}
	p, err := parseMTASTSPolicy(body)
	if err != nil || p.Mode == "none" {
		return nil
	}
	return p
}

// allows 判断主机是否在策略允许的 MX 列表内(支持 * 通配)。
func (p *mtaSTSPolicy) allows(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if len(p.MX) == 0 {
		return false // 策略文件无 mx 行时按 RFC 8461 视为失败
	}
	for _, mx := range p.MX {
		mx = strings.ToLower(strings.TrimSuffix(mx, "."))
		if mx == host {
			return true
		}
		if rest, ok := strings.CutPrefix(mx, "*."); ok {
			if strings.HasSuffix(host, "."+rest) {
				return true
			}
		}
	}
	return false
}

// tlsaRecord 是解析后的 DANE TLSA 记录(RFC 6698)。
type tlsaRecord struct {
	MatchType int    // 3=精确匹配, 2=CA 约束
	Selector  int    // 1=SPKI, 2=证书
	Digest    []byte // SHA-256 摘要
}

// lookupTLSA 查询 _25._tcp.<mxHost> 的 TLSA 记录。
func lookupTLSA(ctx context.Context, mxHost string) (*tlsaRecord, error) {
	_ = ctx
	_ = mxHost
	return nil, errors.New("TLSA lookup unavailable without a DNSSEC-capable resolver")
}

// verifyTLSA 用 TLSA 摘要校验证书链(首个证书或其 SPKI)。
func verifyTLSA(rawCerts [][]byte, tsa *tlsaRecord) error {
	if len(rawCerts) == 0 {
		return errors.New("TLS 未提供证书")
	}
	cert, err := x509.ParseCertificate(rawCerts[0])
	if err != nil {
		return fmt.Errorf("解析证书: %w", err)
	}
	data := cert.Raw
	if tsa.Selector == 1 { // SPKI 摘要
		data = cert.RawSubjectPublicKeyInfo
	}
	sum := sha256.Sum256(data)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), hex.EncodeToString(tsa.Digest)) {
		return errors.New("TLSA 指纹不匹配")
	}
	return nil
}
