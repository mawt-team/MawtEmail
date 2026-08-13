package api

import (
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestClientIPIgnoresUntrustedForwardedFor(t *testing.T) {
	s := &Server{}
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "198.51.100.20:4321"
	r.Header.Set("X-Forwarded-For", "203.0.113.10")
	if got := s.clientIP(r); got != "198.51.100.20" {
		t.Fatalf("got %q", got)
	}
}

func TestClientIPUsesTrustedProxyChain(t *testing.T) {
	s := &Server{trustedProxies: []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("192.168.0.0/16"),
	}}
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.5:4321"
	r.Header.Set("X-Forwarded-For", "203.0.113.10, 192.168.1.2")
	if got := s.clientIP(r); got != "203.0.113.10" {
		t.Fatalf("got %q", got)
	}
}

// TestLockedSnapshot 锁定快照只包含未过期的锁定 IP,并按解锁时间排序。
func TestLockedSnapshot(t *testing.T) {
	l := newLoginLimiter()
	now := time.Now()
	l.fail("1.1.1.1", now) // 1 次失败,未达阈值
	l.fail("2.2.2.2", now.Add(-time.Second))
	l.fail("2.2.2.2", now)
	l.fail("2.2.2.2", now)
	l.fail("2.2.2.2", now)
	l.fail("2.2.2.2", now) // 第 5 次 → 锁定

	got := l.lockedSnapshot(now)
	if len(got) != 1 {
		t.Fatalf("应只有 1 个锁定 IP, got %d (%+v)", len(got), got)
	}
	if got[0].IP != "2.2.2.2" {
		t.Fatalf("锁定 IP 应为 2.2.2.2, got %s", got[0].IP)
	}
	// 锁定到期时间应在 now 之后
	if !got[0].Until.After(now) {
		t.Fatal("锁定到期时间应在 now 之后")
	}
}

// TestLockedSnapshotExpired 已过期的锁定不出现在快照中。
func TestLockedSnapshotExpired(t *testing.T) {
	l := newLoginLimiter()
	now := time.Now()
	for i := 0; i < 5; i++ {
		l.fail("3.3.3.3", now.Add(-time.Hour))
	}
	got := l.lockedSnapshot(now)
	if len(got) != 0 {
		t.Fatalf("过期锁定不应出现在快照, got %+v", got)
	}
}

// TestUnlock 手动解锁命中锁定中的 IP,未锁定的返回 false。
func TestUnlock(t *testing.T) {
	l := newLoginLimiter()
	now := time.Now()
	for i := 0; i < 5; i++ {
		l.fail("4.4.4.4", now)
	}
	if !l.unlock("4.4.4.4") {
		t.Fatal("应命中并解锁 4.4.4.4")
	}
	if l.unlock("4.4.4.4") {
		t.Fatal("重复解锁应返回 false")
	}
	if l.unlock("9.9.9.9") {
		t.Fatal("未锁定的 IP 不应命中")
	}
	// 解锁后允许再次登录尝试
	if !l.allow("4.4.4.4", now) {
		t.Fatal("解锁后应允许登录尝试")
	}
}
