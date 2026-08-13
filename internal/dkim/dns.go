package dkim

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"strings"
)

// Resolver 抽象 DNS TXT 查询能力,便于测试注入。
type Resolver interface {
	LookupTXT(ctx context.Context, name string) ([]string, error)
}

// Result 是一次入站 DKIM 校验结果。
type Result struct {
	Domain string // 签名域(d= 标签),无签名头时为空
	Pass   bool
	Err    error
}

// VerifyWithDNS 校验邮件中第一条 DKIM-Signature 头:
// 解析 d=/s= 标签 → DNS 查询 <s>._domainkey.<d> 的 TXT 记录 → 提取 p= 公钥 → 验证签名。
// 邮件无 DKIM 签名头时返回零值 Result(不视为失败)。
func VerifyWithDNS(ctx context.Context, resolver Resolver, data []byte) (Result, error) {
	header, _ := splitMessage(data)
	fields := parseHeaderFields(header)
	raw, ok := fields["dkim-signature"]
	if !ok || len(raw) == 0 {
		return Result{}, nil
	}
	sigHeader := canonicalHeaderField(raw[0])
	tags, err := parseTags(sigHeader)
	if err != nil {
		return Result{Err: err}, nil
	}
	domain := strings.ToLower(strings.TrimSpace(tags["d"]))
	selector := strings.ToLower(strings.TrimSpace(tags["s"]))
	if domain == "" || selector == "" {
		return Result{Err: errors.New("DKIM 头缺少 d 或 s 标签")}, nil
	}
	name := selector + "._domainkey." + domain
	txts, err := resolver.LookupTXT(ctx, name)
	if err != nil {
		return Result{Domain: domain, Err: fmt.Errorf("查询 %s: %w", name, err)}, nil
	}
	for _, t := range txts {
		pub, perr := publicKeyFromTXT(t)
		if perr != nil {
			continue
		}
		if verr := Verify(data, pub); verr == nil {
			return Result{Domain: domain, Pass: true}, nil
		}
	}
	return Result{Domain: domain, Err: errors.New("DKIM 签名校验失败")}, nil
}

// publicKeyFromTXT 从 DKIM TXT 记录文本中解析 p= 标签为 RSA 公钥。
// 忽略 v=/k= 等无关标签;缺少 p= 或 p= 为空(撤销标记)时返回错误。
func publicKeyFromTXT(txt string) (*rsa.PublicKey, error) {
	tags := map[string]string{}
	for _, part := range strings.Split(txt, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		eq := strings.IndexByte(part, '=')
		if eq <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(part[:eq]))
		val := strings.Trim(strings.TrimSpace(part[eq+1:]), `"`)
		tags[key] = val
	}
	p := tags["p"]
	if p == "" || p == "0" {
		return nil, errors.New("DKIM TXT 记录缺少 p 标签")
	}
	der, err := base64.StdEncoding.DecodeString(p)
	if err != nil {
		return nil, fmt.Errorf("解析 p 值: %w", err)
	}
	pub, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, fmt.Errorf("解析公钥: %w", err)
	}
	rk, ok := pub.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("DKIM 公钥不是 RSA 类型")
	}
	return rk, nil
}

type systemResolver struct{}

func (systemResolver) LookupTXT(ctx context.Context, name string) ([]string, error) {
	return net.DefaultResolver.LookupTXT(ctx, name)
}

// NewDefaultResolver 返回使用系统 DNS 的解析器(与 spf/dmarc 模块同一模式)。
func NewDefaultResolver() Resolver { return systemResolver{} }
