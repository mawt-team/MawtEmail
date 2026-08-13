package dmarc

import (
	"strings"
	"testing"
)

// TestParseRua 验证 DMARC 记录解析出 rua 地址(出站报告依赖)。
func TestParseRua(t *testing.T) {
	rec, err := Parse("v=DMARC1; p=quarantine; rua=mailto:dmarc@example.com,mailto:rep@example.org; adkim=s")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if rec.Rua != "mailto:dmarc@example.com,mailto:rep@example.org" {
		t.Fatalf("rua = %q", rec.Rua)
	}
	if rec.Policy != "quarantine" || rec.ADKIM != "s" {
		t.Fatalf("policy/adkim = %q/%q", rec.Policy, rec.ADKIM)
	}
}

// TestBuildAggregateXML 验证聚合报告 XML 的结构与聚合计数。
func TestBuildAggregateXML(t *testing.T) {
	rec := &Record{Policy: "reject", ADKIM: "r", ASPF: "r"}
	events := []AuthEvent{
		{SourceIP: "1.2.3.4", EnvelopeFrom: "a@sender.example", HeaderFrom: "sender.example", SPFPass: true, DKIMPass: false, Disposition: "none"},
		{SourceIP: "1.2.3.4", EnvelopeFrom: "b@sender.example", HeaderFrom: "sender.example", SPFPass: true, DKIMPass: false, Disposition: "none"},
		{SourceIP: "5.6.7.8", EnvelopeFrom: "c@sender.example", HeaderFrom: "sender.example", SPFPass: false, DKIMPass: false, Disposition: "reject"},
	}
	xml := string(BuildAggregateXML("MawtEmail", "postmaster@localhost", "rep-1", "sender.example", rec, events, 100, 200))

	for _, want := range []string{
		"<org_name>MawtEmail</org_name>",
		"<report_id>rep-1</report_id>",
		"<begin>100</begin>",
		"<domain>sender.example</domain>",
		"<p>reject</p>",
		"<source_ip>1.2.3.4</source_ip>",
		"<count>2</count>", // 相同 (IP,处置,SPF/DKIM) 聚合计数
		"<source_ip>5.6.7.8</source_ip>",
		"<count>1</count>",
		"<disposition>reject</disposition>",
		"<header_from>sender.example</header_from>",
	} {
		if !strings.Contains(xml, want) {
			t.Errorf("XML 缺少 %q", want)
		}
	}
	if strings.Count(xml, "<record>") != 2 {
		t.Errorf("record 数 = %d, want 2", strings.Count(xml, "<record>"))
	}
}

// TestBuildAggregateXMLNilRecord 验证无策略记录时输出默认值而非 panic。
func TestBuildAggregateXMLNilRecord(t *testing.T) {
	xml := string(BuildAggregateXML("org", "r@x", "id", "d.example", nil,
		[]AuthEvent{{SourceIP: "9.9.9.9", HeaderFrom: "d.example", Disposition: "none"}}, 0, 1))
	if !strings.Contains(xml, "<p>none</p>") || !strings.Contains(xml, "<adkim>r</adkim>") {
		t.Errorf("默认策略输出异常: %s", xml)
	}
}
