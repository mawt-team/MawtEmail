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
	Mode string   // enforce / testing / none
	MX   []string // 允许的 MX 主机(支持 *.example.com 通配)
}

// mtaSTSRecord 解析 _mta-sts.<domain> TXT 记录,返回模式。
// 记录格式:v=STSv1; id=<id>; mode=enforce|testing|none
func mtaSTSRecord(txt string) (string, error) {
	mode := ""
	for _, part := range strings.Split(txt, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(kv[0]), "mode") {
			mode = strings.ToLower(strings.TrimSpace(kv[1]))
		}
	}
	if !strings.HasPrefix(strings.ToLower(txt), "v=stsv1") {
		return "", errors.New("非 MTA-STS 记录")
	}
	switch mode {
	case "enforce", "testing", "none":
		return mode, nil
	default:
		return "", fmt.Errorf("未知的 MTA-STS 模式: %q", mode)
	}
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
	mode := ""
	for _, t := range txts {
		if m, err := mtaSTSRecord(t); err == nil {
			mode = m
			break
		}
	}
	if mode == "" || mode == "none" {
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
	p := &mtaSTSPolicy{Mode: mode}
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if v, ok := strings.CutPrefix(line, "mx:"); ok {
			mx := strings.TrimSpace(v)
			if mx != "" {
				p.MX = append(p.MX, mx)
			}
		}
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
	txts, err := net.DefaultResolver.LookupTXT(ctx, "_25._tcp."+mxHost)
	if err != nil || len(txts) == 0 {
		return nil, errors.New("无 TLSA 记录")
	}
	for _, t := range txts {
		fields := strings.Fields(t)
		if len(fields) != 4 {
			continue
		}
		var usage, sel, match int
		if _, err := fmt.Sscanf(fields[0]+" "+fields[1]+" "+fields[2], "%d %d %d", &usage, &sel, &match); err != nil {
			continue
		}
		if usage != 3 && usage != 2 {
			continue // 仅支持 DANE-EE(3)与 DANE-TA(2)
		}
		digest, err := hex.DecodeString(fields[3])
		if err != nil || len(digest) != sha256.Size {
			continue
		}
		return &tlsaRecord{MatchType: match, Selector: sel, Digest: digest}, nil
	}
	return nil, errors.New("无可用 TLSA 记录")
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
