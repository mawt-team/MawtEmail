package dmarc

import (
	"context"
	"net"
	"testing"
)

func TestParse(t *testing.T) {
	rec, err := Parse("v=DMARC1; p=quarantine; sp=reject; adkim=s; aspf=r")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if rec.Policy != "quarantine" || rec.SubPolicy != "reject" || rec.ADKIM != "s" || rec.ASPF != "r" {
		t.Fatalf("字段解析错误: %+v", rec)
	}

	if _, err := Parse("v=spf1 +all"); err == nil {
		t.Fatal("非 DMARC 记录应报错")
	}
}

func TestOrganizationalDomain(t *testing.T) {
	cases := map[string]string{
		"example.com":        "example.com",
		"a.b.example.com":    "example.com",
		"mail.example.com":   "example.com",
	}
	for in, want := range cases {
		if got := organizationalDomain(in); got != want {
			t.Errorf("organizationalDomain(%q)=%q, want %q", in, got, want)
		}
	}
}

func TestAligned(t *testing.T) {
	if !aligned("a.example.com", "example.com", true) {
		t.Error("relaxed 应同组织域对齐")
	}
	if aligned("a.example.com", "example.com", false) {
		t.Error("strict 不应跨子域对齐")
	}
	if !aligned("example.com", "example.com", false) {
		t.Error("strict 相同域应对齐")
	}
}

func TestEvaluate(t *testing.T) {
	rec := &Record{Policy: "reject", ASPF: "r"}

	// SPF pass + 对齐 → DMARC pass
	res := Evaluate(rec, "example.com", true, "bounce@example.com", "user@example.com", false, "")
	if !res.Pass || res.Policy != "reject" {
		t.Errorf("SPF pass+对齐应 pass, got %+v", res)
	}

	// SPF pass 但不对齐 → fail
	res = Evaluate(rec, "example.com", true, "bounce@evil.com", "user@example.com", false, "")
	if res.Pass {
		t.Error("SPF 不对齐应 fail")
	}

	// SPF fail → fail
	res = Evaluate(rec, "example.com", false, "bounce@example.com", "user@example.com", false, "")
	if res.Pass {
		t.Error("SPF fail 应 fail")
	}

	// SPF fail 但 DKIM pass + 对齐 → pass
	res = Evaluate(rec, "example.com", false, "bounce@example.com", "user@example.com", true, "example.com")
	if !res.Pass || !res.AlignedDKIM {
		t.Errorf("DKIM pass+对齐应 pass, got %+v", res)
	}

	// DKIM pass 但签名域不对齐 → fail
	res = Evaluate(rec, "example.com", false, "bounce@example.com", "user@example.com", true, "evil.com")
	if res.Pass {
		t.Error("DKIM 不对齐应 fail")
	}

	// 无 DKIM 签名(Domain 空)不参与对齐
	res = Evaluate(rec, "example.com", false, "bounce@example.com", "user@example.com", false, "")
	if res.AlignedDKIM {
		t.Error("无签名时不应有 DKIM 对齐")
	}
}

func TestPolicyAction(t *testing.T) {
	// pass 时任何策略都不处置
	if a := PolicyAction(Result{Pass: true, Policy: "reject"}); a != "none" {
		t.Errorf("pass 应 none, got %s", a)
	}
	if a := PolicyAction(Result{Pass: false, Policy: "reject"}); a != "reject" {
		t.Errorf("reject 应 reject, got %s", a)
	}
	if a := PolicyAction(Result{Pass: false, Policy: "quarantine"}); a != "quarantine" {
		t.Errorf("quarantine 应 quarantine, got %s", a)
	}
	if a := PolicyAction(Result{Pass: false, Policy: "none"}); a != "none" {
		t.Errorf("none 应 none, got %s", a)
	}
}

// fakeResolver 返回固定 TXT 记录。
type fakeResolver struct{ txt map[string][]string }

func (f fakeResolver) LookupTXT(_ context.Context, name string) ([]string, error) {
	return f.txt[name], nil
}
func (f fakeResolver) LookupMX(context.Context, string) ([]*net.MX, error) { return nil, nil }
func (f fakeResolver) LookupIPAddr(context.Context, string) ([]net.IPAddr, error) {
	return nil, nil
}

func TestLookup(t *testing.T) {
	r := fakeResolver{txt: map[string][]string{
		"_dmarc.example.com": {"v=DMARC1; p=reject"},
	}}
	rec, dom, err := Lookup(context.Background(), r, "example.com")
	if err != nil || rec == nil || dom != "example.com" || rec.Policy != "reject" {
		t.Fatalf("Lookup: rec=%+v dom=%q err=%v", rec, dom, err)
	}

	// 子域回退到组织域
	rec, dom, err = Lookup(context.Background(), r, "mail.example.com")
	if err != nil || rec == nil || dom != "example.com" {
		t.Fatalf("子域回退: rec=%+v dom=%q err=%v", rec, dom, err)
	}

	// 无记录
	rec, _, err = Lookup(context.Background(), r, "norecord.org")
	if err != nil || rec != nil {
		t.Fatalf("无记录应返回 nil, got rec=%+v err=%v", rec, err)
	}
}
