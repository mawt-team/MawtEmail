// Package dmarc 实现 DMARC(RFC 7486)入站校验:查询发件域的 DMARC 策略,
// 结合 SPF/DKIM 对齐结果评估,生成 Authentication-Results 头供收信时附加。
package dmarc

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/mawtemail/mawtemail/internal/spf"
)

// Record 是解析后的 DMARC 策略记录。
type Record struct {
	Policy    string // p= none / quarantine / reject
	SubPolicy string // sp=(子域策略,默认同 p)
	ADKIM     string // r(relaxed,默认)/ s(strict)
	ASPF      string // r(relaxed,默认)/ s(strict)
	Rua       string // rua=(聚合报告接收地址,逗号分隔)
	Pct       int    // pct=(采样百分比,1-100;缺失按 100)
}

// Resolver 抽象 DNS TXT 查询能力,便于测试注入。
type Resolver interface {
	LookupTXT(ctx context.Context, name string) ([]string, error)
	LookupMX(ctx context.Context, name string) ([]*net.MX, error)
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

// Parse 解析单条 v=DMARC1 记录文本。
func Parse(txt string) (*Record, error) {
	parts := strings.Split(txt, ";")
	if len(parts) == 0 {
		return nil, fmt.Errorf("空 DMARC 记录")
	}
	if strings.TrimSpace(parts[0]) != "v=DMARC1" {
		return nil, fmt.Errorf("非 DMARC 记录: %q", txt)
	}
	rec := &Record{Policy: "none", ADKIM: "r", ASPF: "r", Pct: 100}
	for _, p := range parts[1:] {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		kv := strings.SplitN(p, "=", 2)
		if len(kv) != 2 {
			continue
		}
		key, val := strings.TrimSpace(kv[0]), strings.TrimSpace(kv[1])
		switch key {
		case "p":
			rec.Policy = val
		case "sp":
			rec.SubPolicy = val
		case "adkim":
			rec.ADKIM = val
		case "aspf":
			rec.ASPF = val
		case "rua":
			rec.Rua = val
		case "pct":
			if n, err := strconv.Atoi(val); err == nil && n > 0 {
				if n > 100 {
					n = 100
				}
				rec.Pct = n
			}
		}
	}
	return rec, nil
}

// Lookup 查询域的 DMARC 记录:先 _dmarc.<domain>,无记录时回退到组织域。
// 返回记录与命中的域;无记录返回 (nil, "", nil)。
func Lookup(ctx context.Context, r Resolver, domain string) (*Record, string, error) {
	domain = strings.ToLower(strings.TrimSpace(domain))
	candidates := []string{"_dmarc." + domain}
	if org := organizationalDomain(domain); org != domain {
		candidates = append(candidates, "_dmarc."+org)
	}
	for _, name := range candidates {
		txts, err := r.LookupTXT(ctx, name)
		if err != nil {
			continue
		}
		for _, t := range txts {
			t = strings.TrimSpace(t)
			if !strings.HasPrefix(t, "v=DMARC1") {
				continue
			}
			rec, perr := Parse(t)
			if perr != nil {
				continue
			}
			matched := strings.TrimPrefix(name, "_dmarc.")
			return rec, matched, nil
		}
	}
	return nil, "", nil
}

// organizationalDomain 简化组织域:取最后两段(如 a.b.example.com → example.com)。
func organizationalDomain(d string) string {
	d = strings.TrimSuffix(d, ".")
	parts := strings.Split(d, ".")
	if len(parts) <= 2 {
		return d
	}
	return strings.Join(parts[len(parts)-2:], ".")
}

// aligned 判断两个域是否对齐;relaxed 为组织域相同,strict 为完全相同。
func aligned(a, b string, relaxed bool) bool {
	a = strings.ToLower(strings.TrimSuffix(a, "."))
	b = strings.ToLower(strings.TrimSuffix(b, "."))
	if relaxed {
		return organizationalDomain(a) == organizationalDomain(b)
	}
	return a == b
}

// Result 是一次 DMARC 评估结果。
type Result struct {
	Pass        bool
	Policy      string // 命中的策略
	Domain      string // DMARC 记录域
	AlignedSPF  bool
	AlignedDKIM bool
}

// domainOf 提取邮箱地址的域名;无 @ 时原样返回(视为已是域)。
func domainOf(addr string) string {
	at := strings.LastIndex(addr, "@")
	if at <= 0 || at >= len(addr)-1 {
		return strings.ToLower(strings.TrimSpace(addr))
	}
	return strings.ToLower(addr[at+1:])
}

// Evaluate 基于 SPF/DKIM 结果与对齐规则评估 DMARC。
// envelopeFrom 可为完整邮箱或域,内部统一取域后做对齐。
// dkimPass/dkimDomain 为入站 DKIM 校验结果;dkimDomain 空时视为无签名,不参与对齐。
func Evaluate(rec *Record, dmarcDomain string, spfPass bool, envelopeFrom, fromDomain string,
	dkimPass bool, dkimDomain string) Result {
	fromDom := domainOf(fromDomain)
	spfAligned := aligned(domainOf(envelopeFrom), fromDom, rec.ASPF != "s")
	dkimAligned := dkimDomain != "" && aligned(dkimDomain, fromDom, rec.ADKIM != "s")
	pass := (spfPass && spfAligned) || (dkimPass && dkimAligned)
	policy := rec.Policy
	if rec.SubPolicy != "" && organizationalDomain(fromDom) != fromDom {
		policy = rec.SubPolicy // 子域用 sp=
	}
	return Result{Pass: pass, Policy: policy, Domain: dmarcDomain, AlignedSPF: spfAligned, AlignedDKIM: dkimAligned}
}

// Check 综合 SPF + DKIM + DMARC,返回 Authentication-Results 头的值部分;
// 无 DMARC 记录时返回空串(不附加头)。dkimPass/dkimDomain 为入站 DKIM 校验结果。
func Check(ctx context.Context, r Resolver, clientIP net.IP, envelopeFrom, fromDomain string,
	dkimPass bool, dkimDomain string) string {
	rec, dmarcDomain, err := Lookup(ctx, r, fromDomain)
	if err != nil || rec == nil {
		return ""
	}
	envDomain := domainOf(envelopeFrom)
	spfRes := spf.Check(ctx, clientIP, envDomain, r)
	spfPass := spfRes.State == spf.StatePass
	res := Evaluate(rec, dmarcDomain, spfPass, envelopeFrom, fromDomain, dkimPass, dkimDomain)

	verdict := "fail"
	if res.Pass {
		verdict = "pass"
	}
	parts := []string{
		fmt.Sprintf("dmarc=%s (policy=%s, header.from=%s)", verdict, res.Policy, fromDomain),
		fmt.Sprintf("spf=%s smtp.mailfrom=%s", strings.ToLower(string(spfRes.State)), envelopeFrom),
	}
	if dkimDomain != "" {
		dkimVerdict := "fail"
		if dkimPass {
			dkimVerdict = "pass"
		}
		parts = append(parts, fmt.Sprintf("dkim=%s header.d=%s", dkimVerdict, dkimDomain))
	}
	return strings.Join(parts, "; ")
}

// PolicyAction 返回命中策略的处置动作:reject / quarantine / none。
// 仅当 SPF 与 DKIM 均未通过时才执行策略;否则返回 none。
func PolicyAction(res Result) string {
	if res.Pass {
		return "none"
	}
	if res.Policy == "reject" {
		return "reject"
	}
	if res.Policy == "quarantine" {
		return "quarantine"
	}
	return "none"
}
