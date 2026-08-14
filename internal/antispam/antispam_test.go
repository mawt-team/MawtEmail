package antispam

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestGreylist(t *testing.T) {
	g := NewGreylist(5 * time.Minute)
	ip := net.ParseIP("203.0.113.7")

	// 首次 → 拒绝
	if g.Allow(ip, "a@x.com", "b@y.com") {
		t.Fatal("首次应拒绝")
	}
	// TTL 内重试 → 拒绝
	if g.Allow(ip, "a@x.com", "b@y.com") {
		t.Fatal("TTL 内重试应拒绝")
	}
	// 不同收件人 → 独立条目,同样拒绝
	if g.Allow(ip, "a@x.com", "c@y.com") {
		t.Fatal("不同收件人首次应拒绝")
	}
	// 已登记条目 TTL 过期 → 放行
	key := ip.String() + "|a@x.com|b@y.com"
	g.seen[key] = greylistEntry{firstSeen: time.Now().Add(-6 * time.Minute), lastSeen: time.Now().Add(-6 * time.Minute)}
	if !g.Allow(ip, "a@x.com", "b@y.com") {
		t.Fatal("TTL 过后应放行")
	}
	// 已通过条目不能重新进入等待期。
	if !g.Allow(ip, "a@x.com", "b@y.com") {
		t.Fatal("已通过条目的后续邮件应持续放行")
	}
}

func TestLookupDNSBL(t *testing.T) {
	// 空列表 → 不命中
	if hit, _ := LookupDNSBL(context.Background(), net.ParseIP("1.2.3.4"), nil); hit {
		t.Fatal("空列表不应命中")
	}
	// nil IP → 不命中
	if hit, _ := LookupDNSBL(context.Background(), nil, []string{"example.org"}); hit {
		t.Fatal("nil IP 不应命中")
	}
	// IPv6 → 不查询
	if hit, _ := LookupDNSBL(context.Background(), net.ParseIP("2001:db8::1"), []string{"example.org"}); hit {
		t.Fatal("IPv6 不应命中")
	}
}
