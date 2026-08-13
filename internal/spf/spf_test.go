package spf

import (
	"context"
	"net"
	"testing"
)

// fakeResolver 用内存数据模拟 DNS,便于测试各机制。
type fakeResolver struct {
	txts map[string][]string
	mxs  map[string][]*net.MX
	ips  map[string][]net.IPAddr
}

func (f *fakeResolver) LookupTXT(_ context.Context, name string) ([]string, error) {
	if v, ok := f.txts[name]; ok {
		return v, nil
	}
	// 无记录:与真实 DNS 一致返回空集(域存在但无 TXT 记录)
	return nil, nil
}

func (f *fakeResolver) LookupMX(_ context.Context, name string) ([]*net.MX, error) {
	if v, ok := f.mxs[name]; ok {
		return v, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: name}
}

func (f *fakeResolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	if v, ok := f.ips[host]; ok {
		return v, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: host}
}

func mustIP(s string) net.IP {
	ip := net.ParseIP(s)
	if ip == nil {
		panic("bad ip: " + s)
	}
	return ip
}

func checkResult(t *testing.T, txt string, clientIP string, want State) {
	t.Helper()
	r := &fakeResolver{
		txts: map[string][]string{"example.com": {txt}},
		mxs:  map[string][]*net.MX{"example.com": {{Host: "mx.example.com.", Pref: 10}}},
		ips: map[string][]net.IPAddr{
			"example.com":   {{IP: mustIP("1.2.3.4")}},
			"mx.example.com": {{IP: mustIP("9.9.9.9")}},
		},
	}
	got := Check(context.Background(), mustIP(clientIP), "example.com", r)
	if got.State != want {
		t.Errorf("SPF %q from %s: got %s, want %s (%s)", txt, clientIP, got.State, want, got.Explanation)
	}
}

func TestNoRecord(t *testing.T) {
	r := &fakeResolver{txts: map[string][]string{}}
	got := Check(context.Background(), mustIP("1.2.3.4"), "example.com", r)
	if got.State != StateNone {
		t.Errorf("got %s, want none", got.State)
	}
}

func TestQualifiers(t *testing.T) {
	checkResult(t, "v=spf1 +all", "1.2.3.4", StatePass)
	checkResult(t, "v=spf1 -all", "1.2.3.4", StateFail)
	checkResult(t, "v=spf1 ~all", "1.2.3.4", StateSoftFail)
	checkResult(t, "v=spf1 ?all", "1.2.3.4", StateNeutral)
}

func TestIP4Mechanism(t *testing.T) {
	rec := "v=spf1 ip4:1.2.3.4 ip4:10.0.0.0/8 -all"
	checkResult(t, rec, "1.2.3.4", StatePass)
	checkResult(t, rec, "10.1.2.3", StatePass)
	checkResult(t, rec, "5.6.7.8", StateFail)
}

func TestIP6Mechanism(t *testing.T) {
	rec := "v=spf1 ip6:2001:db8::/32 -all"
	r := &fakeResolver{
		txts: map[string][]string{"example.com": {rec}},
	}
	got := Check(context.Background(), mustIP("2001:db8::1"), "example.com", r)
	if got.State != StatePass {
		t.Errorf("ipv6 pass: got %s", got.State)
	}
	got = Check(context.Background(), mustIP("2001:db9::1"), "example.com", r)
	if got.State != StateFail {
		t.Errorf("ipv6 fail: got %s", got.State)
	}
	// v4 客户端不匹配 ip6 机制
	got = Check(context.Background(), mustIP("1.2.3.4"), "example.com", r)
	if got.State != StateFail {
		t.Errorf("v4 against ip6: got %s, want fail", got.State)
	}
}

func TestAMechanism(t *testing.T) {
	rec := "v=spf1 a -all"
	checkResult(t, rec, "1.2.3.4", StatePass)
	checkResult(t, rec, "8.8.8.8", StateFail)
}

func TestAMechanismWithPrefix(t *testing.T) {
	rec := "v=spf1 a/24 -all"
	checkResult(t, rec, "1.2.3.99", StatePass)
	checkResult(t, rec, "1.2.4.1", StateFail)
}

func TestMXMechanism(t *testing.T) {
	rec := "v=spf1 mx -all"
	checkResult(t, rec, "9.9.9.9", StatePass)
	checkResult(t, rec, "1.1.1.1", StateFail)
}

func TestInclude(t *testing.T) {
	r := &fakeResolver{
		txts: map[string][]string{
			"example.com":    {"v=spf1 include:_spf.example.com -all"},
			"_spf.example.com": {"v=spf1 ip4:1.2.3.4 -all"},
		},
	}
	got := Check(context.Background(), mustIP("1.2.3.4"), "example.com", r)
	if got.State != StatePass {
		t.Errorf("include pass: got %s", got.State)
	}
	got = Check(context.Background(), mustIP("9.9.9.9"), "example.com", r)
	if got.State != StateFail {
		t.Errorf("include fail: got %s", got.State)
	}
}

func TestIncludeNeutralContinues(t *testing.T) {
	r := &fakeResolver{
		txts: map[string][]string{
			"example.com":    {"v=spf1 include:neutral.example.com ip4:1.2.3.4 -all"},
			"neutral.example.com": {"v=spf1 ?all"},
		},
	}
	got := Check(context.Background(), mustIP("1.2.3.4"), "example.com", r)
	if got.State != StatePass {
		t.Errorf("include neutral should continue: got %s", got.State)
	}
}

func TestRedirect(t *testing.T) {
	r := &fakeResolver{
		txts: map[string][]string{
			"example.com":       {"v=spf1 redirect=_spf.example.com"},
			"_spf.example.com":  {"v=spf1 ip4:1.2.3.4 -all"},
		},
	}
	got := Check(context.Background(), mustIP("1.2.3.4"), "example.com", r)
	if got.State != StatePass {
		t.Errorf("redirect pass: got %s", got.State)
	}
	got = Check(context.Background(), mustIP("9.9.9.9"), "example.com", r)
	if got.State != StateFail {
		t.Errorf("redirect fail: got %s", got.State)
	}
}

func TestExists(t *testing.T) {
	rec := "v=spf1 exists:mx.example.com -all"
	checkResult(t, rec, "1.2.3.4", StatePass) // mx.example.com 有 A 记录
}

func TestMultipleRecordsPermError(t *testing.T) {
	r := &fakeResolver{
		txts: map[string][]string{
			"example.com": {"v=spf1 -all", "v=spf1 +all"},
		},
	}
	got := Check(context.Background(), mustIP("1.2.3.4"), "example.com", r)
	if got.State != StatePermError {
		t.Errorf("multiple records: got %s, want permerror", got.State)
	}
}

func TestUnknownMechanismPermError(t *testing.T) {
	checkResult(t, "v=spf1 bogus -all", "1.2.3.4", StatePermError)
}

func TestCaseInsensitive(t *testing.T) {
	checkResult(t, "V=SPF1 Ip4:1.2.3.4 -ALL", "1.2.3.4", StatePass)
}

func TestMalformedIPPermError(t *testing.T) {
	checkResult(t, "v=spf1 ip4:not-an-ip -all", "1.2.3.4", StatePermError)
}

func TestLocalhostDomainSkipped(t *testing.T) {
	// 无记录 → none
	r := &fakeResolver{txts: map[string][]string{}}
	got := Check(context.Background(), mustIP("127.0.0.1"), "localhost", r)
	if got.State != StateNone {
		t.Errorf("got %s, want none", got.State)
	}
}
