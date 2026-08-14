// Package antispam 提供基础反垃圾能力:内存灰名单与 DNSBL 查询。
// 所有功能默认关闭,由配置开关控制,避免误杀正常邮件。
package antispam

import (
	"context"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Greylist 是内存灰名单:按 (clientIP, from, rcpt) 三元组记录首次见到时间,
// TTL 内拒绝,超过 TTL 放行。条目定期清理,防止无限增长。
type Greylist struct {
	mu   sync.Mutex
	seen map[string]greylistEntry
	ttl  time.Duration
}

type greylistEntry struct {
	firstSeen time.Time
	lastSeen  time.Time
	passed    bool
}

// NewGreylist 创建灰名单,ttl 为放行前的等待时长(通常 5 分钟)。
func NewGreylist(ttl time.Duration) *Greylist {
	return &Greylist{seen: make(map[string]greylistEntry), ttl: ttl}
}

// Allow 判定 (ip, from, rcpt) 是否放行:
// 首次见到返回 false 并登记;TTL 内重试仍拒绝;超过 TTL 放行(顺带刷新)。
func (g *Greylist) Allow(ip net.IP, from, rcpt string) bool {
	now := time.Now()
	key := ip.String() + "|" + from + "|" + rcpt

	g.mu.Lock()
	defer g.mu.Unlock()
	entry, ok := g.seen[key]
	if !ok {
		// 首次见到:登记并拒绝,要求发件方重试
		g.seen[key] = greylistEntry{firstSeen: now, lastSeen: now}
		g.cleanupLocked(now)
		return false
	}
	entry.lastSeen = now
	if entry.passed {
		g.seen[key] = entry
		return true
	}
	if now.Sub(entry.firstSeen) < g.ttl {
		g.seen[key] = entry
		return false
	}
	// TTL 已过:标记为已通过,后续邮件持续放行直到条目因长期不活跃被清理。
	entry.passed = true
	g.seen[key] = entry
	return true
}

// cleanupLocked 清理超过 2 倍 TTL 的条目(调用方需持有锁)。
func (g *Greylist) cleanupLocked(now time.Time) {
	if g.ttl <= 0 {
		return
	}
	cutoff := now.Add(-2 * g.ttl)
	for k, entry := range g.seen {
		if entry.lastSeen.Before(cutoff) {
			delete(g.seen, k)
		}
	}
}

// LookupDNSBL 查询客户端 IP 是否命中任一 DNSBL 列表。
// 命中时返回 true 与命中的 RBL 域名(用于日志与处置记录)。
// 标准 DNSBL 把被列 IP 反转后作为子域查询,命中返回 127.0.0.x 的 A 记录。
func LookupDNSBL(ctx context.Context, clientIP net.IP, rbls []string) (bool, string) {
	if len(rbls) == 0 || clientIP == nil {
		return false, ""
	}
	ip4 := clientIP.To4()
	if ip4 == nil {
		return false, "" // 仅对 IPv4 查询
	}
	rev := strings.Join([]string{
		strconv.Itoa(int(ip4[3])),
		strconv.Itoa(int(ip4[2])),
		strconv.Itoa(int(ip4[1])),
		strconv.Itoa(int(ip4[0])),
	}, ".")
	for _, rbl := range rbls {
		rbl = strings.TrimSpace(rbl)
		if rbl == "" {
			continue
		}
		// 127.0.0.0/8 范围内任意返回都视为命中(RFC 5782)
		addrs, err := net.DefaultResolver.LookupHost(ctx, rev+"."+rbl)
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ip := net.ParseIP(a)
			if ip != nil && ip.IsLoopback() {
				return true, rbl
			}
		}
	}
	return false, ""
}
