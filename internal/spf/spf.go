// Package spf 实现 Sender Policy Framework(RFC 7208)发件方校验:
// 查询发件域的 SPF TXT 记录,按机制顺序判断连接 IP 是否被授权发信。
package spf

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
)

// State 是 SPF 校验结果状态(RFC 7208 §2.6)。
type State string

const (
	StateNone      State = "none"      // 无 SPF 记录
	StateNeutral   State = "neutral"   // 无匹配机制(默认中立)
	StatePass      State = "pass"      // + 匹配
	StateFail      State = "fail"      // - 匹配
	StateSoftFail  State = "softfail"  // ~ 匹配
	StateTempError State = "temperror" // DNS 暂时性错误
	StatePermError State = "permerror" // 记录语法/结构错误
)

// Result 是一次 SPF 校验的结果。
type Result struct {
	State       State
	Explanation string
}

// maxLookups 单次评估允许的 DNS 查询总数(RFC 7208 §4.6.4)。
const maxLookups = 10

// maxDepth include/redirect 递归最大深度,防止循环引用放大查询。
const maxDepth = 5

// Resolver 抽象 DNS 查询能力,便于测试注入。
type Resolver interface {
	LookupTXT(ctx context.Context, name string) ([]string, error)
	LookupMX(ctx context.Context, name string) ([]*net.MX, error)
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

// Check 校验 clientIP 是否为 fromDomain 的 SPF 策略授权发件方。
// fromDomain 是信封 MAIL FROM 的域名(不含 @),大小写不敏感。
func Check(ctx context.Context, clientIP net.IP, fromDomain string, r Resolver) Result {
	count := 0
	return check(ctx, clientIP, strings.ToLower(strings.TrimSpace(fromDomain)), r, 0, &count)
}

// check 评估单个域名的 SPF 记录。
func check(ctx context.Context, clientIP net.IP, domain string, r Resolver, depth int, count *int) Result {
	if depth > maxDepth {
		return Result{State: StatePermError, Explanation: "include/redirect 递归过深"}
	}
	records, err := r.LookupTXT(ctx, domain)
	*count++
	if *count > maxLookups {
		return Result{State: StatePermError, Explanation: "DNS 查询次数超过上限"}
	}
	if err != nil {
		return Result{State: StateTempError, Explanation: "DNS 查询失败: " + err.Error()}
	}

	// 找 v=spf1 记录;多条则按 RFC 视为 permerror
	spfRecord := ""
	for _, rec := range records {
		t := strings.TrimSpace(rec)
		if !strings.HasPrefix(strings.ToLower(t), "v=spf1") {
			continue
		}
		if spfRecord != "" {
			return Result{State: StatePermError, Explanation: "存在多条 SPF 记录"}
		}
		spfRecord = t
	}
	if spfRecord == "" {
		return Result{State: StateNone, Explanation: "无 SPF 记录"}
	}

	terms := strings.Fields(spfRecord)
	if len(terms) == 0 || !strings.EqualFold(terms[0], "v=spf1") {
		return Result{State: StatePermError, Explanation: "SPF 记录格式非法"}
	}

	redirect := ""
	for _, term := range terms[1:] {
		term = strings.TrimSpace(term)
		if term == "" {
			continue
		}
		// 修饰符:redirect / exp(exp 不影响结果)
		if strings.HasPrefix(term, "redirect=") {
			redirect = strings.TrimPrefix(term, "redirect=")
			continue
		}
		if strings.HasPrefix(term, "exp=") {
			continue
		}

		// 机制,可带限定符 + - ~ ?
		qualifier := byte('+')
		mechanism := term
		if len(term) > 1 && strings.IndexByte("+-~?", term[0]) >= 0 {
			qualifier = term[0]
			mechanism = term[1:]
		}

		matched, res := evalMechanism(ctx, clientIP, domain, mechanism, r, depth, count)
		if isTerminal(res.State) {
			return res
		}
		if matched {
			return Result{State: stateForQualifier(qualifier), Explanation: "匹配机制 " + mechanism}
		}
	}

	// 无机制匹配:redirect 到其他域重新评估,否则 neutral
	if redirect != "" {
		return check(ctx, clientIP, redirect, r, depth+1, count)
	}
	return Result{State: StateNeutral, Explanation: "无匹配机制"}
}

// evalMechanism 求值单个机制,返回是否匹配;出错时返回决定性错误结果。
func evalMechanism(ctx context.Context, clientIP net.IP, domain, mech string, r Resolver, depth int, count *int) (bool, Result) {
	// 机制名大小写不敏感(RFC 7208 §4.6.1),域名亦大小写不敏感
	mech = strings.ToLower(mech)
	switch {
	case mech == "all":
		return true, Result{}

	case strings.HasPrefix(mech, "ip4:"):
		ok, err := matchCIDR(clientIP, strings.TrimPrefix(mech, "ip4:"), true)
		if err != nil {
			return false, Result{State: StatePermError, Explanation: err.Error()}
		}
		return ok, Result{}

	case strings.HasPrefix(mech, "ip6:"):
		ok, err := matchCIDR(clientIP, strings.TrimPrefix(mech, "ip6:"), false)
		if err != nil {
			return false, Result{State: StatePermError, Explanation: err.Error()}
		}
		return ok, Result{}

	case mech == "a" || strings.HasPrefix(mech, "a:") || strings.HasPrefix(mech, "a/"):
		return evalDomainMechanism(ctx, clientIP, mech, "a", domain, r, count)

	case mech == "mx" || strings.HasPrefix(mech, "mx:") || strings.HasPrefix(mech, "mx/"):
		return evalDomainMechanism(ctx, clientIP, mech, "mx", domain, r, count)

	case strings.HasPrefix(mech, "include:"):
		target := strings.TrimPrefix(mech, "include:")
		if target == "" {
			return false, Result{State: StatePermError, Explanation: "include 目标为空"}
		}
		res := check(ctx, clientIP, target, r, depth+1, count)
		switch res.State {
		case StatePass:
			return true, Result{} // include 匹配,继续评估后续机制
		case StateFail:
			return false, Result{State: StateFail, Explanation: "include " + target + ": " + res.Explanation}
		case StateSoftFail:
			return false, Result{State: StateSoftFail, Explanation: "include " + target + ": " + res.Explanation}
		case StateTempError, StatePermError:
			return false, res
		default: // neutral / none:视为不匹配,继续
			return false, Result{}
		}

	case strings.HasPrefix(mech, "exists:"):
		target := strings.TrimPrefix(mech, "exists:")
		if target == "" {
			return false, Result{State: StatePermError, Explanation: "exists 目标为空"}
		}
		*count++
		if *count > maxLookups {
			return false, Result{State: StatePermError, Explanation: "DNS 查询次数超过上限"}
		}
		addrs, err := r.LookupIPAddr(ctx, target)
		if err != nil {
			return false, Result{State: StateTempError, Explanation: "查询 exists 失败: " + err.Error()}
		}
		return len(addrs) > 0, Result{}

	default:
		return false, Result{State: StatePermError, Explanation: "未知机制 " + mech}
	}
}

// evalDomainMechanism 求值 a / mx 机制:解析目标主机 IP 集合后匹配。
func evalDomainMechanism(ctx context.Context, clientIP net.IP, mech, kind, domain string, r Resolver, count *int) (bool, Result) {
	target, prefix, err := parseDomainSpec(mech, kind, domain)
	if err != nil {
		return false, Result{State: StatePermError, Explanation: err.Error()}
	}

	var ips []net.IP
	if kind == "mx" {
		*count++
		if *count > maxLookups {
			return false, Result{State: StatePermError, Explanation: "DNS 查询次数超过上限"}
		}
		mxs, mxErr := r.LookupMX(ctx, target)
		if mxErr != nil {
			return false, Result{State: StateTempError, Explanation: "查询 MX 失败: " + mxErr.Error()}
		}
		if len(mxs) > 0 {
			ips = make([]net.IP, 0, len(mxs))
			for _, mx := range mxs {
				host := strings.TrimSuffix(mx.Host, ".")
				*count++
				if *count > maxLookups {
					return false, Result{State: StatePermError, Explanation: "DNS 查询次数超过上限"}
				}
				addrs, err := r.LookupIPAddr(ctx, host)
				if err != nil {
					continue
				}
				for _, a := range addrs {
					ips = append(ips, a.IP)
				}
			}
		} else {
			// 无 MX 记录时,若域自身有 A 记录,则视为 MX 指向自身(RFC 7208 §5.4)
			*count++
			if *count > maxLookups {
				return false, Result{State: StatePermError, Explanation: "DNS 查询次数超过上限"}
			}
			addrs, err := r.LookupIPAddr(ctx, target)
			if err != nil {
				return false, Result{State: StateTempError, Explanation: "查询 A 失败: " + err.Error()}
			}
			for _, a := range addrs {
				ips = append(ips, a.IP)
			}
		}
	} else {
		*count++
		if *count > maxLookups {
			return false, Result{State: StatePermError, Explanation: "DNS 查询次数超过上限"}
		}
		addrs, err := r.LookupIPAddr(ctx, target)
		if err != nil {
			return false, Result{State: StateTempError, Explanation: "查询 A 失败: " + err.Error()}
		}
		for _, a := range addrs {
			ips = append(ips, a.IP)
		}
	}

	return ipInList(clientIP, ips, prefix), Result{}
}

// parseDomainSpec 解析 "a"/"mx" 机制的 "[:domain][/len]" 语法。
func parseDomainSpec(mech, kind, defaultDomain string) (target string, prefix int, err error) {
	target = defaultDomain
	prefix = -1
	rest := mech[len(kind):]

	if i := strings.Index(rest, "/"); i >= 0 {
		n, convErr := strconv.Atoi(rest[i+1:])
		if convErr != nil {
			return "", 0, fmt.Errorf("机制 %s 前缀长度非法: %q", mech, rest[i+1:])
		}
		prefix = n
		rest = rest[:i]
	}
	if rest != "" {
		target = strings.TrimPrefix(rest, ":")
	}
	if target == "" {
		target = defaultDomain
	}
	return target, prefix, nil
}

// matchCIDR 判断 ip 是否落在 CIDR 段内(v4Only 区分 ip4/ip6 机制)。
func matchCIDR(ip net.IP, spec string, v4Only bool) (bool, error) {
	if v4Only {
		if ip.To4() == nil {
			return false, nil
		}
	} else {
		if ip.To4() != nil {
			return false, nil
		}
	}

	if _, ipNet, err := net.ParseCIDR(spec); err == nil {
		if v4Only && ipNet.IP.To4() == nil {
			return false, nil
		}
		if !v4Only && ipNet.IP.To4() != nil {
			return false, nil
		}
		return ipNet.Contains(ip), nil
	}

	// 不带掩码的完整地址
	addr := net.ParseIP(spec)
	if addr == nil {
		return false, fmt.Errorf("IP 地址格式非法: %q", spec)
	}
	if v4Only && addr.To4() == nil {
		return false, nil
	}
	if !v4Only && addr.To4() != nil {
		return false, nil
	}
	return ip.Equal(addr), nil
}

// ipInList 判断 ip 是否匹配地址集合;prefix >= 0 时要求前 prefix 位相同。
func ipInList(ip net.IP, addrs []net.IP, prefix int) bool {
	for _, a := range addrs {
		if prefix < 0 {
			if ip.Equal(a) {
				return true
			}
			continue
		}
		if samePrefix(ip, a, prefix) {
			return true
		}
	}
	return false
}

// samePrefix 比较两个 IP 的前 bits 位是否相同。
func samePrefix(a, b net.IP, bits int) bool {
	av4, bv4 := a.To4(), b.To4()
	if av4 != nil && bv4 != nil {
		if bits > 32 {
			bits = 32
		}
		return samePrefixBytes(av4, bv4, bits)
	}
	if av4 == nil && bv4 == nil {
		if bits > 128 {
			bits = 128
		}
		return samePrefixBytes(a.To16(), b.To16(), bits)
	}
	return false
}

func samePrefixBytes(a, b []byte, bits int) bool {
	full := bits / 8
	if !bytes.Equal(a[:full], b[:full]) {
		return false
	}
	rem := bits % 8
	if rem == 0 {
		return true
	}
	mask := byte(0xff << (8 - rem))
	return a[full]&mask == b[full]&mask
}

// isTerminal 判断结果是否为决定性状态(需立即返回)。
func isTerminal(s State) bool {
	switch s {
	case StateFail, StateSoftFail, StateTempError, StatePermError:
		return true
	}
	return false
}

func stateForQualifier(q byte) State {
	switch q {
	case '-':
		return StateFail
	case '~':
		return StateSoftFail
	case '?':
		return StateNeutral
	default:
		return StatePass
	}
}
